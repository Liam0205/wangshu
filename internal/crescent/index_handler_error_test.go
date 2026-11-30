package crescent

import (
	"strings"
	"testing"

	"github.com/Liam0205/wangshu/internal/object"
	"github.com/Liam0205/wangshu/internal/value"
)

// TestIndexErrorAboutAHandlerHasNoVariableName: when the __index or __newindex chain arrives at
// a handler that cannot be indexed, the error is about that handler, which sits in no register,
// so it carries no variable name -- also when the handler has the same type as the operand,
// which is the case a name could be attached to by mistake. lua5.1 reports
// "attempt to index a userdata value" for these (luaG_typeerror finds no name for a value that
// is not in the frame); an operand that cannot be indexed itself keeps its name.
//
// Scripts cannot build the userdata case: every userdata they can reach has a metatable, and
// nothing they call makes one without. The test makes the objects from Go.
func TestIndexErrorAboutAHandlerHasNoVariableName(t *testing.T) {
	for _, tc := range []struct {
		name, event, src, want string
	}{
		{"read, the handler is a userdata", "__index", `local a = UD return a.x`,
			"attempt to index a userdata value"},
		{"write, the handler is a userdata", "__newindex", `local a = UD a.x = 1`,
			"attempt to index a userdata value"},
		{"method lookup, the handler is a userdata", "__index", `local a = UD return a:m()`,
			"attempt to index a userdata value"},
		{"read, the operand itself", "", `local a = BARE return a.x`,
			"attempt to index local 'a' (a userdata value)"},
		{"write, the operand itself", "", `local a = BARE a.x = 1`,
			"attempt to index local 'a' (a userdata value)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := New()
			bare := st.NewUserdata(1, 0)
			st.SetGlobal("BARE", value.MakeGC(value.TagUserdata, bare))
			if tc.event != "" {
				meta := st.NewLibTable(2)
				st.SetTableField(meta, tc.event, value.MakeGC(value.TagUserdata, bare))
				ud := st.NewUserdata(1, meta)
				st.SetGlobal("UD", value.MakeGC(value.TagUserdata, ud))
				if object.UserdataMetaRef(st.arena, ud) != meta {
					t.Fatal("the userdata did not get its metatable")
				}
			}
			err := tryChunk(t, st, tc.src)
			if err == nil {
				t.Fatal("no error")
			}
			msg := err.Error()
			if i := strings.Index(msg, "\n"); i >= 0 {
				msg = msg[:i]
			}
			if got := strings.TrimPrefix(msg, `[string "test"]:1: `); got != tc.want {
				t.Errorf("got  %q\nwant %q", got, tc.want)
			}
		})
	}
}
