//go:build wangshu_p4

package crescent

import (
	"testing"

	"github.com/Liam0205/wangshu/internal/gibbous/jit"
)

func TestIssue431_IndependentFuelWindows(t *testing.T) {
	st := New()
	st.runningThread = st.newThread()
	defer st.freeThread(st.runningThread)
	outer, inner := jit.NewJITContext(), jit.NewJITContext()
	refresh := func(ctx *jit.JITContext, used int64, left uint32) {
		t.Helper()
		st.RefreshJitCtxAddrs(ctx, 0)
		if st.stepUsed != used || ctx.LoopFuel() != left || ctx.LoopFuelSpent() != 0 {
			t.Fatalf("used=%d, countdown=%d, unsettled=%d; want %d, %d, 0", st.stepUsed, ctx.LoopFuel(), ctx.LoopFuelSpent(), used, left)
		}
	}
	st.SetStepBudget(10)
	refresh(outer, 0, 11)
	refresh(inner, 0, 11)
	outer.LoopFuelTick()
	inner.LoopFuelTick()
	inner.LoopFuelTick()
	refresh(inner, 2, 9)
	refresh(inner, 2, 9)
	refresh(outer, 3, 8)
	outer.LoopFuelTick()
	inner.LoopFuelTick()
	st.SetCancelHook(func() error { return nil })
	st.fuelConsultGen++
	refresh(inner, 4, 1)
	refresh(outer, 5, 1)
	if !inner.LoopFuelTick() || st.LoopPreempt(inner, 0, 0) != 0 || st.stepUsed != 6 {
		t.Fatalf("first consult after context change: used=%d, want 6", st.stepUsed)
	}
	inner.LoopFuelTick()
	st.SetStepBudget(2)
	st.fuelConsultGen++
	refresh(outer, 0, 1)
	refresh(inner, 0, 1)
	if !outer.LoopFuelTick() || st.LoopPreempt(outer, 0, 0) != 0 || st.stepUsed != 1 {
		t.Fatalf("first consult after reset: used=%d, want 1", st.stepUsed)
	}
	if outer.LoopFuel() != 2 {
		t.Fatalf("replay countdown after first consult: got %d, want 2", outer.LoopFuel())
	}
	if outer.LoopFuelTick() {
		t.Fatal("checked before the first excess step")
	}
	refresh(outer, 2, 1)
	if !outer.LoopFuelTick() || st.LoopPreempt(outer, 0, 0) != 1 || st.stepUsed != 3 {
		t.Fatalf("first excess step: used=%d, want 3 and a budget error", st.stepUsed)
	}
}
