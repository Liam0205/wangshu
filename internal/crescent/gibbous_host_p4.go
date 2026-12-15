//go:build wangshu_p4

package crescent

import (
	"unsafe"

	jit "github.com/Liam0205/wangshu/internal/gibbous/jit"
)

// RefreshJitCtxAddrs implements the batched P4HostState.RefreshJitCtxAddrs
// entry: compute the arena base pointer once, then derive all five
// arena-relative addresses (arenaBase / valueStackBase / ciDepthAddr /
// ciSegBaseAddr / topAddr) by simple offset arithmetic. Called on every
// JIT Run entry and replaces five separate getter calls that each
// recomputed arena.Words() + unsafe.Pointer.
//
// Arena grow protocol still holds: caller must call this on every Run
// entry; the values become stale once execution leaves the JIT world.
// Grow only happens on the slow path, so the JIT segment reloads via
// the jitContext on return.
func (st *State) RefreshJitCtxAddrs(ctx *jit.JITContext, base int32) {
	words := st.arena.Words()
	if len(words) == 0 {
		ctx.SetAllAddrs(0, 0, 0, 0, 0)
		return
	}
	arenaBase := uintptr(unsafe.Pointer(&words[0]))
	// vsBase: recompute from the LIVE thread state instead of trusting
	// the caller's base parameter (issue #80). base is an absolute
	// arena byte offset captured at Run entry; a host call that grows
	// the value stack (enterLuaFrame -> ensureStack -> growStack)
	// RELOCATES the stack segment to a new arena offset and frees the
	// old one — re-entering the segment with the stale offset reads
	// and writes the freed segment (silent corruption: wrong results,
	// "attempt to call a number value"). At the moment of any refresh,
	// runningThread.cur is the frame this Run invocation executes
	// (helpers never leave a pushed frame behind; DoReturn exits the
	// loop instead), so (stackBaseW + cur.base)*8 is the live offset —
	// equal to base at Run entry, and correct after relocation.
	vsByte := uintptr(base)
	if th := st.runningThread; th != nil {
		vsByte = (uintptr(th.stackBaseW) + uintptr(th.cur.base)) * 8
	}
	ctx.SetAllAddrs(
		arenaBase,
		arenaBase+vsByte,
		arenaBase+uintptr(st.ciDepthRef),
		arenaBase+uintptr(st.ciSegBaseRef),
		arenaBase+uintptr(st.topRef),
	)
	// Inline GETUPVAL ABI (issue #50 Spike 5): the running frame's
	// closure GCRef, the running thread's value-stack slot-0 host
	// address (for open-upvalue owner.slot reads), and whether it is safe
	// to inline open-upvalue reads (single-thread: no coroutine can own
	// an upvalue that the running thread does not). Recomputed here from
	// the live arenaBase so the segment sees grow-safe values.
	th := st.runningThread
	if th != nil {
		ctx.SetUpvalInlineFields(
			uintptr(th.cur.cl),
			arenaBase+uintptr(th.stackBaseW)*8,
			st.cos.live == 0 && len(st.threadChain) == 0,
		)
		// Value-stack end (issue #80): the seg2seg CALL fast body
		// bounds-checks the callee frame against this before an
		// in-segment dispatch (the interpreter path grows the stack in
		// enterLuaFrame; the in-segment path cannot).
		ctx.SetValueStackEnd(arenaBase +
			uintptr(th.stackBaseW)*8 + uintptr(th.stackCap)*8)
		// The running frame's tail-call count and flag, for the segment's
		// self-tail-call loop to count in. th.cur is the frame this Run
		// executes (see vsByte above) and lives in the thread, which the
		// State keeps for as long as it runs code on it.
		ctx.SetFrameTailAddrs(
			uintptr(unsafe.Pointer(&th.cur.tailDepth)),
			uintptr(unsafe.Pointer(&th.cur.tailcall)))
	} else {
		ctx.SetUpvalInlineFields(0, 0, false)
		ctx.SetValueStackEnd(0)
	}
	// A budget reset discards old work, whereas replacing a context
	// leaves the current budget and all its charges intact.
	genChanged := ctx.SyncBudgetGen(st.budgetGen.Load())
	armed := st.stepBudget > 0 || st.ctx.Load() != nil
	if armed {
		if genChanged {
			// Budget ownership change: drop the previous window's
			// drain unbilled (it accrued under a configuration the new
			// budget does not own) and start a fresh budgeted window.
			ctx.SetLoopFuel(jit.SegCallFuelBudgeted)
		} else if !ctx.LoopFuelArmedBudgeted() {
			// Arming transition without a budget change (ctx installed
			// while no budget armed): the pre-arming drain reports 0
			// spent (Unlimited-mode rule), so nothing is billed here.
			ctx.SetLoopFuel(jit.SegCallFuelBudgeted)
		} else if st.stepBudget > 0 {
			// A replayed callee can use a different JITContext. Settle
			// completed work without postponing the next loop check.
			st.stepUsed += int64(ctx.TakeLoopFuelSpent())
		}
	} else if genChanged || ctx.LoopFuelArmedBudgeted() {
		// Disarming transition (or a stale budgeted quantum from a
		// pre-generation refill): drop the budgeted quantum, go
		// unlimited (the partial drain has no budget to bill).
		ctx.SetLoopFuel(jit.SegCallFuelUnlimited)
	}
	// A host function that returned since this context was last refreshed
	// changed the step budget or the context (issue #431): the loop this
	// segment may be in consults them at its next back edge, as the
	// interpreter would, and not when the batch above runs out. What the
	// batch has drained so far is billed here. Until that back edge has
	// run, calls do not stay in the segment: a Lua function the loop calls
	// first is entered on the host path, where st.preempt makes the check.
	if ctx.SyncConsultGen(st.fuelConsultGen) {
		st.stepUsed += int64(ctx.ConsultAtNextBackEdge())
	}
	// Do not grant more back edges than the remaining budget plus
	// the first excess step. Calls and back edges debit the same window.
	if n := uint32(st.boundedLoopFuel(int64(ctx.LoopFuel()))); n < ctx.LoopFuel() {
		ctx.SetLoopFuel(n)
	}
}

