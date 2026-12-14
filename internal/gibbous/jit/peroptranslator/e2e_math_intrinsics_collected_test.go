//go:build wangshu_p4 && wangshu_profile && ((amd64 && linux) || (arm64 && (linux || (darwin && cgo)) && !wangshu_qemu))

// e2e_math_intrinsics_collected_test.go — issue #372: a CALL site that
// inlines a math intrinsic recognizes its callee by the closure's value,
// which contains the closure's address. A script can drop every reference
// to math.sqrt; once the closure is collected, a new closure can be
// allocated at that address, and the site must not take it for math.sqrt.

package peroptranslator_test

import (
	"math"
	"strings"
	"testing"

	"github.com/Liam0205/wangshu"
	"github.com/Liam0205/wangshu/internal/gibbous/jit/peroptranslator"
)

// runOn compiles src and runs it on st, returning the displayed results.
func runOn(t *testing.T, st *wangshu.State, src string) string {
	t.Helper()
	prog, err := wangshu.Compile([]byte(src), "pj10collected")
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	res, err := prog.Run(st)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	parts := make([]string, len(res))
	for i, r := range res {
		parts[i] = r.Display()
	}
	return strings.Join(parts, " ")
}

// intrinsicTiers are the two ways the kernels below get compiled: forced, and
// from heat under a lowered entry threshold. interpreted is the number of
// calls of a kernel that the interpreter still runs before the next call
// compiles it on entry.
var intrinsicTiers = []struct {
	name        string
	setup       func(st *wangshu.State)
	interpreted int
}{
	{"force_all", func(st *wangshu.State) { st.SetForceAllPromote(true) }, 1},
	{"auto", func(st *wangshu.State) { st.SetHotThresholds(4, math.MaxUint32) }, 3},
}

// TestPJ10_MathIntrinsic_CollectedCalleeAddressReused warms a call site on
// math.sqrt, drops the function, collects, and allocates Lua closures until
// one sits where math.sqrt was. The site then has to call that closure.
func TestPJ10_MathIntrinsic_CollectedCalleeAddressReused(t *testing.T) {
	for _, tier := range intrinsicTiers {
		t.Run(tier.name, func(t *testing.T) {
			st := wangshu.NewState(wangshu.Options{})
			tier.setup(st)
			hits, cached := peroptranslator.IntrinsicHitCount.Load(), peroptranslator.CallICIntrinsicCount.Load()
			if got := runOn(t, st, `
ADDR372 = tostring(math.sqrt)
HOLD372 = {}
local s = math.sqrt
math.sqrt = nil
function G372(x) local r = 0 for i = 1, 3 do r = s(x) end return r end
function SETS372(f) s = f end
local r
for i = 1, 300 do r = G372(4) end
return r`); got != "2" {
				t.Fatalf("warm-up: G(4) = %s, want 2", got)
			}
			if peroptranslator.CallICIntrinsicCount.Load() == cached {
				t.Fatalf("no call site cached math.sqrt as an intrinsic: the kernel is not the shape this test is about")
			}
			if peroptranslator.IntrinsicHitCount.Load() == hits {
				t.Fatalf("the inline sqrt never ran: the call site is not on the intrinsic fast path")
			}

			hits = peroptranslator.IntrinsicHitCount.Load()
			got := runOn(t, st, `
SETS372(nil)
collectgarbage() collectgarbage()
local last
REUSED372 = false
for i = 1, 200 do
  local h = function(x) return 1000 end
  HOLD372[i] = h
  last = h
  if tostring(h) == ADDR372 then REUSED372 = true break end
end
SETS372(last)
return G372(4)`)
			if reused := st.GetGlobal("REUSED372").Display(); reused != "true" {
				t.Fatalf("no closure was allocated at the address math.sqrt had (REUSED372 = %s): the test hands the site no stale address", reused)
			}
			if got != "1000" {
				t.Errorf("G(4) with a Lua closure at math.sqrt's old address = %s, want 1000", got)
			}
			if n := peroptranslator.IntrinsicHitCount.Load() - hits; n != 0 {
				t.Errorf("the inline sqrt ran %d times for a closure that is not math.sqrt", n)
			}
		})
	}
}

