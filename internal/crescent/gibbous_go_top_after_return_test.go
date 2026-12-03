//go:build wangshu_p3 && wangshu_profile

package crescent

import (
	"testing"

	"github.com/Liam0205/wangshu/internal/object"
	"github.com/Liam0205/wangshu/internal/value"
)

// TestPW10ZeroCross_GoTopAfterReturnFast: g→f→work with f and work promoted. work's RETURN
// tears its frame down in Wasm and f restores its own top in the top word, with no trip to Go.
// f then runs a generic for whose iterator is a Lua function: the TFORLOOP helper calls it
// from Go and builds its frame at th.top. With th.top still at work's top, that is inside f's
// registers, and the sixteen locals f sums up afterwards are overwritten (issue #387).
func TestPW10ZeroCross_GoTopAfterReturnFast(t *testing.T) {
	src := `
local function iter(s, c) if c < 3 then return c + 1 end end
local function work(x) return x * 2 end
local function f(b)
  local p = work(b)
  local l1, l2, l3, l4, l5, l6, l7, l8 = 1, 2, 3, 4, 5, 6, 7, 8
  local l9, l10, l11, l12, l13, l14, l15, l16 = 9, 10, 11, 12, 13, 14, 15, 16
  local z = 0
  for i in iter, nil, 0 do z = z + i end
  return l1 + l2 + l3 + l4 + l5 + l6 + l7 + l8 + l9 + l10 + l11 + l12 + l13 + l14 + l15 + l16 + z + p
end
local function g(b) return f(b) + 1000 end
return g, f, work`
	st, mainCl := loadFn(t, src)
	rets, err := st.Call(value.GCRefOf(mainCl), nil, 3)
	if err != nil {
		t.Fatalf("run main: %v", err)
	}
	gVal, fVal, workVal := rets[0], rets[1], rets[2]
	args := []value.Value{value.NumberValue(20)}
	// 136 for the locals, 6 from the loop, 40 from work, 1000 from g.
	const want = 1182
	got, e := st.Call(value.GCRefOf(gVal), args, 1)
	if e != nil || value.AsNumber(got[0]) != want {
		t.Fatalf("interpreted g(20) = %v, %v; want %d", got, e, want)
	}
	fPid := object.ClosureProtoID(st.arena, value.GCRefOf(fVal))
	workPid := object.ClosureProtoID(st.arena, value.GCRefOf(workVal))
	if !promoteProto(st, workPid) || !promoteProto(st, fPid) {
		t.Fatal("f or work was not promoted")
	}

	beforeHits, beforeInd := st.doReturnHits, st.indirectCalls
	got, e = st.Call(value.GCRefOf(gVal), args, 1)
	if e != nil {
		t.Fatalf("g(20) with f and work promoted: %v", e)
	}
	if value.AsNumber(got[0]) != want {
		t.Errorf("g(20) with f and work promoted = %v, want %d", value.AsNumber(got[0]), want)
	}
	// The case only says something when work's return took the Wasm path: f called it through
	// call_indirect, and the one DoReturn is f returning to g, which the interpreter runs.
	if n := st.indirectCalls - beforeInd; n < 1 {
		t.Errorf("f did not reach work through call_indirect (%d direct calls)", n)
	}
	if n := st.doReturnHits - beforeHits; n != 1 {
		t.Errorf("DoReturn ran %d times, want 1: work's return has to tear its frame down in Wasm", n)
	}
}

// TestSyncCurFromSeg_TakesTheTopFromItsWord: compiled code writes the top word without telling
// Go. The sync at the Go boundary has to take th.top from it in both states it can find the
// frame depth in: unchanged, which is what a caller that restored its top after a call looks
// like once an earlier sync took the depth over, and one frame deeper on the Go side than in
// the depth word, which is a callee that tore its frame down in Wasm.
func TestSyncCurFromSeg_TakesTheTopFromItsWord(t *testing.T) {
	st, mainCl := loadFn(t, `return 1`)
	if _, err := st.Call(value.GCRefOf(mainCl), nil, 1); err != nil {
		t.Fatalf("run main: %v", err)
	}
	th := st.mainTh
	if th.topWordRef == 0 || th.ciDepthWordRef == 0 {
		t.Fatal("the main thread has no top or depth word")
	}
	if th.ciDepth != 0 {
		t.Fatalf("frame depth %d after the call, want 0", th.ciDepth)
	}
	th.ensureStack(32)

	th.setTop(5)
	th.arena.SetWordAt(th.topWordRef, 17)
	th.syncCurFromSeg()
	if th.top != 17 || th.ciDepth != 0 {
		t.Errorf("depth unchanged: top %d, depth %d after the sync; want 17 and 0", th.top, th.ciDepth)
	}

	th.setTop(5)
	th.arena.SetWordAt(th.topWordRef, 23)
	th.ciDepth = 1 // Go still has the frame the depth word no longer counts
	th.syncCurFromSeg()
	if th.top != 23 || th.ciDepth != 0 {
		t.Errorf("Go one frame deeper than the word: top %d, depth %d after the sync; want 23 and 0", th.top, th.ciDepth)
	}
	th.setTop(0)
}