// SettleSegmentFuel runs after the segment has restored any speculative
// counters and before a helper can run user code. LoopPreempt owns the
// loop-exhaustion exit and settles the combined countdown there instead.
func (st *State) SettleSegmentFuel(ctx *jit.JITContext, pc int32) int32 {
	if st.stepBudget <= 0 || !ctx.BudgetMatches(st.budgetGen.Load()) {
		return 0
	}
	spent := ctx.TakeLoopFuelSpent()
	if spent == 0 {
		return 0
	}
	st.stepUsed += int64(spent)
	if st.stepUsed > st.stepBudget {
		return st.raiseGibbousAtPC(pc, errf("instruction budget exceeded"))
	}
	return 0
}

// FuelConsultGen implements P4HostState.FuelConsultGen.
func (st *State) FuelConsultGen() uint32 { return st.fuelConsultGen }

// LoopPreempt implements the HelperLoopFuel dispatcher target (issue
// #102): an in-segment loop back-edge (FORLOOP / negative-sBx JMP)
// drained loopFuel to zero. Bill the spent back-edges to the step
// budget, refill, and run the same preemption check st.preempt()
// performs on interpreter back-edges — raising "instruction budget
// exceeded" / "context canceled" as a recoverable error when tripped.
//
// The check must happen HERE, not deferred to st.preempt(): a loop
// whose body never enters a Lua frame (inline arithmetic, math
// intrinsics, host-closure CALLs) has no other preemption point, so
// billing without checking would let stepUsed sail past the budget
// unenforced (probe-verified: 7.7M helper round trips, zero raises).
func (st *State) LoopPreempt(ctx *jit.JITContext, base, pc int32) int32 {
	_ = base
	if st.stepBudget > 0 || st.ctx.Load() != nil {
		st.stepUsed += int64(ctx.LoopFuelSpent())
		// Go replay resumes directly, without a dispatcher refresh.
		ctx.SetLoopFuel(uint32(st.boundedLoopFuel(jit.SegCallFuelBudgeted)))
		if st.stepBudget > 0 && st.stepUsed > st.stepBudget {
			th := st.runningThread
			if th != nil && th.ciDepth > 0 {
				st.gibCI(th).pc = pc + 1 // anchor the error line
			}
			return st.raiseGibbous(errf("instruction budget exceeded"))
		}
		if h := st.ctx.Load(); h != nil {
			if err := h.err(); err != nil {
				th := st.runningThread
				if th != nil && th.ciDepth > 0 {
					st.gibCI(th).pc = pc + 1
				}
				return st.raiseGibbous(errf("context canceled: %s", err.Error()))
			}
		}
		return 0
	}
	ctx.SetLoopFuel(jit.SegCallFuelUnlimited)
	return 0
}
