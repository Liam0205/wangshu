//go:build wangshu_p3 && !wangshu_p4

package crescent

import (
	"context"

	"github.com/tetratelabs/wazero"

	"github.com/Liam0205/wangshu/internal/arena"
	"github.com/Liam0205/wangshu/internal/gibbous/wasm"
	"github.com/Liam0205/wangshu/internal/gibbous/wasm/memadapter"
)

// p3Env holds the wazero Runtime + holder that share the same origin as the
// State arena under the wangshu_p3 build, so that wireP3 can build a gibbous
// Compiler sharing the same runtime / linear memory.
type p3Env struct {
	ctx    context.Context
	rt     wazero.Runtime
	holder *memadapter.MemoryHolder
}

// wasmTier says whether compiled code in this build is P3's Wasm. Wasm code
// keeps a frame's register base in a local and writes the top word itself, so
// the Go boundary has things to do for it that the other builds skip: take
// th.top from the top word (syncCurFromSeg), and leave a frame's register
// base in the transfer word when a generic for ends (TForLoop).
const wasmTier = true

// newStateArena builds the main State arena —— under the wangshu_p3 build it
// adopts the wazero linear memory as its backing
// (docs/design/p3-wasm-tier/03-memory-model.md §1).
//
// Flow: ① build a wazero Runtime (compiler mode) ② memadapter builds a
// MemoryHolder allocating linear memory ③ arena.Options injects
// holder.Backing() + InPlaceBacking=true (adoption semantics: grow expands in
// place without copying). Returns p3Env so that wireP3 can take the runtime to
// build the Compiler.
func newStateArena(arenaOpts arena.Options) (*arena.Arena, func(), any) {
	// Reject invalid sizes before acquiring a runtime or linear memory.
	initial, maxB := arenaOpts.Sizes()

	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigCompiler())
	holder, err := memadapter.New(ctx, rt, initial, maxB)
	if err != nil {
		// A holder build failure is a P3 environment problem (wazero
		// unavailable / illegal memory limit) —— fail-fast, do not silently
		// fall back to the Go heap (that would make the P3 build silently run
		// as the P1 form).
		_ = rt.Close(ctx)
		panic("crescent: P3 build failed to adopt wazero memory: " + err.Error())
	}

	a := arena.New(arena.Options{
		InitialBytes:   initial,
		MaxBytes:       maxB,
		NewBacking:     holder.Backing(),
		InPlaceBacking: true, // adoption semantics: memory.grow expands in place, grow64 does not copy
	})

	cleanup := func() {
		_ = holder.Close()
		_ = rt.Close(ctx)
	}
	return a, cleanup, &p3Env{ctx: ctx, rt: rt, holder: holder}
}

// wireP3 builds the gibbous Compiler and injects the bridge (VS0-d / PW2-d).
//
// The Compiler shares the same wazero Runtime (p3Env.rt) with the State arena
// —— the gibbous module shares, via import "env" "memory", the block of linear
// memory held by holder (= where the State value stack lives), so the base
// byte offset passed by the trampoline addresses the real registers inside the
// gibbous wasm. The host abstraction injects *State (implementing HostState:
// GetUpval/SetUpval/DoReturn/...).
func (st *State) wireP3() {
	env, ok := st.p3env.(*p3Env)
	if !ok || env == nil {
		return
	}
	c := wasm.NewCompiler(env.ctx, env.rt, st)
	st.bridge.SetP3Compiler(c)
}

// hostFnChangedFuelConfig runs when a host function has returned, without an
// error, having changed the step budget or the context of this State. The
// loop fuel word gets the window the new configuration calls for, as on
// entry to compiled code, and is then lowered to 1: the next back edge of
// whatever compiled loop is running comes to Safepoint, which consults the
// budget and the context as the interpreter does at every back edge.
// loopFuelRefill goes down by as much as the word, so what the window has
// drained so far is still billed (issue #431).
func (st *State) hostFnChangedFuelConfig() {
	st.rearmLoopFuel()
	left := int64(int32(st.arena.WordAt(st.loopBudgetRef)))
	if left <= 1 {
		return
	}
	st.loopFuelRefill -= left - 1
	st.arena.SetWordAt(st.loopBudgetRef, 1)
}

// wireP4 is a no-op under the wangshu_p3 build (P3 and P4 are mutually
// exclusive build tags; this build does not enable P4).
func (st *State) wireP4() {}

// A Lua frame entry and the surrounding Wasm loop debit the same budget.
// Settle the partial batch before a callback can replace that budget.
func (st *State) settleWasmLoopFuel() {
	if st.loopFuelGen != st.budgetGen.Load() || st.loopFuelRefill == 0 {
		return
	}
	left := int64(int32(st.arena.WordAt(st.loopBudgetRef)))
	if left > 0 {
		st.stepUsed += st.loopFuelRefill - left
		st.loopFuelRefill = st.boundedLoopFuel(left)
		if st.loopFuelRefill != left {
			st.arena.SetWordAt(st.loopBudgetRef, uint64(st.loopFuelRefill))
		}
	}
}