// TestSafepoint_FinalizerAfterReturnFast: the back-edge safepoint is a helper too, and a
// collection it starts can call a finalizer written in Lua (issue #395). f calls work, which
// returns in Wasm, fills sixteen locals and runs a loop that reaches Go only through the
// safepoint of its back edge. Under the stress mode that safepoint collects, the userdata
// registered below is dead, and its __gc handler runs there. Its frame goes where Go has the
// top of the stack: with work's top that is in the middle of f's locals.
//
// The second handler recurses three hundred levels deep, which moves the value stack: the
// safepoint then has to tell f that its registers are somewhere else, as the other helpers do
// (issue #394). No script reaches either case yet, because nothing registers a finalizer
// outside tests.
//
// The safepoint has two ways out: with a step budget armed it charges the work done and
// checks the budget first. The third case goes that way.
func TestSafepoint_FinalizerAfterReturnFast(t *testing.T) {
	for _, c := range []struct {
		name, handler string
		budget        int64
	}{
		{"a_handler_with_a_frame_of_its_own", "shallow", 0},
		{"a_handler_that_moves_the_value_stack", "deep", 0},
		{"a_handler_that_moves_the_value_stack_under_a_step_budget", "deep", 1 << 30},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := `
local ran = 0
local function rec(n)
  if n == 0 then return 0 end
  local a, b, c, d, e, f = 1, 2, 3, 4, 5, 6
  return 1 + rec(n - 1)
end
local function shallow(u)
  local a, b, c, d, e, f = 21, 22, 23, 24, 25, 26
  ran = ran + a + b + c + d + e + f
end
local function deep(u) ran = ran + rec(300) end
local function work(x) return x * 2 end
local function f(b)
  local p = work(b)
  local l1, l2, l3, l4, l5, l6, l7, l8 = 1, 2, 3, 4, 5, 6, 7, 8
  local l9, l10, l11, l12, l13, l14, l15, l16 = 9, 10, 11, 12, 13, 14, 15, 16
  local i = 0
  while i < 3 do i = i + 1 end
  local m1, m2 = l1 + 100, l2 + 200
  return l1 + l2 + l3 + l4 + l5 + l6 + l7 + l8 + l9 + l10 + l11 + l12 + l13 + l14 + l15 + l16 + p + i + m1 + m2
end
local function g(b) return f(b) + 1000 end
local function count() return ran end
return g, f, work, count, ` + c.handler
			st, mainCl := loadFn(t, src)
			rets, err := st.Call(value.GCRefOf(mainCl), nil, 5)
			if err != nil {
				t.Fatalf("run main: %v", err)
			}
			gVal, fVal, workVal, countVal, handler := rets[0], rets[1], rets[2], rets[3], rets[4]
			args := []value.Value{value.NumberValue(20)}
			// 136 for the locals, 40 from work, 3 from the loop, 101 and 202, 1000 from g.
			const want = 1482
			got, e := st.Call(value.GCRefOf(gVal), args, 1)
			if e != nil || value.AsNumber(got[0]) != want {
				t.Fatalf("interpreted g(20) = %v, %v; want %d", got, e, want)
			}
			fPid := object.ClosureProtoID(st.arena, value.GCRefOf(fVal))
			workPid := object.ClosureProtoID(st.arena, value.GCRefOf(workVal))
			if !promoteProto(st, workPid) || !promoteProto(st, fPid) {
				t.Fatal("f or work was not promoted")
			}

			// A dead userdata whose metatable, kept alive by a global, has the handler as __gc.
			ud := object.AllocUserdata(st.arena, 8)
			st.gc.LinkSweep(ud)
			meta := st.allocTable(0, 8)
			gcKey := value.MakeGC(value.TagString, st.gc.Intern([]byte("__gc")))
			if e := st.tableSet(meta, gcKey, handler); e != nil {
				t.Fatalf("set __gc: %v", e)
			}
			object.SetUserdataMeta(st.arena, ud, meta)
			st.SetGlobal("meta395", value.MakeGC(value.TagTable, meta))
			st.gc.RegisterFinalizer(ud)

			if c.budget > 0 {
				st.SetStepBudget(c.budget)
			}
			st.SetGCStressMode(true)
			beforeSafe, beforeInd := st.safepointCalls, st.indirectCalls
			got, e = st.Call(value.GCRefOf(gVal), args, 1)
			st.SetGCStressMode(false)
			st.SetStepBudget(0)
			if e != nil {
				t.Fatalf("g(20) with f and work promoted: %v", e)
			}
			if value.AsNumber(got[0]) != want {
				t.Errorf("g(20) with f and work promoted = %v, want %d", value.AsNumber(got[0]), want)
			}
			if n := st.indirectCalls - beforeInd; n < 1 {
				t.Errorf("f did not reach work through call_indirect (%d direct calls)", n)
			}
			if n := st.safepointCalls - beforeSafe; n < 1 {
				t.Errorf("f's loop never went to the safepoint helper")
			}
			ranWant := float64(141)
			if c.handler == "deep" {
				ranWant = 300
			}
			ran, e := st.Call(value.GCRefOf(countVal), nil, 1)
			if e != nil || value.AsNumber(ran[0]) != ranWant {
				t.Errorf("the handler left %v, %v; want %v: it did not run exactly once", ran, e, ranWant)
			}
		})
	}
}

