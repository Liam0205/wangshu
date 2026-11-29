//go:build wangshu_p4

// helpers.go —— the P4 Option B Spike 1 helper function set (per
// docs/design/p4-method-jit/implementation-progress.md §9.20.6 helper call
// ABI protocol design).
//
// **Key ABI constraints** (per §9.20.6):
//   - `//go:nosplit`: disables morestack instrumentation; the helper runs on
//     the self-managed stack (per 05 §3.4 self-managed stack protocol)
//   - `//go:noinline`: avoids inlining breaking the stack frame protocol (the
//     mmap segment calls the helper address indirectly via archEmitHelperCall;
//     after inlining the address disappears)
//   - first arg `*JITContext` (amd64 rdi / arm64 x0 SysV ABI register)
//   - subsequent arguments in SysV order (rsi/rdx/rcx/r8/r9)
//   - return value rax / x0 (0=OK / 1=ERR, error status written to
//     jitContext.exitReason)
//   - r14=G (amd64) / x28=G (arm64) strictly untouched
//   - the mmap segment must not write Go heap pointers directly (GC tricolor
//     invariant)
//
// **Status**: nothing calls the helper declared here. The frame-build template
// does not call into Go from the segment: it leaves the segment with an
// ExitInlineHelper request and Run makes the call (runFrameInlineDispatcher in
// code.go). The declaration stays as the target a segment-side helper call
// (archEmitHelperCall) would use; only tests take its address.
package jit

// HelperRunCalleeAfterFrameInline is called once the mmap segment has completed
// the byte-level inline of enterLuaFrame via BuildVoid0ArgSkeleton, to run the
// callee Lua body execution (equivalent to skipping enterLuaFrame's doCall +
// executeFrom flow).
//
// Arguments (SysV ABI, amd64 rdi/rsi/rdx order):
//   - jitCtx: *JITContext (per r15 → rdi)
//   - base: caller frame R0 offset (per jitContext.valueStackBase to compute
//     the stack address)
//   - retA: the CALL segment A field (callee return values land in
//     R(retA..retA+N-1))
//
// Return value: 0=OK (the callee body has completed + return values landed in
// R(retA..)) / 1=ERR (error status written to jitContext.exitReason; the mmap
// segment tail checks rax=1 and jumps to the jitExit stub).
//
// **Not implemented**: no compiled segment calls this function (see the file
// comment), and it panics if anything does.
//
//go:nosplit
//go:noinline
func HelperRunCalleeAfterFrameInline(jitCtx *JITContext, base int32, retA int32) int32 {
	_ = jitCtx
	_ = base
	_ = retA
	// Unimplemented placeholder: reaching it means a segment was emitted with a
	// call to this helper, which Compile does not do.
	panic("internal/gibbous/jit.HelperRunCalleeAfterFrameInline: not implemented (Spike 1 Step C-1 占位)")
}