// TestPJ10_MathIntrinsic_SiteTakesTheLuaFunctionThatReplacedIt warms a call site on
// math.floor, replaces math.floor with a Lua function and collects, so that the site hears
// that its callee is gone. The site then has to treat the Lua function as the first callee
// it sees and call its segment directly, as a site does that met the function without a
// collection in between: left off the fast paths for good, it would go through the host on
// every one of the calls. The warm-up calls the Lua function too, so it has native code when
// the site first sees it; a site that records a callee before that callee is compiled keeps
// going through the host, with or without a collection.
func TestPJ10_MathIntrinsic_SiteTakesTheLuaFunctionThatReplacedIt(t *testing.T) {
	const kernel = `
function K372R(n)
  local s = 0
  for i = 1, n do
    local t = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
    s = s + math.floor(i + 0.5) + t
  end
  return s
end
function MY372R(x) if x < 0 then return 0 end return x - 0.5 end
local a = 0
for w = 1, 400 do a = a + K372R(3) + MY372R(w) end
return a`
	const calls = 20 * 1000
	for _, tier := range intrinsicTiers {
		for _, collect := range []bool{true, false} {
			name := tier.name + "/the_old_function_is_collected"
			if !collect {
				name = tier.name + "/no_collection"
			}
			t.Run(name, func(t *testing.T) {
				st := wangshu.NewState(wangshu.Options{})
				tier.setup(st)
				hits := peroptranslator.IntrinsicHitCount.Load()
				if got := runOn(t, st, kernel); got != "150800" {
					t.Fatalf("warm-up returned %s, want 150800", got)
				}
				if peroptranslator.IntrinsicHitCount.Load() == hits {
					t.Fatalf("the inline floor never ran: the call site is not on the intrinsic fast path")
				}

				src := "math.floor = MY372R\n"
				if collect {
					src += "collectgarbage() collectgarbage()\n"
				}
				src += "local b = 0\nfor w = 1, 20 do b = b + K372R(1000) end\nreturn b"
				hits = peroptranslator.IntrinsicHitCount.Load()
				direct := peroptranslator.SegToSegHitCount.Load()
				if got := runOn(t, st, src); got != "21120000" {
					t.Errorf("after the replacement the kernel returned %s, want 21120000", got)
				}
				if n := peroptranslator.IntrinsicHitCount.Load() - hits; n != 0 {
					t.Errorf("the inline floor ran %d times for a Lua function", n)
				}
				// The first call after the replacement goes through the host and records
				// the Lua function; the others enter its segment from the kernel's.
				if n := peroptranslator.SegToSegHitCount.Load() - direct; n < calls-1 {
					t.Errorf("%d of the %d calls entered the Lua function's segment directly, want all but the first", n, calls)
				}
			})
		}
	}
}

// TestPJ10_MathIntrinsic_CalleeCollectedWhileTheTierIsOff is the first test with the tier
// switched off around the collection. The compiled kernel stays installed while the tier is
// off and runs again once it is back on, so its call site has to hear of the collection all
// the same.
func TestPJ10_MathIntrinsic_CalleeCollectedWhileTheTierIsOff(t *testing.T) {
	for _, tier := range intrinsicTiers {
		t.Run(tier.name, func(t *testing.T) {
			st := wangshu.NewState(wangshu.Options{})
			tier.setup(st)
			hits, cached := peroptranslator.IntrinsicHitCount.Load(), peroptranslator.CallICIntrinsicCount.Load()
			if got := runOn(t, st, `
ADDR372 = tostring(math.sqrt)
HOLD372 = {}
local s = math.sqrt
math.sqrt = nil
function G372(x) local r = 0 for i = 1, 3 do r = s(x) end return r end
function SETS372(f) s = f end
local r
for i = 1, 300 do r = G372(4) end
return r`); got != "2" {
				t.Fatalf("warm-up: G(4) = %s, want 2", got)
			}
			if peroptranslator.CallICIntrinsicCount.Load() == cached || peroptranslator.IntrinsicHitCount.Load() == hits {
				t.Fatalf("the call site is not on the intrinsic fast path after the warm-up")
			}

			st.SetTierEnabled(false)
			runOn(t, st, `
SETS372(nil)
collectgarbage() collectgarbage()
local last
REUSED372 = false
for i = 1, 200 do
  local h = function(x) return 1000 end
  HOLD372[i] = h
  last = h
  if tostring(h) == ADDR372 then REUSED372 = true break end
end
SETS372(last)`)
			if reused := st.GetGlobal("REUSED372").Display(); reused != "true" {
				t.Fatalf("no closure was allocated at the address math.sqrt had (REUSED372 = %s): the test hands the site no stale address", reused)
			}
			st.SetTierEnabled(true)

			hits, entries := peroptranslator.IntrinsicHitCount.Load(), st.GibbousEntries()
			if got := runOn(t, st, `return G372(4)`); got != "1000" {
				t.Errorf("G(4) with a Lua closure at math.sqrt's old address = %s, want 1000", got)
			}
			if st.GibbousEntries() == entries {
				t.Errorf("the kernel did not run as compiled code after the tier was switched back on")
			}
			if n := peroptranslator.IntrinsicHitCount.Load() - hits; n != 0 {
				t.Errorf("the inline sqrt ran %d times for a closure that is not math.sqrt", n)
			}
		})
	}
}

