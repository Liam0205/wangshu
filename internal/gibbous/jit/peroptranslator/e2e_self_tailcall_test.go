//go:build wangshu_p4 && wangshu_profile && ((amd64 && linux) || (arm64 && (linux || (darwin && cgo)) && !wangshu_qemu))

// e2e_self_tailcall_test.go — issue #419: a function whose body is
// `return t:m(...)` is compiled by the SELF + TAILCALL spec template, and
// that call has to stay a tail call.

package peroptranslator_test

import (
	"testing"

	"github.com/Liam0205/wangshu"
	"github.com/Liam0205/wangshu/internal/gibbous/jit"
)

// TestPJ5_SelfTailCall_LeavesNoFrame has the method look at the stack above
// itself. lua5.1 shows the frame of the tail-calling function as a "tail"
// entry with no line, and an error raised with level 2 finds no position to
// add to its message. The kernel is warmed up in the interpreter first: the
// spec template needs the type feedback of its SELF.
func TestPJ5_SelfTailCall_LeavesNoFrame(t *testing.T) {
	st := wangshu.NewState(wangshu.Options{})
	runOn(t, st, `
local mode = "ok"
local o = {}
function o.m(self, a)
  if mode == "err" then error("E", 2) end
  if mode == "look" then
    local out = {}
    for i = 2, 3 do
      local d = debug.getinfo(i, "Sl")
      out[#out + 1] = d.what .. ":" .. d.currentline
    end
    return table.concat(out, " ")
  end
  return a
end
local function caller(t) return t:m(1, 2, 3, 4, 5, 6) end
local function f() local r = caller(o) return r end
function RUN419(m) mode = m local ok, v = pcall(f) return tostring(v) end
for i = 1, 100 do f() end`)

	st.SetForceAllPromote(true)
	spec := jit.SpecSelfCallSpecHits()
	entries := st.GibbousEntries()
	for _, c := range []struct{ mode, want string }{
		{"ok", "1"},
		{"look", "tail:-1 Lua:17"},
		{"err", "E"},
	} {
		if got := runOn(t, st, `return RUN419("`+c.mode+`")`); got != c.want {
			t.Errorf("mode %s: %s, want %s", c.mode, got, c.want)
		}
	}
	if jit.SpecSelfCallSpecHits() == spec {
		t.Errorf("no function was compiled by the SELF + CALL spec template: the kernel is not the shape this test is about")
	}
	if st.GibbousEntries() == entries {
		t.Errorf("no compiled code was entered")
	}
}
