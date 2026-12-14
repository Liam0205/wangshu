//go:build wangshu_p4 && wangshu_profile && ((amd64 && linux) || (arm64 && (linux || (darwin && cgo)) && !wangshu_qemu))

// e2e_self_tailcall_test.go — issue #419: a function whose body is
// `return t:m(...)` is compiled by the SELF + TAILCALL spec template, and
// that call has to stay a tail call.

package peroptranslator_test

import (
	"strings"
	"testing"

	"github.com/Liam0205/wangshu"
	"github.com/Liam0205/wangshu/internal/gibbous/jit"
	"github.com/Liam0205/wangshu/internal/gibbous/jit/peroptranslator"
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

// TestPJ10_TailCalleeRunsItsNativeCode: a compiled function that ends in a
// tail call gives its frame to the callee, and a callee that has native code
// runs it on that frame; it is not handed to the interpreter. The three
// callers are compiled three ways: by the SELF + TAILCALL spec template, by
// the TAILCALL spec template, and by the native translator (the caller has a
// loop of its own). The callee is the same loop in all three, compiled by the
// native translator: the interpreter's TAILCALL enters only such code on a
// reused frame, and the compiled callers follow it.
//
// Entries into compiled code are counted over twenty calls of f, which calls
// the caller without a tail call: f, the caller and the callee are entered
// once per call, and RUN once. With the callee interpreted the count is
// twenty lower.
func TestPJ10_TailCalleeRunsItsNativeCode(t *testing.T) {
	for _, c := range []struct {
		name, caller string
		// path counts what only this way of compiling or running the caller moves.
		path func() uint64
	}{
		{"method_template", `
local o = {m = function(self, n, a, b, c, d, e)
  local s = 0
  for i = 1, n do s = s + i * a end
  return s + b + c + d + e
end}
local function caller(n) return o:m(n, 2, 3, 4, 5, 6) end`, jit.SpecSelfCallSpecHits},
		{"call_template", `
local function caller(n) return G(n, 2, 3, 4, 5, 6) end`, jit.SpecTailCallHits},
		{"native_translator", `
local function caller(n)
  local w = 0
  for i = 1, 3 do w = w + i end
  return G(n, w - 4, 3, 4, 5, 6)
end`, func() uint64 { return uint64(peroptranslator.TailCallRunCount.Load()) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := wangshu.NewState(wangshu.Options{})
			runOn(t, st, `
local function G(n, a, b, c, d, e)
  local s = 0
  for i = 1, n do s = s + i * a end
  return s + b + c + d + e
end`+c.caller+`
local function f(n) local r = caller(n) return r end
function RUN419(k) local acc = 0 for i = 1, k do acc = acc + f(10) end return acc end
for i = 1, 100 do f(10) end`)

			st.SetForceAllPromote(true)
			path := c.path()
			// The first call compiles the functions on their way in.
			if got := runOn(t, st, `return RUN419(1)`); got != "128" {
				t.Fatalf("RUN419(1) = %s, want 128", got)
			}
			entries := st.GibbousEntries()
			if got := runOn(t, st, `return RUN419(20)`); got != "2560" {
				t.Fatalf("RUN419(20) = %s, want 2560", got)
			}
			if c.path() == path {
				t.Fatalf("the caller was not compiled the way this case is about")
			}
			if n := st.GibbousEntries() - entries; n != 61 {
				t.Errorf("twenty calls entered compiled code %d times, want 61 (RUN, and f, the caller and the callee each time)", n)
			}
		})
	}
}

// TestPJ10_TailCalleeNativeLoopStopsAtAStepBudgetSetLater: the State runs the
// callee's loop as native code without a budget, then the host sets one. The
// next run reaches the loop through a compiled caller's tail call, and the
// loop has to stop at the budget as it does when the interpreter enters it.
func TestPJ10_TailCalleeNativeLoopStopsAtAStepBudgetSetLater(t *testing.T) {
	st := wangshu.NewState(wangshu.Options{})
	runOn(t, st, `
local function G(n, a, b, c, d, e)
  local s = 0
  for i = 1, n do s = s + i * a end
  return s + b + c + d + e
end
local function caller(n) return G(n, 2, 3, 4, 5, 6) end
function F419(n) local r = caller(n) return r end
for i = 1, 100 do F419(10) end`)
	st.SetForceAllPromote(true)
	if got := runOn(t, st, `return F419(10), F419(100000)`); got != "128 10000100018" {
		t.Fatalf("without a budget: %s, want 128 10000100018", got)
	}
	entries := st.GibbousEntries()
	st.SetStepBudget(50000)
	// Not `return F419(1e9)`: the interpreter enters only native-translator code by a tail call.
	prog, err := wangshu.Compile([]byte(`local r = F419(1e9) return r`), "budget")
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if _, err = prog.Run(st); err == nil || !strings.Contains(err.Error(), "instruction budget exceeded") {
		t.Fatalf("a billion iterations under a budget of 50000: err = %v, want the budget error", err)
	}
	// F419, caller and G.
	if n := st.GibbousEntries() - entries; n != 3 {
		t.Errorf("the run under the budget entered compiled code %d times, want 3", n)
	}
}