// TestPJ10_MathIntrinsic_CalleeCollectedDuringItsFirstCall covers the call
// that first shows math.sqrt to a compiled call site when that call is also
// the function's last use: the argument expression removes math.sqrt from
// the library table after the callee register was loaded, the result
// overwrites the register, and the collection at the end of the host call
// frees the closure. Whatever the site remembers of this call must not
// outlive the closure. In the next iteration a Lua closure allocated at the
// same address is installed as math.sqrt and reaches the site.
//
// The host switches on collection at every safepoint for that one run of
// the kernel; nothing else puts a collection between the result being
// stored and the call returning.
func TestPJ10_MathIntrinsic_CalleeCollectedDuringItsFirstCall(t *testing.T) {
	// Two Lua calls per iteration need enough other work per call for the
	// loop to be compiled to native code.
	pad := strings.Repeat("    local t = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10\n", 8)
	for _, tier := range intrinsicTiers {
		t.Run(tier.name, func(t *testing.T) {
			st := wangshu.NewState(wangshu.Options{})
			tier.setup(st)
			compiles, cached := peroptranslator.NativeCompileCount.Load(), peroptranslator.CallICIntrinsicCount.Load()
			runOn(t, st, `
ADDR372 = tostring(math.sqrt)
HOLD372 = {}
REUSED372 = false
-- The argument of the call, evaluated after the callee register was loaded.
local function arg()
  if DROP372 then math.sqrt = nil end
  return 4
end
-- Runs before the callee is loaded. In the second iteration it allocates closures until one
-- sits where math.sqrt was, and installs it as math.sqrt.
local function step(i)
  if DROP372 and i == 2 then
    local last
    for k = 1, 200 do
      local h = function(x) return 1000 end
      HOLD372[k] = h
      last = h
      if tostring(h) == ADDR372 then REUSED372 = true break end
    end
    math.sqrt = last
  end
end
function G372(n)
  local r = 0
  for i = 1, n do
`+pad+`    step(i)
    r = math.sqrt((arg()))
  end
  return r
end`)
			// The calls the interpreter runs fill the inline caches the native
			// translator asks for. The call that enters the compiled kernel for the
			// first time runs no iteration, so the compiled call site has seen no
			// callee when the dropping call arrives.
			for i := 0; i < tier.interpreted; i++ {
				runOn(t, st, `return G372(1)`)
			}
			runOn(t, st, `return G372(0)`)
			if n := peroptranslator.NativeCompileCount.Load() - compiles; n != 1 {
				t.Fatalf("%d functions were compiled to native code, want 1 (the kernel)", n)
			}
			if n := peroptranslator.CallICIntrinsicCount.Load() - cached; n != 0 {
				t.Fatalf("a compiled call site has cached an intrinsic %d times before the dropping call", n)
			}

			runOn(t, st, `DROP372 = true`)
			st.SetGCStressMode(true)
			got := runOn(t, st, `return G372(2)`)
			st.SetGCStressMode(false)
			if reused := st.GetGlobal("REUSED372").Display(); reused != "true" {
				t.Fatalf("no closure was allocated at the address math.sqrt had (REUSED372 = %s): math.sqrt was not collected during its call", reused)
			}
			if got != "1000" {
				t.Errorf("G(2) = %s, want 1000: the second iteration calls the Lua closure installed as math.sqrt", got)
			}
		})
	}
}

