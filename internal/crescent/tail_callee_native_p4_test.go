//go:build wangshu_p4 && wangshu_profile

package crescent

import (
	"testing"

	"github.com/Liam0205/wangshu/internal/object"
	"github.com/Liam0205/wangshu/internal/value"
)

// TestTailCalleeNativeChainStopsAtTheWatermark: two compiled methods that tail
// call each other. Each level of such a chain is a Go call inside a Go call
// (Run, TailCall, Run, ...), which TailCall counts in luaReentry, and at the
// re-entry watermark it hands the callee to the interpreter, where the rest of
// the chain costs no Go depth. The end of the chain adds OBS, a table whose
// __add handler is a host function that records the depth it sees there (a
// function that called it by name would not be compiled), and whether the
// frame it is called from is marked as one that runs compiled code. The
// warm-up ends the chain in both methods: the native translator declines a
// function with an instruction that has never run.
func TestTailCalleeNativeChainStopsAtTheWatermark(t *testing.T) {
	const src = `local O = {}
function O.a(self, n, acc)
  local s = 0
  for i = 1, 3 do s = s + i end
  if n == 0 then return acc + OBS end
  return self:b(n - 1, acc + s)
end
function O.b(self, n, acc)
  local s = 0
  for i = 1, 3 do s = s + i end
  if n == 0 then return acc + OBS end
  return self:a(n - 1, acc + s)
end
local function run(n) local r = O:a(n, 0) return r end
function RUN(n) local r = run(n) return r end
A, B = O.a, O.b
for i = 1, 300 do run(4) run(3) end`
	st, mainCl := loadFnP4(t, src)
	var reentry, ccalls, frames int
	var compiled bool
	id := st.RegisterHostFn(func(s *State, args []value.Value) ([]value.Value, *LuaError) {
		reentry, ccalls, frames = s.luaReentry, s.nCcalls, s.runningThread.ciDepth
		compiled = currentCI(s.runningThread).Gibbous()
		return args[:1], nil
	})
	obs, meta := st.allocTable(0, 0), st.allocTable(0, 8)
	_ = st.tableSet(meta, st.makeStringValue("__add"), value.MakeGC(value.TagFunction, st.MakeHostClosure(id)))
	st.SetMeta(obs, meta)
	st.SetGlobal("OBS", value.MakeGC(value.TagTable, obs))
	if _, err := st.Call(value.GCRefOf(mainCl), nil, 0); err != nil {
		t.Fatalf("warm-up run: %v", err)
	}
	for _, name := range []string{"A", "B"} {
		cl := value.GCRefOf(st.GetGlobal(name))
		code := st.bridge.GibbousCodeOf(st.protos[object.ClosureProtoID(st.arena, cl)])
		if code == nil || !isPJ10NativeCode(code) {
			t.Fatalf("method %s has no native code after the warm-up: the chain is not the one this test is about", name)
		}
	}
	st.bridge.SetForceAllPromote(true)
	call := func(n int) int64 {
		t.Helper()
		before := st.gibbousEntries
		res, err := st.Call(value.GCRefOf(st.GetGlobal("RUN")), []value.Value{value.NumberValue(float64(n))}, 1)
		if err != nil {
			t.Fatalf("RUN(%d): %v", n, err)
		}
		if got, want := value.AsNumber(res[0]), float64(6*n); got != want {
			t.Errorf("RUN(%d) = %v, want %v", n, got, want)
		}
		return st.gibbousEntries - before
	}
	call(1) // compiles RUN and run on their way in
	// No tail call: RUN, run and the first method are entered.
	if entries := call(0); entries != 3 {
		t.Fatalf("RUN(0) entered compiled code %d times, want 3", entries)
	}
	if !compiled {
		t.Errorf("RUN(0): the method's frame is not marked as running compiled code")
	}
	base, baseFrames := reentry, frames
	// A tail callee runs native code while the Go depth, the C calls plus the Lua
	// re-entries, is under the watermark. The handler itself is one of the C calls
	// it sees.
	most := gibbousReentryCCallCap - (ccalls - 1) - base
	for _, n := range []int{1, 2, 10, most - 1, most, most + 1, most + 50, 5000, 300000} {
		// Each level under the watermark is one more entry and one more re-entry.
		// The first level past it is one more re-entry too, for the interpreter
		// that runs the rest of the chain. The frames do not grow: every level
		// reuses the frame of the one before.
		levels, wantReentry := n, base+n
		if n > most {
			levels, wantReentry = most, base+most+1
		}
		entries := call(n)
		if int(entries) != 3+levels {
			t.Errorf("RUN(%d) entered compiled code %d times, want %d", n, entries, 3+levels)
		}
		if reentry != wantReentry {
			t.Errorf("RUN(%d): the end of the chain sees %d Lua re-entries, want %d", n, reentry, wantReentry)
		}
		if frames != baseFrames {
			t.Errorf("RUN(%d): %d frames at the end of the chain, %d with no tail call", n, frames, baseFrames)
		}
		// The frame at the end of the chain is marked exactly when native code runs
		// on it: whoever entered the chain pops a marked frame after an error.
		if compiled != (n <= most) {
			t.Errorf("RUN(%d): the frame at the end of the chain is marked as compiled: %v, want %v", n, compiled, n <= most)
		}
	}
	if st.luaReentry != 0 {
		t.Errorf("luaReentry is %d after the calls returned", st.luaReentry)
	}
}

