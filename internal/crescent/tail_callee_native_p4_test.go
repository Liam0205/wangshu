//go:build wangshu_p4 && wangshu_profile

package crescent

import (
	"testing"

	"github.com/Liam0205/wangshu/internal/bytecode"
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

// TestTailCalleeKindIsDecidedOncePerProto: who runs a tail callee is decided the
// first time it is tail called with compiled code, and kept for its proto. A
// callee whose compiled code is not the native translator's is interpreted,
// with or without a loop, and so is one with native code and no loop in its
// body, however long; a callee with native code and a loop runs that code. A
// function that is never tail called is not decided at all.
func TestTailCalleeKindIsDecidedOncePerProto(t *testing.T) {
	const src = `local O = {}
function O.short(self, n, a) return n + a end
function O.branch(self, n, a)
  if n > a then return n - a end
  return a - n
end
function O.loop(self, n, a)
  local s = 0
  for i = 1, n do s = s + a end
  return s
end
function O.fixed(self, n, a)
  local s = 0
  for i = 1, 10 do s = s + 2 end
  return s
end
function O.long(self, n, a)
  if n > a then
    local x = n
    x = x * 2 + a  x = x * 2 + a  x = x * 2 + a  x = x * 2 + a
    x = x * 2 + a  x = x * 2 + a  x = x * 2 + a
    return x
  end
  return a - n
end
local function viaShort(o, n) return o:short(n, 2, 3, 4, 5, 6) end
local function viaBranch(o, n) return o:branch(n, 2, 3, 4, 5, 6) end
local function viaLoop(o, n) return o:loop(n, 2, 3, 4, 5, 6) end
local function viaLong(o, n) return o:long(n, 2, 3, 4, 5, 6) end
local function viaFixed(o, n) return o:fixed(n, 2, 3, 4, 5, 6) end
SHORT, BRANCH, LOOP, LONG, FIXED, VIA = O.short, O.branch, O.loop, O.long, O.fixed, viaLoop
function ONCESHORT() local r = viaShort(O, 3) return r end
function ONCEBRANCH() local r = viaBranch(O, 3) return r end
function ONCELOOP() local r = viaLoop(O, 3) return r end
function ONCELONG() local r = viaLong(O, 3) return r end
function ONCEFIXED() local r = viaFixed(O, 3) return r end
local sum = 0
for i = 1, 300 do sum = sum + viaShort(O, 3) + viaBranch(O, 3) + viaLoop(O, 3) + viaLong(O, 3) + viaFixed(O, 3) end
return sum`
	st, mainCl := loadFnP4(t, src)
	before := st.gibbousEntries
	res, err := st.Call(value.GCRefOf(mainCl), nil, 1)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	// long(3, 2): x goes 3, 8, 18, ... seven times: 3 * 128 + 2 * 127.
	if got, want := value.AsNumber(res[0]), float64(300*(5+1+6+638+20)); got != want {
		t.Fatalf("the chunk returned %v, want %v", got, want)
	}
	pidOf := func(name string) uint32 {
		return object.ClosureProtoID(st.arena, value.GCRefOf(st.GetGlobal(name)))
	}
	short, branch, loop, long, via := pidOf("SHORT"), pidOf("BRANCH"), pidOf("LOOP"), pidOf("LONG"), pidOf("VIA")
	fixed := pidOf("FIXED")
	for _, pid := range []uint32{short, fixed} {
		if code := st.bridge.GibbousCodeOf(st.protos[pid]); code == nil || isPJ10NativeCode(code) {
			t.Fatalf("the code of proto %d (line %d) is %v: this test needs compiled code that is not the native translator's for the short method and the one with a fixed loop",
				pid, st.protos[pid].LineDefined, code)
		}
	}
	for _, pid := range []uint32{branch, loop, long} {
		if code := st.bridge.GibbousCodeOf(st.protos[pid]); code == nil || !isPJ10NativeCode(code) {
			t.Fatalf("proto %d (line %d) has no native code: this test needs it for the methods with a branch, with a loop and with a long body",
				pid, st.protos[pid].LineDefined)
		}
	}
	for _, c := range []struct {
		name string
		pid  uint32
		loop bool
	}{
		{"the method with a branch", branch, false},
		{"the method with a loop", loop, true},
		{"the method with a long body", long, false},
		{"the method with a fixed loop", fixed, true},
	} {
		if got := hasBackEdge(st.protos[c.pid]); got != c.loop {
			t.Fatalf("%s: hasBackEdge = %v, want %v", c.name, got, c.loop)
		}
	}
	kindOf := func(pid uint32) tailCalleeKind {
		if int(pid) >= len(st.tailCallee) {
			return tailCalleeUnknown
		}
		return st.tailCallee[pid]
	}
	for _, c := range []struct {
		name string
		pid  uint32
		want tailCalleeKind
	}{
		{"the short method", short, tailCalleeInterpreted},
		{"the method with a branch", branch, tailCalleeInterpreted},
		{"the method with a loop", loop, tailCalleeNative},
		{"the method with a long body", long, tailCalleeInterpreted},
		{"the method with a fixed loop", fixed, tailCalleeInterpreted},
		{"a function that is never a tail callee", via, tailCalleeUnknown},
	} {
		if got := kindOf(c.pid); got != c.want {
			t.Errorf("%s (proto %d) is recorded as kind %d, want %d", c.name, c.pid, got, c.want)
		}
	}
	for pid, kind := range st.tailCallee {
		if p := uint32(pid); kind != tailCalleeUnknown && p != short && p != branch && p != loop && p != long && p != fixed {
			t.Errorf("proto %d is recorded as kind %d; only the five methods were tail called", pid, kind)
		}
	}
	// What was decided is what happens. Each ONCE function calls its caller
	// without a tail call; the first call compiles it on its way in, the second
	// enters it and the caller as compiled code, and of the five callees only
	// the method with native code and a loop is entered as well.
	if st.gibbousEntries == before {
		t.Fatalf("the warm-up never entered compiled code")
	}
	st.bridge.SetForceAllPromote(true)
	for _, c := range []struct {
		name string
		want int64
	}{{"ONCESHORT", 2}, {"ONCEBRANCH", 2}, {"ONCELOOP", 3}, {"ONCELONG", 2}, {"ONCEFIXED", 2}} {
		fn := value.GCRefOf(st.GetGlobal(c.name))
		if _, err := st.Call(fn, nil, 1); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		entries := st.gibbousEntries
		if _, err := st.Call(fn, nil, 1); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := st.gibbousEntries - entries; got != c.want {
			t.Errorf("%s entered compiled code %d times, want %d", c.name, got, c.want)
		}
	}
}

// TestHasBackEdge: the four kinds of loop each compile to an instruction that
// jumps backwards, and branches alone do not.
func TestHasBackEdge(t *testing.T) {
	for _, c := range []struct {
		name, body string
		want       bool
	}{
		{"numeric for", `local s = 0 for i = 1, n do s = s + i end return s`, true},
		{"generic for", `local s = 0 for _, v in next, n do s = s + v end return s`, true},
		{"while", `local s = 0 while n > 0 do n = n - 1 s = s + 1 end return s`, true},
		{"repeat", `local s = 0 repeat n = n - 1 s = s + 1 until n <= 0 return s`, true},
		{"if and else", `if n > 0 then return n elseif n < 0 then return -n else return 0 end`, false},
		{"and, or", `local v = n and n > 0 or false return v`, false},
		{"straight", `return n + 1`, false},
	} {
		st, _ := loadFnP4(t, `function F(n) `+c.body+` end`)
		var proto *bytecode.Proto
		for _, p := range st.protos {
			if p.LineDefined != 0 {
				proto = p
			}
		}
		if proto == nil {
			t.Fatalf("%s: no proto for F", c.name)
		}
		if got := hasBackEdge(proto); got != c.want {
			t.Errorf("%s: hasBackEdge = %v, want %v", c.name, got, c.want)
		}
	}
}
