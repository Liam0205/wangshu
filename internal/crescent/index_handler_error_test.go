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
// The handler here is a userdata that cannot be indexed, with the operand's type. Scripts cannot
// build that: the userdata they can reach are the io library's file handles, which share one
// metatable, so a handle used as the handler of another carries the same __index and the lookup
// ends in "loop in gettable". The test makes the objects from Go; a handler without a metatable
// and one whose metatable has no __index take the same path.
func TestIndexErrorAboutAHandlerHasNoVariableName(t *testing.T) {
	for _, tc := range []struct {
		name, event, src, want string
		handlerHasMeta         bool
	}{
		{"read, the handler is a userdata", "__index", `local a = UD return a.x`,
			"attempt to index a userdata value", false},
		{"write, the handler is a userdata", "__newindex", `local a = UD a.x = 1`,
			"attempt to index a userdata value", false},
		{"method lookup, the handler is a userdata", "__index", `local a = UD return a:m()`,
			"attempt to index a userdata value", false},
		{"read, the handler is a userdata with an empty metatable", "__index", `local a = UD return a.x`,
			"attempt to index a userdata value", true},
		{"write, the handler is a userdata with an empty metatable", "__newindex", `local a = UD a.x = 1`,
			"attempt to index a userdata value", true},
		{"method lookup, the handler is a userdata with an empty metatable", "__index", `local a = UD return a:m()`,
			"attempt to index a userdata value", true},
		{"read, the operand itself", "", `local a = BARE return a.x`,
			"attempt to index local 'a' (a userdata value)", false},
		{"write, the operand itself", "", `local a = BARE a.x = 1`,
			"attempt to index local 'a' (a userdata value)", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := New()
			bare := st.NewUserdata(1, 0)
			st.SetGlobal("BARE", value.MakeGC(value.TagUserdata, bare))
			if tc.event != "" {
				handler := bare
				if tc.handlerHasMeta {
					handler = st.NewUserdata(1, st.NewLibTable(1))
				}
				meta := st.NewLibTable(2)
				st.SetTableField(meta, tc.event, value.MakeGC(value.TagUserdata, handler))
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
