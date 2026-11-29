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
// Go. The sync at the Go boundary has to take th.top from it even when the frame depth did not
// change, which is what a caller that restored its top after a call looks like.
func TestSyncCurFromSeg_TakesTheTopFromItsWord(t *testing.T) {
	st, mainCl := loadFn(t, `return 1`)
	if _, err := st.Call(value.GCRefOf(mainCl), nil, 1); err != nil {
		t.Fatalf("run main: %v", err)
	}
	th := st.mainTh
	if th.topWordRef == 0 || th.ciDepthWordRef == 0 {
		t.Fatal("the main thread has no top or depth word")
	}
	th.ensureStack(32)
	th.setTop(5)
	depth := th.ciDepth
	th.arena.SetWordAt(th.topWordRef, 17)
	th.syncCurFromSeg()
	if th.top != 17 {
		t.Errorf("th.top = %d after the sync, want 17 from the word", th.top)
	}
	if th.ciDepth != depth {
		t.Errorf("the sync changed the frame depth from %d to %d", depth, th.ciDepth)
	}
	th.setTop(0)
}
