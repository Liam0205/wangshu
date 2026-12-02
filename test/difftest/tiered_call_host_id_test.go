//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package difftest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Liam0205/wangshu"
)

// The cases here hand a call site that was warmed up on a Lua function a host function. A Lua
// closure keeps its proto id where a host closure keeps its host function id, and the two are
// numbered independently, so the host function can carry the number the site cached (issue
// #380). Which proto id collides with which host function depends on the order the standard
// library registers its functions in, so every script is run with 0 to hostIDPadMax empty
// functions in front of it, which moves the proto ids of its own functions through that range.
// internal/crescent's TestP4_CallSiteWarmedOnALuaFunctionGetsAHostFunctionWithItsNumber builds
// one collision on purpose and checks that the numbers are equal.
const hostIDPadMax = 110

// hostIDKernel is a site that calls through an upvalue: zero is a Lua function during the
// warm-up and the host function afterwards. The call passes no argument, as many as zero has
// parameters: the site's guard also compares the argument count. Some of the host functions
// raise for a missing argument; the error is then what the two runs have to agree on.
const hostIDKernel = `
local function zero() return 0 end
local function kernel(n)
  local s = 0
  for i = 1, n do
    local t = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
    s = s + t + (zero() and 1 or 1)
  end
  return s
end
kernel(20) kernel(20) kernel(20)
zero = %s
local r = kernel(2)
return r`

// hostIDFib is a site that calls straight into its callee's native code on P4: fib calls
// itself through an upvalue, which is then replaced. The host function's results are added
// up, so only functions whose result depends on nothing but the argument are used here.
const hostIDFib = `
local function fib(n) if n < 2 then return n else return fib(n - 1) + fib(n - 2) end end
local warm = fib(18)
local fib2 = fib
fib = %s
local r = fib2(7)
return warm, r`

// TestTiered_CallSiteGetsAHostFunction requires force-all and the interpreter to agree for
// every number of functions in front of the script, and the force-all run to have entered
// compiled code.
func TestTiered_CallSiteGetsAHostFunction(t *testing.T) {
	run := func(t *testing.T, src string, force bool) string {
		prog, err := wangshu.Compile([]byte(src), "hostid")
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		st := newInterpBaselineState()
		st.SetForceAllPromote(force)
		res, err := prog.Run(st)
		if n := st.GibbousEntries(); force && n == 0 {
			t.Errorf("the force-all run never entered compiled code")
		} else if !force && n != 0 {
			t.Errorf("the interpreter-only run entered compiled code %d times", n)
		}
		if err != nil {
			return "error: " + strings.SplitN(err.Error(), "\n", 2)[0]
		}
		parts := make([]string, len(res))
		for i, r := range res {
			parts[i] = r.Display()
		}
		return strings.Join(parts, " ")
	}
	for _, kernel := range []struct {
		name, src string
		hosts     []string
	}{
		// The kernel only tests the result for truth, so a clock or a random number will do.
		{"through_the_host", hostIDKernel, []string{"tonumber", "tostring", "type", "math.sin", "math.random", "os.time", "os.clock", "gcinfo"}},
		{"segment_to_segment", hostIDFib, []string{"tonumber", "tostring", "type", "math.sin", "math.floor", "math.abs"}},
	} {
		for _, host := range kernel.hosts {
			t.Run(kernel.name+"/"+host, func(t *testing.T) {
				body := fmt.Sprintf(kernel.src, host)
				for pad := 0; pad <= hostIDPadMax; pad++ {
					src := strings.Repeat("do local function d() end end\n", pad) + body
					want := run(t, src, false)
					if got := run(t, src, true); got != want {
						t.Errorf("%d functions in front: force-all returned %q, the interpreter %q", pad, got, want)
					}
				}
			})
		}
	}
}

// callableThenFunction hands a call site a table with __call first, and the function it then
// calls without arguments second. The host has no description of the table for the site's
// cache, and the site must not take that for a description of the function: first is the
// first function of the chunk, proto 0 of a new State, the number an empty description
// reads as (issue #418). The kernel is warmed up on a host function, so that the site is
// compiled before it sees either.
const callableThenFunction = `
local function first(a, b) if a then return 1 end return 0 end
local callee = os.clock
local function kernel(n)
  local r = 0
  for i = 1, n do
    local t = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
    local u = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
    do local p, q, w = i, i, i end
    r = r + callee() + t - u
  end
  return r
end
for w = 1, 400 do first(false, w) first() end
for w = 1, 50 do kernel(3) end
for w = 1, 600 do kernel(0) end
callee = setmetatable({}, {__call = function() return 5 end})
local a = kernel(3)
callee = first
return a, kernel(3), kernel(10)`

// TestTiered_CallSiteSeesACallableValueFirst runs callableThenFunction in the interpreter,
// from heat under the default thresholds and under force-all, and requires the three to
// agree with each other and with lua5.1.
func TestTiered_CallSiteSeesACallableValueFirst(t *testing.T) {
	prog, err := wangshu.Compile([]byte(callableThenFunction), "callable")
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	run := func(st *wangshu.State) string {
		res, err := prog.Run(st)
		if err != nil {
			return "error: " + strings.SplitN(err.Error(), "\n", 2)[0]
		}
		parts := make([]string, len(res))
		for i, r := range res {
			parts[i] = r.Display()
		}
		return strings.Join(parts, " ")
	}
	interp := newInterpBaselineState()
	want := run(interp)
	if n := interp.GibbousEntries(); n != 0 {
		t.Errorf("the interpreter-only run entered compiled code %d times", n)
	}
	if want != "15 0 0" {
		t.Errorf("the interpreter returned %q, want 15 0 0 (what lua5.1 returns)", want)
	}
	for _, mode := range []struct {
		name  string
		setup func(st *wangshu.State)
	}{
		{"default thresholds", func(*wangshu.State) {}},
		{"force-all", func(st *wangshu.State) { st.SetForceAllPromote(true) }},
	} {
		t.Run(mode.name, func(t *testing.T) {
			st := wangshu.NewState(wangshu.Options{})
			mode.setup(st)
			if got := run(st); got != want {
				t.Errorf("returned %q, the interpreter %q", got, want)
			}
			if st.GibbousEntries() == 0 {
				t.Errorf("the run never entered compiled code")
			}
		})
	}
}
