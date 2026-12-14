//go:build wangshu_p4 && wangshu_profile && ((amd64 && linux) || (arm64 && (linux || (darwin && cgo)) && !wangshu_qemu))

package crescent

import (
	"testing"

	"github.com/Liam0205/wangshu/internal/arena"
	"github.com/Liam0205/wangshu/internal/gibbous/jit/peroptranslator"
	"github.com/Liam0205/wangshu/internal/object"
	"github.com/Liam0205/wangshu/internal/value"
)

// hostClosureNumbered registers host functions until one gets the id want and returns a
// closure of it. A Lua closure keeps its proto id where a host closure keeps its host
// function id, and the two are numbered independently, so the closure returned here and a
// Lua closure of proto want hold the same number in the same field (issue #380).
func hostClosureNumbered(t *testing.T, st *State, want uint32, fn HostFn) arena.GCRef {
	t.Helper()
	for {
		id := st.RegisterHostFn(func(*State, []value.Value) ([]value.Value, *LuaError) { return nil, nil })
		if id > want {
			t.Fatalf("host function ids start past %d (got %d): the Lua function needs a higher proto id", want, id)
		}
		if id == want {
			st.hostFns.fns[id] = fn
			cl := st.MakeHostClosure(id)
			if got := object.ClosureProtoID(st.arena, cl); got != want {
				t.Fatalf("the host closure holds id %d, want %d", got, want)
			}
			return cl
		}
	}
}

func globalOf(st *State, name string) value.Value {
	v, _ := st.tableGet(st.globals, st.makeStringValue(name))
	return v
}

// TestP4_CallSiteWarmedOnALuaFunctionGetsAHostFunctionWithItsNumber: a call site in native
// code is warmed up on the Lua function zero, and is then handed a host function whose id is
// zero's proto id. The site's guard compares that number with the one it cached; it has to
// see that the callee is a host closure first, or the host builds a Lua frame for it.
func TestP4_CallSiteWarmedOnALuaFunctionGetsAHostFunctionWithItsNumber(t *testing.T) {
	st := New()
	runChunk(t, st, `
local function pad1() end
local function pad2() end
local function zero() return 0 end
local function kernel(n)
  local s = 0
  for i = 1, n do
    local t = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
    s = s + t + (zero() and 1 or 1)
  end
  return s
end
ZERO = zero
KERNEL = kernel
function SETZERO(f) zero = f end
R = false`)
	pid := object.ClosureProtoID(st.arena, value.GCRefOf(globalOf(st, "ZERO")))
	calls := 0
	host := hostClosureNumbered(t, st, pid, func(*State, []value.Value) ([]value.Value, *LuaError) {
		calls++
		return []value.Value{value.NumberValue(0)}, nil
	})
	st.SetGlobal("HOSTF", value.MakeGC(value.TagFunction, host))

	st.bridge.SetForceAllPromote(true)
	compiles, fast := peroptranslator.NativeCompileCount.Load(), peroptranslator.CallInlineFastHitCount.Load()
	runChunk(t, st, `KERNEL(20) KERNEL(20) KERNEL(20)`)
	if peroptranslator.NativeCompileCount.Load() == compiles {
		t.Fatalf("the kernel was not compiled to native code")
	}
	if peroptranslator.CallInlineFastHitCount.Load() == fast {
		t.Fatalf("the call site never passed its guard on the Lua function: it is not warmed up")
	}

	runChunk(t, st, `SETZERO(HOSTF)`)
	fast, entries := peroptranslator.CallInlineFastHitCount.Load(), st.GibbousEntries()
	if err := tryChunk(t, st, `R = KERNEL(2)`); err != nil {
		t.Fatalf("calling the host function through the warmed site: %v", err)
	}
	if st.GibbousEntries() == entries {
		t.Errorf("the kernel did not run as compiled code")
	}
	// (1 + 55 + 1) + (2 + 55 + 1)
	if r := globalOf(st, "R"); !value.IsNumber(r) || value.AsNumber(r) != 115 {
		t.Errorf("kernel(2) = %s, want 115", debugVal(st, r))
	}
	if calls != 2 {
		t.Errorf("the host function ran %d times, want 2", calls)
	}
	if n := peroptranslator.CallInlineFastHitCount.Load() - fast; n != 0 {
		t.Errorf("the guard passed %d times for the host closure", n)
	}
}

// TestP4_SegmentCallSiteGetsAHostFunctionWithItsCalleesNumber is the same for a site that
// calls straight into the callee's native code: fib calls itself through an upvalue, the
// upvalue is replaced by a host function whose id is fib's proto id, and fib is called once
// more through another reference. The site must not jump into fib's code with a host closure
// as the callee.
func TestP4_SegmentCallSiteGetsAHostFunctionWithItsCalleesNumber(t *testing.T) {
	st := New()
	runChunk(t, st, `
local function pad1() end
local function pad2() end
local function fib(n) if n < 2 then return n else return fib(n - 1) + fib(n - 2) end end
FIB = fib
function SETFIB(f) fib = f end
R = false`)
	pid := object.ClosureProtoID(st.arena, value.GCRefOf(globalOf(st, "FIB")))
	calls := 0
	host := hostClosureNumbered(t, st, pid, func(_ *State, args []value.Value) ([]value.Value, *LuaError) {
		calls++
		return []value.Value{args[0]}, nil
	})
	st.SetGlobal("HOSTF", value.MakeGC(value.TagFunction, host))

	st.bridge.SetForceAllPromote(true)
	seg := peroptranslator.SegToSegHitCount.Load()
	runChunk(t, st, `R = FIB(20)`)
	if r := globalOf(st, "R"); !value.IsNumber(r) || value.AsNumber(r) != 6765 {
		t.Fatalf("fib(20) = %s, want 6765", debugVal(st, r))
	}
	if peroptranslator.SegToSegHitCount.Load() == seg {
		t.Fatalf("fib never called itself segment to segment: the site under test is not the one this test is about")
	}

	runChunk(t, st, `SETFIB(HOSTF)`)
	seg = peroptranslator.SegToSegHitCount.Load()
	if err := tryChunk(t, st, `R = FIB(7)`); err != nil {
		t.Fatalf("calling the host function through the warmed site: %v", err)
	}
	// fib(7) with the upvalue replaced is host(6) + host(5).
	if r := globalOf(st, "R"); !value.IsNumber(r) || value.AsNumber(r) != 11 {
		t.Errorf("fib(7) = %s, want 11", debugVal(st, r))
	}
	if calls != 2 {
		t.Errorf("the host function ran %d times, want 2", calls)
	}
	if n := peroptranslator.SegToSegHitCount.Load() - seg; n != 0 {
		t.Errorf("the site entered native code %d times with the host closure as its callee", n)
	}
}
