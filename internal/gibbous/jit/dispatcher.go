//go:build wangshu_p4

// dispatcher.go —— Go-side dispatcher for the P4 Option B Spike 1 trampoline
// exit-resume protocol (per
// docs/design/p4-method-jit/implementation-progress.md §9.20.9 (5) Go-side
// dispatcher detailed design + implementation order 5 commits commit-3a).
//
// **Protocol position** (per §9.20.9 (1)):
//
//	[mmap segment] exit-helper-request segment writes jitCtx.exitArg0=HelperRunCallee + ret
//	   │
//	   ▼
//	[trampoline asm] CMPQ AX, $ExitInlineHelper / CALL ·dispatchInlineHelper
//	   │
//	   ▼
//	[this file dispatchInlineHelper] switch jitCtx.exitArg0 routes:
//	   case HelperRunCallee: via P4HostState.ExecuteCalleeFromInlineFrame
//	   case HelperGrowStack: arena grow (future)
//	   case HelperGCBarrier: GC write barrier (future, only when writing the Go heap)
//	   │
//	   ▼
//	[this file returns resumeAddr] trampoline re-CALLs with codePageAddr + resumeOff
//	   │
//	   ▼
//	[mmap segment resume entry] PopVoid0Arg + ret (callee frame already run by dispatcher)
//
// **Status**: the trampoline asm does not call this function. It passes the
// segment's return value through, and Run routes an ExitInlineHelper request
// itself (p4Code.runFrameInlineDispatcher in code.go, which reaches the host
// through the P4HostState the Compiler was given). The function below is the
// entry a trampoline-side CALL would use and panics if reached; only tests take
// its address.
//
// Design basis:
//   - §9.20.9 (5) Go-side dispatcher detailed design (switch + executeFrom)
//   - §9.20.9 (8) risk: executeFrom inside the dispatcher is not nosplit → must
//     switch back to the Go stack before calling (per §9.20.6 (4) SP switch protocol)
//   - §9.20.9 (8) error bubbling: when HelperRunCalleeAfterFrameInline raises, it
//     sets jitCtx.exitReason=ExitError + pendingErr, and the dispatcher returns 0
//     to make the trampoline take the error path
package jit

// dispatchInlineHelper is the helper-request router for after the trampoline
// exits its segment (per §9.20.9 (5)). When the trampoline asm detects
// AX=ExitInlineHelper it CALLs this function; this function reads
// jitCtx.exitArg0, routes to the corresponding helper, and returns resumeAddr
// (0 means the error path).
//
// **Params**:
//   - jitCtx: *JITContext (per the trampoline asm copying r15 to rdi/SysV ABI)
//
// **Returns**:
//   - resumeAddr (uintptr): resume entry address inside the mmap segment
//     (codePageAddr + resumeOff); 0 means error (trampoline takes the error path)
//
// **Not implemented**: nothing calls this function (see the file comment), and
// it panics if anything does.
//
// **nosplit + noinline**: per the §9.20.6 (4) helper ABI protocol + §9.20.9 (8)
// risk mitigation.
//
//go:nosplit
//go:noinline
func dispatchInlineHelper(jitCtx *JITContext) uintptr {
	_ = jitCtx
	// Unimplemented placeholder: reaching it means the trampoline asm called
	// it, which neither architecture's trampoline does.
	panic("internal/gibbous/jit.dispatchInlineHelper: not implemented (Spike 1 commit-5 占位)")
}
