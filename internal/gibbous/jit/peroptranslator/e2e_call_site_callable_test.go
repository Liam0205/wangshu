//go:build wangshu_p4 && wangshu_profile && ((amd64 && linux) || (arm64 && (linux || (darwin && cgo)) && !wangshu_qemu))

// e2e_call_site_callable_test.go — issue #418: the host describes the callee
// of a CALL site to the site's inline cache, and has nothing to say about a
// value that is called through __call. That empty description must not be
// read as "the Lua function of proto 0, which takes no parameters".

package peroptranslator_test

import (
	"testing"

	"github.com/Liam0205/wangshu"
	"github.com/Liam0205/wangshu/internal/gibbous/jit/peroptranslator"
)

// TestPJ10_CallSite_CallableValueIsNotRecordedAsAFunction has a compiled call
// site see a table with __call as its first callee, and then the function of
// proto 0 with no arguments. That function has two parameters; both have to
// be nil. A site that took the table for it would enter the function's native
// code with the argument count it recorded, zero, as the parameter count, and
// the parameters would be whatever the caller left on the stack.
//
// The kernel is warmed up in the interpreter with a host function as the
// callee, and the call that compiles it runs no iteration: the compiled site
// has seen no callee when the table arrives. The kernel reads a global so
// that force-all cannot compile it on its first call either: the translator
// wants that read's inline cache filled.
func TestPJ10_CallSite_CallableValueIsNotRecordedAsAFunction(t *testing.T) {
	for _, tier := range intrinsicTiers {
		t.Run(tier.name, func(t *testing.T) {
			st := wangshu.NewState(wangshu.Options{})
			tier.setup(st)
			// first is the first function of the first chunk of the State: proto 0.
			// The loop gets it compiled, so that a site can call it segment to segment.
			runOn(t, st, `
local function first(a, b) if a then return 1 end return 0 end
local callee = os.clock
function K418(n)
  local r = 0
  for i = 1, n do
    local t = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
    local u = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
    do local p, q, w = i, i, i end
    r = r + callee() + t - u + ZERO418
  end
  return r
end
function SET418(f) callee = f end
FIRST418 = first
ZERO418 = 0
CALLABLE418 = setmetatable({}, {__call = function() return 5 end})
for w = 1, 40 do first(false, w) first() end`)
			for i := 0; i < tier.interpreted; i++ {
				runOn(t, st, `return K418(1)`)
			}
			compiles := peroptranslator.NativeCompileCount.Load()
			runOn(t, st, `return K418(0)`)
			if n := peroptranslator.NativeCompileCount.Load() - compiles; n != 1 {
				t.Fatalf("%d functions were compiled to native code, want 1 (the kernel)", n)
			}

			entries := st.GibbousEntries()
			if got := runOn(t, st, `SET418(CALLABLE418) return K418(3)`); got != "15" {
				t.Fatalf("K(3) on the table with __call = %s, want 15", got)
			}
			if st.GibbousEntries() == entries {
				t.Fatalf("the kernel did not run as compiled code: its site has not seen the table")
			}

			fast, seg := peroptranslator.CallInlineFastHitCount.Load(), peroptranslator.SegToSegHitCount.Load()
			if got := runOn(t, st, `SET418(FIRST418) return K418(3), K418(10)`); got != "0 0" {
				t.Errorf("K(3), K(10) on the function = %s, want 0 0: it is called without arguments", got)
			}
			// 0 arguments for 2 parameters: neither fast path of the site applies.
			if n := peroptranslator.CallInlineFastHitCount.Load() - fast; n != 0 {
				t.Errorf("the site's guard passed %d times for the function", n)
			}
			if n := peroptranslator.SegToSegHitCount.Load() - seg; n != 0 {
				t.Errorf("the site called the function segment to segment %d times", n)
			}
		})
	}
}