// TestAllocatingHelpers_FinalizerMovesTheStack: NEWTABLE, SETLIST and CLOSURE go through
// helpers that end in a collection, and a finalizer that collection calls can move the value
// stack just as the one of the back-edge safepoint can. f has no loop, so the statement under
// test is the only place where the stress mode collects before f sums up its locals, and the
// __gc handler of the userdata registered below recurses three hundred levels deep.
//
// In the first and the last case the userdata is dead from the start and the handler runs in
// the first collection, the one of the helper under test. A table constructor with elements
// runs NEWTABLE before SETLIST, so there the userdata is held by an upvalue until drop, called
// in the middle of the constructor, lets go of it: storing to an upvalue and returning reach no
// safepoint, and the next collection is the one in the SETLIST helper.
//
// No script reaches this yet, because nothing registers a finalizer outside tests.
func TestAllocatingHelpers_FinalizerMovesTheStack(t *testing.T) {
	for _, c := range []struct {
		name, stmt string
		held       bool
	}{
		{"newtable", "local tt = {}", false},
		{"setlist", "local tt = {b, drop(), b}", true},
		{"closure", "local tt = function() return b end", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := `
local ran = 0
local hold
local function sethold(u) hold = u end
local function drop() hold = nil return 0 end
local function rec(n)
  if n == 0 then return 0 end
  local a, b, c, d, e, f = 1, 2, 3, 4, 5, 6
  return 1 + rec(n - 1)
end
local function deep(u) ran = ran + rec(300) end
local function f(b)
  local l1, l2, l3, l4, l5, l6, l7, l8 = 1, 2, 3, 4, 5, 6, 7, 8
  local l9, l10, l11, l12, l13, l14, l15, l16 = 9, 10, 11, 12, 13, 14, 15, 16
  ` + c.stmt + `
  local m1, m2 = l1 + 100, l2 + 200
  return l1 + l2 + l3 + l4 + l5 + l6 + l7 + l8 + l9 + l10 + l11 + l12 + l13 + l14 + l15 + l16 + b + m1 + m2
end
local function g(b) return f(b) + 1000 end
local function count() return ran end
return g, f, count, deep, sethold`
			st, mainCl := loadFn(t, src)
			rets, err := st.Call(value.GCRefOf(mainCl), nil, 5)
			if err != nil {
				t.Fatalf("run main: %v", err)
			}
			gVal, fVal, countVal, handler, setHold := rets[0], rets[1], rets[2], rets[3], rets[4]
			args := []value.Value{value.NumberValue(20)}
			// 136 for the locals, 20, 101 and 202, 1000 from g.
			const want = 1459
			got, e := st.Call(value.GCRefOf(gVal), args, 1)
			if e != nil || value.AsNumber(got[0]) != want {
				t.Fatalf("interpreted g(20) = %v, %v; want %d", got, e, want)
			}
			if !promoteProto(st, object.ClosureProtoID(st.arena, value.GCRefOf(fVal))) {
				t.Fatal("f was not promoted")
			}

			ud := object.AllocUserdata(st.arena, 8)
			st.gc.LinkSweep(ud)
			meta := st.allocTable(0, 8)
			gcKey := value.MakeGC(value.TagString, st.gc.Intern([]byte("__gc")))
			if e := st.tableSet(meta, gcKey, handler); e != nil {
				t.Fatalf("set __gc: %v", e)
			}
			object.SetUserdataMeta(st.arena, ud, meta)
			st.SetGlobal("meta395", value.MakeGC(value.TagTable, meta))
			st.gc.RegisterFinalizer(ud)
			if c.held {
				if _, e := st.Call(value.GCRefOf(setHold), []value.Value{value.MakeGC(value.TagUserdata, ud)}, 0); e != nil {
					t.Fatalf("sethold: %v", e)
				}
			}

			st.SetGCStressMode(true)
			before := st.GibbousEntries()
			got, e = st.Call(value.GCRefOf(gVal), args, 1)
			st.SetGCStressMode(false)
			if e != nil {
				t.Fatalf("g(20) with f promoted: %v", e)
			}
			if value.AsNumber(got[0]) != want {
				t.Errorf("g(20) with f promoted = %v, want %d", value.AsNumber(got[0]), want)
			}
			if n := st.GibbousEntries() - before; n != 1 {
				t.Errorf("compiled code was entered %d times, want 1: f did not run compiled", n)
			}
			ran, e := st.Call(value.GCRefOf(countVal), nil, 1)
			if e != nil || value.AsNumber(ran[0]) != 300 {
				t.Errorf("the handler left %v, %v; want 300: it did not run exactly once", ran, e)
			}
		})
	}
}