// TestTailCalleeCodeOfAnotherKindIsRemembered: a tail callee whose compiled code
// is not the native translator's is run by the interpreter, and the State
// remembers that about its proto, so that the next tail call to it does not ask
// the bridge again. A callee with native code is not remembered that way.
func TestTailCalleeCodeOfAnotherKindIsRemembered(t *testing.T) {
	const src = `local O = {}
function O.short(self, n, a) return n + a end
function O.loop(self, n, a)
  local s = 0
  for i = 1, n do s = s + a end
  return s
end
local function viaShort(o, n) return o:short(n, 2, 3, 4, 5, 6) end
local function viaLoop(o, n) return o:loop(n, 2, 3, 4, 5, 6) end
SHORT, LOOP = O.short, O.loop
local sum = 0
for i = 1, 300 do sum = sum + viaShort(O, 3) + viaLoop(O, 3) end
return sum`
	st, mainCl := loadFnP4(t, src)
	res, err := st.Call(value.GCRefOf(mainCl), nil, 1)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if got := value.AsNumber(res[0]); got != 300*(5+6) {
		t.Fatalf("the chunk returned %v, want %v", got, 300*(5+6))
	}
	pidOf := func(name string) uint32 {
		return object.ClosureProtoID(st.arena, value.GCRefOf(st.GetGlobal(name)))
	}
	short, loop := pidOf("SHORT"), pidOf("LOOP")
	if code := st.bridge.GibbousCodeOf(st.protos[short]); code == nil || isPJ10NativeCode(code) {
		t.Fatalf("the short method's code is %v: this test needs compiled code that is not the native translator's", code)
	}
	if code := st.bridge.GibbousCodeOf(st.protos[loop]); code == nil || !isPJ10NativeCode(code) {
		t.Fatalf("the method with a loop has no native code")
	}
	remembered := func(pid uint32) bool {
		return int(pid) < len(st.codeNotNative) && st.codeNotNative[pid]
	}
	if !remembered(short) {
		t.Errorf("the short method's proto is not remembered as one whose code is not native")
	}
	if remembered(loop) {
		t.Errorf("the proto of the method with native code is remembered as one whose code is not native")
	}
	for pid := range st.codeNotNative {
		if st.codeNotNative[pid] && uint32(pid) != short {
			t.Errorf("proto %d is remembered as one whose code is not native; only the short method (proto %d) was tail called with such code", pid, short)
		}
	}
}