// TestPJ10_CallSite_LuaCalleeRecordedThoughAHostClosureWasFreed: a host
// closure freed during a call makes the call site drop its observation only
// when the observation is of a math intrinsic, whose address it would cache.
// Here the callee is a Lua function that removes math.sqrt; the host collects
// at every safepoint for that run, so the closure is freed at the callee's
// next allocation. The site records the Lua function all the same. The
// kernel runs one iteration, so a site that dropped the observation has
// recorded nothing.
func TestPJ10_CallSite_LuaCalleeRecordedThoughAHostClosureWasFreed(t *testing.T) {
	pad := strings.Repeat("    local t = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10\n", 8)
	for _, tier := range intrinsicTiers {
		t.Run(tier.name, func(t *testing.T) {
			st := wangshu.NewState(wangshu.Options{})
			tier.setup(st)
			compiles := peroptranslator.NativeCompileCount.Load()
			runOn(t, st, `
WEAK372 = setmetatable({}, {__mode = "v"})
WEAK372[1] = math.sqrt
local function callee(x)
  if DROP372 then
    DROP372 = false
    math.sqrt = nil
    local t = {}
    FREED372 = WEAK372[1] == nil
  end
  return x + 1
end
function G372(n)
  local r = 0
  for i = 1, n do
`+pad+`    r = callee(i)
  end
  return r
end`)
			// The kernel reads no global and no table, so nothing has to run
			// in the interpreter first: every call up to the one that compiles
			// it runs no iteration, and the compiled call site has seen no
			// callee when the dropping call arrives.
			for i := 0; i <= tier.interpreted; i++ {
				runOn(t, st, `return G372(0)`)
			}
			if n := peroptranslator.NativeCompileCount.Load() - compiles; n != 1 {
				t.Fatalf("%d functions were compiled to native code, want 1 (the kernel)", n)
			}
			warmed := peroptranslator.CallICWarmedCount.Load()
			runOn(t, st, `DROP372 = true`)
			st.SetGCStressMode(true)
			got := runOn(t, st, `return G372(1)`)
			st.SetGCStressMode(false)
			if freed := st.GetGlobal("FREED372").Display(); got != "2" || freed != "true" {
				t.Fatalf("G(1) = %s, FREED372 = %s, want 2 and true: math.sqrt has to be freed while the callee runs", got, freed)
			}
			if n := peroptranslator.CallICWarmedCount.Load() - warmed; n != 1 {
				t.Errorf("the call site recorded a Lua callee %d times, want 1", n)
			}
		})
	}
}

// TestPJ10_MathIntrinsic_SettledSiteIsNotRecordedAgain is about the sites
// that call a math intrinsic through the host every time: one that passes
// three arguments, which the segment does not inline, and one that went Stuck
// on a second intrinsic. The dispatcher sees the callee at each of those
// calls; once the slot is settled there is nothing to record, and the slot
// is left alone.
func TestPJ10_MathIntrinsic_SettledSiteIsNotRecordedAgain(t *testing.T) {
	const kernel = `
function G372(n)
  local s = 0
  for i = 1, n do
    local t = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
    s = s + %s + t
  end
  return s
end
local r
for w = 1, 300 do r = G372(3) end
return r`
	for _, c := range []struct {
		name, call, settle, want string
	}{
		// t adds up to 500500 + 1000 * 55; the call to 7 * 7 + (8 + ... + 1000).
		{"three arguments", "math.max(i, 3, 7)", ``, "1056021"},
		// The site is warmed up on math.sqrt; math.abs makes it Stuck.
		{"a stuck site", "math.sqrt(i)", `math.sqrt = math.abs`, "1056000"},
	} {
		for _, tier := range intrinsicTiers {
			t.Run(c.name+"/"+tier.name, func(t *testing.T) {
				st := wangshu.NewState(wangshu.Options{})
				tier.setup(st)
				runOn(t, st, strings.Replace(kernel, "%s", c.call, 1))
				runOn(t, st, c.settle+` return G372(3)`)

				entries := st.GibbousEntries()
				helpers, populated := peroptranslator.DispatchHelperCount.Load(), peroptranslator.CallICPopulateCount.Load()
				if got := runOn(t, st, `return G372(1000)`); got != c.want {
					t.Errorf("G(1000) = %s, want %s", got, c.want)
				}
				if st.GibbousEntries() == entries {
					t.Fatalf("the kernel did not run as compiled code")
				}
				if n := peroptranslator.DispatchHelperCount.Load() - helpers; n < 1000 {
					t.Fatalf("the kernel went to the host %d times in 1000 iterations: its call is not the kind this test is about", n)
				}
				if n := peroptranslator.CallICPopulateCount.Load() - populated; n != 0 {
					t.Errorf("the settled site was handed its callee %d more times", n)
				}
			})
		}
	}
}
