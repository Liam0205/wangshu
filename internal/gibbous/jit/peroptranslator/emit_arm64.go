//go:build wangshu_p4 && arm64

// emit_arm64.go - arm64 counterparts of the PJ10 native op emitters.
//
// arm64 register convention (per docs/design/p4-method-jit/06-backends.md):
//   - X26 = valueStackBase   (analog of amd64 RBX)
//   - X27 = jitContext        (analog of amd64 R15)
//   - X28 = Go G              (analog of amd64 R14; permanent)
//
// Since X28 stays as G naturally (Go arm64 uses it as G), we don't need
// a save/restore protocol like amd64's savedGoG dance. Go ABIInternal on
// arm64 preserves X26 and X27 across calls... actually no, X26 is caller-
// saved. So we still need to reload X26 = vsBase after each helper call.
//
// For this initial arm64 landing we mirror the amd64 shim strategy but
// with arm64 encodings. Test coverage is provided in
// e2e_arm64_test.go under //go:build ...arm64.
package peroptranslator

import (
	"github.com/Liam0205/wangshu/internal/bytecode"
	jit "github.com/Liam0205/wangshu/internal/gibbous/jit"
	jitarm64 "github.com/Liam0205/wangshu/internal/gibbous/jit/arm64"
	"github.com/Liam0205/wangshu/internal/value"
)

const (
	// regX0 is the arm64 first int arg (Go ABIInternal maps arg0 here).
	regX0 uint8 = 0
	// regX26 = vsBase.
	regX26 uint8 = 26
	// regX27 = jitCtx.
	regX27 uint8 = 27

	// qNanBoxBaseArm64 is the lower bound of the non-number NaN-box
	// space (mirror of emit_amd64.go's qNanBoxBaseU64, which lives in
	// an amd64-only file). Any raw uint64 >= this constant is a tagged
	// non-number.
	qNanBoxBaseArm64 uint64 = 0xFFF8_0000_0000_0000
)

// emitMOVEArm64 emits `ldr x0, [x26+B*8]; str x0, [x26+A*8]`.
// R(A) := R(B).
func emitMOVEArm64(cb *codeBuf, a, b uint8) {
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(b)*8))
	cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 0, regX26, uint16(a)*8))
}

// emitLOADKArm64 emits `mov x0, imm64; str x0, [x26+A*8]`. String
// constants are supported (issue #69): the imm is the per-State
// privatized Consts[Bx], already an interned GCRef for string slots.
// #12 (copy-compact GC) would need to enumerate this baked GCRef — see
// the note on amd64 emitLOADK.
func emitLOADKArm64(cb *codeBuf, a uint8, imm uint64) {
	cb.emit(jitarm64.EmitMovXdImm64(nil, 0, imm))
	cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 0, regX26, uint16(a)*8))
}

// emitLOADBOOLArm64_valueOnly emits R(A) := True/False.
func emitLOADBOOLArm64_valueOnly(cb *codeBuf, a, b uint8) {
	var imm uint64
	if b != 0 {
		imm = uint64(value.True)
	} else {
		imm = uint64(value.False)
	}
	emitLOADKArm64(cb, a, imm)
}

// emitLOADNILArm64 emits R(A..B) := nil (inclusive).
func emitLOADNILArm64(cb *codeBuf, a, b uint8) {
	nilBits := uint64(value.Nil)
	for i := int32(a); i <= int32(b); i++ {
		emitLOADKArm64(cb, uint8(i), nilBits)
	}
}

// emitRetArm64 emits arm64 `ret`.
func emitRetArm64(cb *codeBuf) {
	cb.emit(jitarm64.EmitRet(nil))
}

// -----------------------------------------------------------------------
// arm64 exit-reason protocol (issue #37, PJ10 lowering)
// -----------------------------------------------------------------------
//
// This is the PJ10 exit-reason emit (mirror of amd64 emitExitReason in
// emit_ops_amd64.go), NOT the PJ4/5 frame-inline helper request
// (jitarm64.EmitFrameInlineExitHelperRequestArm64). The two protocols
// differ: PJ4/5 packs only a bare helperCode and additionally writes
// jitCtx.exitReasonCode; PJ10 packs (helperCode, a, b, c, pc) into
// exitArg0, writes resumeOff, and signals ExitInlineHelper solely via
// the X0 return value. Do not mix them.
//
// X16 (IP0) is the scratch register: it's reserved for intra-procedure
// use by the arm64 ABI, never holds a live value across our emits, and
// doesn't collide with X26 (vsBase) / X27 (jitCtx) / X28 (Go G).

// emitExitReasonArm64 packs (helperCode, a, b, c, pc) into
// jitCtx.exitArg0, writes a placeholder resumeOff (patched by
// emitResumePreludeIfPendingArm64 once the next op's offset is known),
// sets X0 = ExitInlineHelper, and RETs. Field layout matches the
// arch-shared dispatchHelper in translator_native_dispatch.go:
//
//	bits  0..15 : helper code (jit.HelperXxx)
//	bits 16..23 : op arg A (0-255)
//	bits 24..32 : op arg B (0-511)
//	bits 33..41 : op arg C (0-511)
//	bits 42..63 : op pc (0..4M)
func emitExitReasonArm64(cb *codeBuf, helperCode uint64, pc int32, a, b, c int32) {
	packed := helperCode |
		(uint64(uint32(a)&0xFF) << 16) |
		(uint64(uint32(b)&0x1FF) << 24) |
		(uint64(uint32(c)&0x1FF) << 33) |
		(uint64(uint32(pc)&0x3FFFFF) << 42)
	// mov X16, packed (16B: movz + 3×movk)
	cb.emit(jitarm64.EmitMovXdImm64(nil, 16, packed))
	// str X16, [X27 + exitArg0Off]
	cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 16, regX27,
		uint16(jit.JITContextExitArg0Offset)))
	// movz W16, #lo16; movk W16, #hi16 LSL16 — placeholder resumeOff
	// imm32 split across two fixed-length instructions; patched by
	// emitResumePreludeIfPendingArm64. The fixup records the movz
	// instruction offset (arm64 interpretation of the shared
	// pendingResumeOffFixups slice — amd64 records a raw imm32 offset).
	movzOff := int(cb.pos())
	cb.emit(jitarm64.EmitMovzWdImm16(nil, 16, 0))
	cb.emit(jitarm64.EmitMovkWdImm16Lsl16(nil, 16, 0))
	cb.markResumeOffFixup(movzOff)
	// str W16, [X27 + resumeOffOff] (32-bit store)
	cb.emit(jitarm64.EmitStrWtToXnDisp(nil, 16, regX27,
		uint16(jit.JITContextResumeOffOffset)))
	// movz W0, #ExitInlineHelper — segment exit status (upper 32 bits
	// of X0 are zeroed by the 32-bit movz, so Run's uint32(rawStatus)
	// comparison sees exactly ExitInlineHelper).
	cb.emit(jitarm64.EmitMovzWdImm16(nil, 0, uint16(jit.ExitInlineHelper)))
	// ret
	cb.emit(jitarm64.EmitRet(nil))
}

// emitResumePreludeIfPendingArm64 binds the resume entry for all
// pending exit-reason emits: emits `ldr X26, [X27+vsBaseOff]` (the
// dispatcher may have refreshed vsBase via arena grow before reentry)
// and patches each pending movz/movk pair with the resume offset.
// Safe no-op when nothing pends. Called at the start of every
// emitLinearOpArm64 / emitTerminatorArm64 — mirror of the amd64
// emitResumePreludeIfPending in translator_native.go.
func emitResumePreludeIfPendingArm64(cb *codeBuf) {
	if len(cb.pendingResumeOffFixups) == 0 {
		return
	}
	resumeOff := uint32(cb.pos())
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, regX26, regX27,
		uint16(jit.JITContextValueStackBaseOffset)))
	for _, po := range cb.pendingResumeOffFixups {
		patchArm64MovzMovkImm32(cb.bytes, po, resumeOff)
	}
	cb.pendingResumeOffFixups = cb.pendingResumeOffFixups[:0]
}

// patchArm64MovzMovkImm32 patches a movz (at off) + movk-LSL16 (at
// off+4) pair's imm16 fields with the low/high halves of v. The imm16
// field occupies bits 5..20 of each instruction word.
func patchArm64MovzMovkImm32(bytes []byte, off int, v uint32) {
	patch := func(o int, imm16 uint32) {
		insn := uint32(bytes[o]) | uint32(bytes[o+1])<<8 |
			uint32(bytes[o+2])<<16 | uint32(bytes[o+3])<<24
		insn &= 0xFFE0001F
		insn |= (imm16 & 0xFFFF) << 5
		bytes[o] = byte(insn)
		bytes[o+1] = byte(insn >> 8)
		bytes[o+2] = byte(insn >> 16)
		bytes[o+3] = byte(insn >> 24)
	}
	patch(off, v&0xFFFF)
	patch(off+4, v>>16)
}

// emitJMPArm64 emits `b rel26` with a placeholder + fixup. The rel26 is
// in units of 4 bytes and is patched by resolveLabels.
//
// arm64 `b imm26` opcode: 0x14000000 | (imm26 & 0x03ffffff). We emit
// zero placeholder; resolver patches. Since arm64 branches are relative
// to the instruction PC in units of 4, we need special handling in
// codeBuf.resolveLabels for arm64 -- OR we can encode the rel32 as a
// byte-level 32-bit displacement in the label patch and then post-
// process to arm64 rel26 shift.
//
// For simplicity: emit the placeholder as a full 32-bit encoded B with
// zero offset, and add a fixup with a marker that the resolveLabels
// path (arm64 build) shifts +2 bits. This is a TODO for the arm64
// bringup; for the first landing we emit b with zero and require the
// caller to handle patching by shifting rel32 >> 2 before writing.
//
// Simpler: use a bespoke arm64 label resolver that patches the low 26
// bits after shifting. Add here to keep contained.
func emitJMPArm64(cb *codeBuf, targetBB int) {
	patchOff := cb.pos()
	// Placeholder: b #0
	cb.emit([]byte{0x00, 0x00, 0x00, 0x14})
	cb.addFixup(patchOff, cb.pos(), targetBB)
	// The generic resolveLabels writes a 32-bit rel32 in bytes. For
	// arm64 we would need a different resolver. See resolveLabelsArm64
	// (TODO) for the arm64-specific patch. For this initial landing we
	// don't call resolveLabels for arm64 code; tests exercise linear
	// segments only.
}

// -----------------------------------------------------------------------
// arm64 shim call protocol
// -----------------------------------------------------------------------
//
// Register conventions:
//   - X0..X7 = Go ABIInternal int arg regs (arg0 in X0)
//   - X26 = vsBase (preserved by our code, may be clobbered by Go calls,
//           so reload after each shim call)
//   - X27 = jitCtx (preserved by our code; Go ABIInternal treats it as
//           callee-saved via the general X19-X28 pool convention)
//   - X28 = Go G (permanent; Go arm64 ABIInternal keeps G in X28)
//
// Unlike amd64, arm64 doesn't need a save/restore protocol for G:
// X28 = G is always live and Go preserves it.
//
// Shim call sequence for arm64:
//   mov X0, X27        ; arg0 = jitCtx
//   mov X1, immArg1    ; arg1
//   mov X2, immArg2    ; arg2
//   ...
//   mov X<scratch>, shimAddr
//   blr X<scratch>     ; call shim
//   ldr X26, [X27, #vsBaseOff]  ; reload vsBase (may be clobbered)

// emitReloadVsBaseArm64 emits `ldr X26, [X27, #vsBaseOff]`.
func emitReloadVsBaseArm64(cb *codeBuf) {
	off := jit.JITContextValueStackBaseOffset
	// Only works if off is multiple of 8 and fits in unsigned 12-bit
	// scaled by 8 (i.e., byte offset up to 32760). All our field
	// offsets satisfy this.
	if off > 32760 || off%8 != 0 {
		panic("emitReloadVsBaseArm64: vsBase offset out of range for scaled ldr")
	}
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, regX26, regX27, uint16(off)))
}

// emitCallShimArm64 emits the full sequence for calling a Go shim on
// arm64. See amd64 emitCallShim doc.
func emitCallShimArm64(cb *codeBuf, shimAddr uint64, args []int32) {
	// arg0 = jitCtx (from X27)
	cb.emit(jitarm64.EmitMovXdFromXn(nil, 0 /*X0*/, regX27))
	// arg1..argN in X1..Xn
	for i, v := range args {
		reg := uint8(i + 1) // X1, X2, ...
		if reg > 7 {
			panic("emitCallShimArm64: at most 7 int32 args supported")
		}
		// mov Xn, imm  -- use full 64-bit imm for simplicity
		cb.emit(jitarm64.EmitMovXdImm64(nil, reg, uint64(int64(v))))
	}
	// Call the shim via X15 (a scratch reg not used as arg).
	cb.emit(jitarm64.EmitMovXdImm64(nil, 15, shimAddr))
	cb.emit(jitarm64.EmitBlrXn(nil, 15))
	// Reload X26 = vsBase (may be clobbered).
	emitReloadVsBaseArm64(cb)
}

// emitRETURNArm64 emits the arm64 RETURN sequence via shimDoReturn.
func emitRETURNArm64(cb *codeBuf, pc int32, a, b uint8) {
	addr := shimDoReturnAddr()
	emitCallShimArm64(cb, addr, []int32{0, pc, int32(a), int32(b)})
	emitRetArm64(cb)
}

// emitGETUPVALArm64 emits GETUPVAL A B via the exit-reason protocol
// (issue #37): pack (HelperGetUpval, a, b) into exitArg0, RET; Run's
// dispatcher does host.SetReg(a, host.GetUpval(base, b)) and reenters.
// Never raises. Mirror of amd64 emitGETUPVAL.
func emitGETUPVALArm64(cb *codeBuf, a, b uint8) {
	emitExitReasonArm64(cb, jit.HelperGetUpval, 0, int32(a), int32(b), 0)
}

// emitSETUPVALArm64 emits SETUPVAL A B via the exit-reason protocol:
// Run's dispatcher does host.SetUpvalFromReg(base, a, b) and reenters.
// Never raises. Mirror of amd64 emitSETUPVAL.
func emitSETUPVALArm64(cb *codeBuf, a, b uint8) {
	emitExitReasonArm64(cb, jit.HelperSetUpval, 0, int32(a), int32(b), 0)
}

// emitARITHArm64 emits arm64 arithmetic op via shimArith. Same
// signature-mapping as amd64: shimArith(ctx, base, pc, op, b, c, a).
func emitARITHArm64(cb *codeBuf, op bytecode.OpCode, pc int32, a, b, c uint8) {
	emitCallShimArm64(cb, shimArithAddr(), []int32{0, pc, int32(op), int32(b), int32(c), int32(a)})
}

// emitStatusCheckAndBubbleArm64 previously wrapped a shim-status
// check for the arm64 emit; the design keeps arm64 arith fully
// inline (see file header for translator_native_arm64.go), so no
// shim call needs a status check yet. Removed to keep lint quiet;
// re-add if a future op-family does need to bubble a shim status.

func emitADDArm64(cb *codeBuf, pc int32, a, b, c uint8) {
	emitARITHArm64(cb, bytecode.ADD, pc, a, b, c)
}
func emitSUBArm64(cb *codeBuf, pc int32, a, b, c uint8) {
	emitARITHArm64(cb, bytecode.SUB, pc, a, b, c)
}
func emitMULArm64(cb *codeBuf, pc int32, a, b, c uint8) {
	emitARITHArm64(cb, bytecode.MUL, pc, a, b, c)
}
func emitDIVArm64(cb *codeBuf, pc int32, a, b, c uint8) {
	emitARITHArm64(cb, bytecode.DIV, pc, a, b, c)
}
func emitMODArm64(cb *codeBuf, pc int32, a, b, c uint8) {
	emitARITHArm64(cb, bytecode.MOD, pc, a, b, c)
}
func emitPOWArm64(cb *codeBuf, pc int32, a, b, c uint8) {
	emitARITHArm64(cb, bytecode.POW, pc, a, b, c)
}

// emitUNMArm64 emits R(A) := -R(B) with an inline number fast path
// (mirror of amd64 emitUNM):
//
//	ldr  X0, [X26 + B*8]
//	mov  X5, qNanBoxBase
//	cmp  X0, X5
//	b.hs slow                  ; non-number -> exit-reason
//	mov  X4, #0x8000000000000000
//	eor  X0, X0, X4            ; flip IEEE-754 sign bit
//	cmp  X0, X5                ; result guard: NaN input aliases
//	b.hs slow                  ; the tag space after the flip
//	str  X0, [X26 + A*8]
//	b    done
//	slow: <exit-reason HelperUnm>
//	done:
//
// Negating a float by flipping the sign bit matches the interpreter's
// `-x` on non-NaN numbers exactly (including inf / -0 payload bits).
// The result guard catches NaN input: canonNaN (0x7FF8...) sign-flips
// to 0xFFF8... — exactly value.Nil's bit pattern — so the flipped
// result must be re-checked against the tag space and routed to
// host.Unm, which canonicalizes via NumberValue (same NaN-aliasing
// family as the amd64 arith result guard, fuzz seed f7f0bb1a). The
// slow path also covers string coercion + __unm.
func emitUNMArm64(cb *codeBuf, pc int32, a, b uint8) {
	// ldr X0, [X26 + B*8]
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(b)*8))
	// IsNumber guard (input)
	cb.emit(jitarm64.EmitMovXdImm64(nil, 5, qNanBoxBaseArm64))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 5))
	slowFixup1 := cb.pos()
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondHS, 0))
	// Sign flip: X4 = signBit; eor X0, X0, X4.
	cb.emit(jitarm64.EmitMovXdImm64(nil, 4, 0x8000_0000_0000_0000))
	cb.emit(jitarm64.EmitEorXdXnXm(nil, 0, 0, 4))
	// Result guard (X5 still qNanBoxBase): NaN input aliased into the
	// tag space — route to host.Unm for canonicalization.
	cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 5))
	slowFixup2 := cb.pos()
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondHS, 0))
	// Store R(A).
	cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 0, regX26, uint16(a)*8))
	// b done
	bDoneOff := cb.pos()
	cb.emit([]byte{0x00, 0x00, 0x00, 0x14})
	// slow:
	slowOff := cb.pos()
	patchBCondArm64(cb, slowFixup1, slowOff)
	patchBCondArm64(cb, slowFixup2, slowOff)
	emitExitReasonArm64(cb, jit.HelperUnm, pc, int32(a), int32(b), 0)
	// done:
	patchArm64B26(cb, bDoneOff, cb.pos())
}

// emitLENArm64 emits R(A) := #R(B) via the HelperLen exit-reason (the
// dispatcher runs host.Len; string/table length or __len-less raise).
// Mirror of amd64 emitLEN.
func emitLENArm64(cb *codeBuf, pc int32, a, b uint8) {
	emitExitReasonArm64(cb, jit.HelperLen, pc, int32(a), int32(b), 0)
}

// emitCONCATArm64 emits R(A) := R(B) .. .. R(C) via the HelperConcat
// exit-reason (the dispatcher runs host.Concat: doConcat + safepoint,
// may raise). Mirror of amd64 emitCONCAT. B/C are register range
// endpoints (0-MaxStack, always in uint8 range).
func emitCONCATArm64(cb *codeBuf, pc int32, a, b, c uint8) {
	emitExitReasonArm64(cb, jit.HelperConcat, pc, int32(a), int32(b), int32(c))
}

// emitGETTABLEArm64 emits GETTABLE A B C: inline ArrayHit fast path
// when the IC snapshot allows (mirror of amd64
// emitInlineGetTableArrayHit), else the exit-reason path (NodeHit
// sites ride host.GetTable — byte-equal to the interpreter's IC path).
func emitGETTABLEArm64(cb *codeBuf, pc int32, a, b uint8, c int) {
	if emitInlineGetTableArrayHitArm64(cb, pc, a, b, c) {
		return
	}
	if emitInlineGetTableNodeHitArm64(cb, pc, a, b, c) {
		return
	}
	emitExitReasonArm64(cb, jit.HelperGetTable, pc, int32(a), int32(b), int32(c))
}

// emitSETTABLEArm64 emits SETTABLE A B C: inline ArrayHit overwrite
// fast path, else exit-reason (host.SetTable).
func emitSETTABLEArm64(cb *codeBuf, pc int32, a uint8, b, c int) {
	if emitInlineSetTableArrayHitArm64(cb, pc, a, b, c) {
		return
	}
	if emitInlineSetTableNodeHitArm64(cb, pc, a, b, c) {
		return
	}
	emitExitReasonArm64(cb, jit.HelperSetTable, pc, int32(a), int32(b), int32(c))
}

// emitTableNodeHitPreludeArm64 emits the shared table prelude for the
// GETTABLE/SETTABLE NodeHit inline fast paths (issue #67): IsTable
// guard on R(tblReg), GCRef extract, hmask bounds guard, gen (Shape)
// guard, and nodeRef resolution. Guard misses append their patch offsets
// to *guardFixups.
//
// No table-identity (TableRef) guard — deliberately. The identity guard
// made the inline useless on the workloads it exists for (measured on
// n-body, M5 Pro: 875k dispatches/run with the guard, 0 inline hits):
// sites like `bodies[i].x` rotate over same-shaped tables, and tables
// built per Run land at fresh arena offsets, so a single baked TableRef
// misses 100% across Runs. Correctness never needed identity: the node's
// OWN key field identifies the entry — the caller's NodeKey guard
// (node[Index].key == stableKey) proves node[Index] is THIS table's
// entry for K (a key occurs in at most one node), so reading/writing its
// val is byte-equal to the host path for whatever table is in R(tblReg).
// The hmask bounds guard (Index <= hmask, word1[63:32]) plus the
// nodeRef != 0 guard keep the node[Index] access in-bounds for
// smaller-hashed / hash-less tables, which then miss here (or on
// NodeKey) and fall to the host — slower, never wrong.
//
// Register state on fall-through (all guards passed):
//
//	X1 = arena base
//	X4 = absolute node segment base (nodeRef + arena base)
//
// The caller continues with the NodeKey guard + NodeVal read/write using
// X4 + Index*24. X0/X2/X3/X5 are scratch and not preserved.
func emitTableNodeHitPreludeArm64(cb *codeBuf, tblReg uint8, index, shape uint32, guardFixups *[]int32) {
	// Guard 1: R(tblReg) is a Table (tag == 0xFFFC). X0 = R(tblReg).
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(tblReg)*8))
	cb.emit(jitarm64.EmitLsrXdImm6(nil, 4, 0, 48))
	cb.emit(jitarm64.EmitMovzWdImm16(nil, 5, uint16(value.TagTable)))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 4, 5))
	*guardFixups = append(*guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondNE, 0))

	// GCRef extract: X0 &= payloadMask.
	cb.emit(jitarm64.EmitMovXdImm64(nil, 5, 0x0000_FFFF_FFFF_FFFF))
	cb.emit(jitarm64.EmitAndXdXnXm(nil, 0, 0, 5))

	// X1 = arena base; X3 = table abs addr = X1 + X0.
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 1, regX27,
		uint16(jit.JITContextArenaBaseOffset)))
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 3, 1, 0))

	// Guard 2: hmask bounds — index <= hmask (word1[63:32] at [X3+8]).
	// Miss (unsigned hmask < index) → node[Index] would be out of
	// bounds for this table's node segment; fall to the host.
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 4, 3, 8))
	cb.emit(jitarm64.EmitLsrXdImm6(nil, 4, 4, 32))
	cb.emit(jitarm64.EmitMovXdImm64(nil, 5, uint64(index)))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 4, 5))
	*guardFixups = append(*guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondLO, 0))

	// Guard 3: gen == shape. gen = [X3+40] >> 32.
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 4, 3, 40))
	cb.emit(jitarm64.EmitLsrXdImm6(nil, 4, 4, 32))
	cb.emit(jitarm64.EmitMovXdImm64(nil, 5, uint64(shape)))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 4, 5))
	*guardFixups = append(*guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondNE, 0))

	// X4 = nodeRef (word3 at [X3+24]). Guard 4: nodeRef != 0 — hmask==0
	// is ambiguous between "hash size 1" and "no hash segment at all"
	// (nodeRef==0); the latter would alias node[0] onto arena offset 0.
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 4, 3, 24))
	cb.emit(jitarm64.EmitMovXdImm64(nil, 5, 0))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 4, 5))
	*guardFixups = append(*guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0))

	// abs node base = X4 + X1 → X4.
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 4, 4, 1))
}

// emitInlineGetTableNodeHitArm64 is the arm64 mirror of the (amd64)
// GETTABLE NodeHit inline plan — arm64-only per issue #67 (the guard
// overhead only pays off where the exit-reason round trip is expensive;
// amd64 keeps the exit-reason path to avoid a ~3% table-heavy regression).
// `R(A) := R(B)[K(C)]` for a NodeHit IC site with a CONSTANT key.
// Mirrors emitInlineGetGlobalNodeHitArm64 but reads the table from R(B)
// and adds IsTable + hmask bounds + gen + nodeRef + NodeKey guards (see
// emitTableNodeHitPreludeArm64; the global version has a fixed table
// identity and key). Byte-equal to host icGetTable NodeHit.
// Read is side-effect free → miss tail is seg2seg-eligible.
func emitInlineGetTableNodeHitArm64(cb *codeBuf, pc int32, a, b uint8, c int) bool {
	if cb.proto == nil || int(pc) < 0 || int(pc) >= len(cb.proto.IC) {
		return false
	}
	snap := cb.proto.IC[pc]
	if snap.Kind != bytecode.ICKindNodeHit {
		return false
	}
	if c < 256 {
		return false
	}
	kidx := c - 256
	if kidx < 0 || kidx >= len(cb.proto.Consts) {
		return false
	}
	stableKey := cb.proto.Consts[kidx]
	if value.Value(stableKey) == value.Nil {
		return false
	}
	var guardFixups []int32

	emitTableNodeHitPreludeArm64(cb, b, snap.Index, snap.Shape, &guardFixups)

	// Guard 4: NodeKey ([X4 + Index*24]) == stableKey.
	cb.emit(jitarm64.EmitMovXdImm64(nil, 2, uint64(snap.Index)*24))
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 3, 4, 2))
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, 3, 0))
	cb.emit(jitarm64.EmitMovXdImm64(nil, 5, stableKey))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 5))
	guardFixups = append(guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondNE, 0))

	// X4 = NodeVal ([X4 + Index*24 + 8]); Guard 5: != Nil.
	cb.emit(jitarm64.EmitMovXdImm64(nil, 2, uint64(snap.Index)*24+8))
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 3, 4, 2))
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 4, 3, 0))
	cb.emit(jitarm64.EmitMovXdImm64(nil, 5, uint64(value.Nil)))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 4, 5))
	guardFixups = append(guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0))

	// Store R(A) = X4; b done.
	cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 4, regX26, uint16(a)*8))
	bDoneOff := cb.pos()
	cb.emit([]byte{0x00, 0x00, 0x00, 0x14}) // b done (patched below)

	// miss: seg2seg deopt guard (read idempotent) + exit-reason.
	missOff := cb.pos()
	for _, po := range guardFixups {
		patchBCondArm64(cb, po, missOff)
	}
	emitSegCallDeoptGuardArm64(cb)
	emitExitReasonArm64(cb, jit.HelperGetTable, pc, int32(a), int32(b), int32(c))

	// done:
	doneOff := cb.pos()
	patchArm64B26(cb, bDoneOff, doneOff)
	return true
}

// emitInlineSetTableNodeHitArm64 is the arm64 mirror of the SETTABLE
// NodeHit inline plan (arm64-only, issue #67). `R(A)[K(B)] := RK(C)` for
// a NodeHit IC site with a CONSTANT key: overwrites an existing key's
// value (raw arena store, no rehash / __newindex / gen bump). Byte-equal
// to host icSetTable NodeHit. Miss tail has NO seg2seg deopt guard (write
// has side effects).
func emitInlineSetTableNodeHitArm64(cb *codeBuf, pc int32, a uint8, b, c int) bool {
	if cb.proto == nil || int(pc) < 0 || int(pc) >= len(cb.proto.IC) {
		return false
	}
	snap := cb.proto.IC[pc]
	if snap.Kind != bytecode.ICKindNodeHit {
		return false
	}
	if b < 256 {
		return false
	}
	bkidx := b - 256
	if bkidx < 0 || bkidx >= len(cb.proto.Consts) {
		return false
	}
	stableKey := cb.proto.Consts[bkidx]
	if value.Value(stableKey) == value.Nil {
		return false
	}
	if c >= 256 {
		if ckidx := c - 256; ckidx < 0 || ckidx >= len(cb.proto.Consts) {
			return false
		}
	}
	var guardFixups []int32

	emitTableNodeHitPreludeArm64(cb, a, snap.Index, snap.Shape, &guardFixups)

	// Guard 4: NodeKey ([X4 + Index*24]) == stableKey.
	cb.emit(jitarm64.EmitMovXdImm64(nil, 2, uint64(snap.Index)*24))
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 3, 4, 2))
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, 3, 0))
	cb.emit(jitarm64.EmitMovXdImm64(nil, 5, stableKey))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 5))
	guardFixups = append(guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondNE, 0))

	// X3 = &NodeVal = X4 + Index*24 + 8.
	cb.emit(jitarm64.EmitMovXdImm64(nil, 2, uint64(snap.Index)*24+8))
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 3, 4, 2))

	// Guard 5: existing NodeVal ([X3]) != Nil (key exists).
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, 3, 0))
	cb.emit(jitarm64.EmitMovXdImm64(nil, 5, uint64(value.Nil)))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 5))
	guardFixups = append(guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0))

	// X0 = RK(C) value; Guard 6: != Nil (writing Nil deletes).
	if c < 256 {
		cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(c)*8))
	} else {
		cb.emit(jitarm64.EmitMovXdImm64(nil, 0, cb.proto.Consts[c-256]))
	}
	// X5 still holds Nil bits from Guard 5.
	cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 5))
	guardFixups = append(guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0))

	// Store [X3] = X0; b done.
	cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 0, 3, 0))
	bDoneOff := cb.pos()
	cb.emit([]byte{0x00, 0x00, 0x00, 0x14}) // b done

	// miss: NO seg2seg deopt guard (write has side effects) + exit-reason.
	missOff := cb.pos()
	for _, po := range guardFixups {
		patchBCondArm64(cb, po, missOff)
	}
	emitExitReasonArm64(cb, jit.HelperSetTable, pc, int32(a), int32(b), int32(c))

	// done:
	doneOff := cb.pos()
	patchArm64B26(cb, bDoneOff, doneOff)
	return true
}

// emitTablePreludeArm64 emits the shared GETTABLE/SETTABLE ArrayHit
// prelude: IsTable guard on R(tblReg), GCRef extraction, arena base
// load, key load + IsNumber guard + f64→int round-trip check, bounds
// check against live asize, and slot address computation.
//
// Register state on fall-through (all guards passed):
//
//	X1 = arena base
//	X3 = absolute slot address (arrayBase + (idx-1)*8)
//	X4 = slot value
//	X5 = value.Nil bits (reusable for Nil compares)
//
// Guard misses branch to the miss block; their patch offsets are
// appended to *guardFixups.
//
// vs amd64: FCMPE leaves Z=0 for unordered operands, so a single B.NE
// covers both "fractional" and "NaN" (amd64 needs jne + jp). The slot
// address survives in X3, so SETTABLE needs no idx recompute.
//
// NOTE: no TableRef / gen identity guards — same reasoning as the
// amd64 emit: a non-Nil array slot read/overwrite is correct for ANY
// table value (no __index/__newindex, bounds from live asize); the IC
// snapshot only gates WHICH pc sites get the inline emit.
func emitTablePreludeArm64(cb *codeBuf, tblReg uint8, keyRK int, guardFixups *[]int32) {
	// --- Guard 1: R(tblReg) is a Table (tag == 0xFFFC) ---
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(tblReg)*8))
	cb.emit(jitarm64.EmitLsrXdImm6(nil, 4, 0, 48))
	cb.emit(jitarm64.EmitMovzWdImm16(nil, 5, uint16(value.TagTable)))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 4, 5))
	*guardFixups = append(*guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondNE, 0))

	// --- GCRef extract: X0 &= payloadMask; X3 = arenaBase + X0 ---
	cb.emit(jitarm64.EmitMovXdImm64(nil, 5, 0x0000_FFFF_FFFF_FFFF))
	cb.emit(jitarm64.EmitAndXdXnXm(nil, 0, 0, 5))
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 1, regX27,
		uint16(jit.JITContextArenaBaseOffset)))
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 3, 1, 0))

	// --- Load key from RK into X0 ---
	if keyRK < 256 {
		cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(keyRK)*8))
	} else {
		cb.emit(jitarm64.EmitMovXdImm64(nil, 0, cb.proto.Consts[keyRK-256]))
	}

	// --- Guard: IsNumber(key) — key < qNanBoxBase ---
	cb.emit(jitarm64.EmitMovXdImm64(nil, 5, qNanBoxBaseArm64))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 5))
	*guardFixups = append(*guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondHS, 0))

	// --- f64 → int round trip: X2 = trunc(key); verify integral ---
	cb.emit(jitarm64.EmitFmovDdFromXn(nil, 0, 0))
	cb.emit(jitarm64.EmitFcvtzsXdDn(nil, 2, 0))
	cb.emit(jitarm64.EmitScvtfDdXn(nil, 1, 2))
	cb.emit(jitarm64.EmitFcmpeDnDm(nil, 0, 1))
	*guardFixups = append(*guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondNE, 0))

	// --- Bounds: 1 <= idx <= asize (asize = word1 low32 at +8) ---
	cb.emit(jitarm64.EmitCmpXnImm12(nil, 2, 1))
	*guardFixups = append(*guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondLT, 0))
	cb.emit(jitarm64.EmitLdrWtFromXnDisp(nil, 4, 3, 8))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 2, 4))
	*guardFixups = append(*guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondGT, 0))

	// --- Slot addr: X3 = arenaBase + arrayRef + (idx-1)*8 ---
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 4, 3, 16)) // arrayRef (word2)
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 4, 4, 1))
	cb.emit(jitarm64.EmitSubXdImm12(nil, 2, 2, 1))
	cb.emit(jitarm64.EmitLslXdImm6(nil, 2, 2, 3))
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 3, 4, 2))

	// --- Load slot value + set up X5 = Nil for the caller's guards ---
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 4, 3, 0))
	cb.emit(jitarm64.EmitMovXdImm64(nil, 5, uint64(value.Nil)))
}

// emitInlineGetTableArrayHitArm64 emits the GETTABLE ArrayHit inline
// fast path (guards + live-table array slot load; miss → exit-reason).
// Returns true when the inline path was emitted.
func emitInlineGetTableArrayHitArm64(cb *codeBuf, pc int32, a, b uint8, c int) bool {
	if cb.proto == nil || int(pc) < 0 || int(pc) >= len(cb.proto.IC) {
		return false
	}
	if cb.proto.IC[pc].Kind != bytecode.ICKindArrayHit {
		return false
	}
	// Pre-emit K sanity: bail before any bytes are emitted (a mid-emit
	// bail would leave guard fixups dangling).
	if c >= 256 {
		if kidx := c - 256; kidx < 0 || kidx >= len(cb.proto.Consts) {
			return false
		}
	}

	var guardFixups []int32
	emitTablePreludeArm64(cb, b, c, &guardFixups)

	// Guard: slot != Nil (Nil routes to the helper for the __index
	// chain). X4 = slot value, X5 = Nil from the prelude.
	cb.emit(jitarm64.EmitCmpXnXm(nil, 4, 5))
	guardFixups = append(guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0))

	// Store R(A) = slot; b done.
	cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 4, regX26, uint16(a)*8))
	bDoneOff := cb.pos()
	cb.emit([]byte{0x00, 0x00, 0x00, 0x14})

	// miss: deopt when running as a seg2seg callee (issue #50:
	// GETTABLE ArrayHit sites are seg2seg-eligible — the inline read
	// is side-effect free, so a deopt redo is idempotent), else the
	// exit-reason slow path.
	missOff := cb.pos()
	for _, po := range guardFixups {
		patchBCondArm64(cb, po, missOff)
	}
	emitSegCallDeoptGuardArm64(cb)
	emitExitReasonArm64(cb, jit.HelperGetTable, pc, int32(a), int32(b), int32(c))

	// done:
	patchArm64B26(cb, bDoneOff, cb.pos())
	return true
}

// emitInlineSetTableArrayHitArm64 emits the SETTABLE ArrayHit inline
// overwrite fast path (`R(A)[RK(B)] := RK(C)`): existing non-Nil array
// slot overwritten with a non-Nil value is a raw store for ANY table
// (no __newindex, no rehash, bounds from live asize).
func emitInlineSetTableArrayHitArm64(cb *codeBuf, pc int32, a uint8, b, c int) bool {
	if cb.proto == nil || int(pc) < 0 || int(pc) >= len(cb.proto.IC) {
		return false
	}
	if cb.proto.IC[pc].Kind != bytecode.ICKindArrayHit {
		return false
	}
	for _, rk := range [2]int{b, c} {
		if rk >= 256 {
			if kidx := rk - 256; kidx < 0 || kidx >= len(cb.proto.Consts) {
				return false
			}
		}
	}

	var guardFixups []int32
	emitTablePreludeArm64(cb, a, b, &guardFixups)

	// Guard: existing slot != Nil (a Nil slot means insert semantics —
	// __newindex consultation — so route to the helper).
	cb.emit(jitarm64.EmitCmpXnXm(nil, 4, 5))
	guardFixups = append(guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0))

	// Load the new value RK(C) into X4.
	if c < 256 {
		cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 4, regX26, uint16(c)*8))
	} else {
		cb.emit(jitarm64.EmitMovXdImm64(nil, 4, cb.proto.Consts[c-256]))
	}

	// Guard: new value != Nil (writing Nil is delete semantics).
	cb.emit(jitarm64.EmitCmpXnXm(nil, 4, 5)) // X5 still Nil
	guardFixups = append(guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0))

	// Store [X3] = X4 (slot address survived the value load); b done.
	cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 4, 3, 0))
	bDoneOff := cb.pos()
	cb.emit([]byte{0x00, 0x00, 0x00, 0x14})

	// miss:
	missOff := cb.pos()
	for _, po := range guardFixups {
		patchBCondArm64(cb, po, missOff)
	}
	emitExitReasonArm64(cb, jit.HelperSetTable, pc, int32(a), int32(b), int32(c))

	// done:
	patchArm64B26(cb, bDoneOff, cb.pos())
	return true
}

// emitGETGLOBALArm64 emits GETGLOBAL A Bx: inline NodeHit fast path
// when the IC snapshot allows (mirror of amd64 emitGETGLOBAL /
// emitInlineGetGlobalNodeHit), else the exit-reason path. bx is up to
// 18 bits, split across the b (low 9) / c (high 9) arg slots — the
// dispatcher reassembles bx = b | c<<9.
func emitGETGLOBALArm64(cb *codeBuf, pc int32, a uint8, bx uint16) {
	if emitInlineGetGlobalNodeHitArm64(cb, pc, a, bx) {
		return
	}
	emitExitReasonArm64(cb, jit.HelperGetGlobal, pc, int32(a), int32(bx)&0x1FF, (int32(bx)>>9)&0x1FF)
}

// emitInlineGetGlobalNodeHitArm64 emits the GETGLOBAL NodeHit inline
// fast path. The globals table byte offset (taddr) and the IC snapshot
// (node index + gen) are compile-time constants:
//
//	[Guard: gen (word5 high32 at taddr+40) == snap.Shape]
//	[Load nodeRef = word3 at taddr+24, val = nodeRef + Index*24 + 8]
//	[Guard: val != Nil]
//	[Store val -> R(A)]
//	[b done]
//	miss: <exit-reason HelperGetGlobal>
//	done:
//
// Register use: X1 = arenaBase, X2/X3 = addr scratch, X4 = loaded
// value, X5 = compare imm. taddr can exceed the ldr imm12 range, so
// addresses are formed via mov-imm64 + add instead of scaled
// displacement.
func emitInlineGetGlobalNodeHitArm64(cb *codeBuf, pc int32, a uint8, bx uint16) bool {
	if cb.proto == nil || cb.proto.GlobalsTaddr == 0 || int(pc) >= len(cb.proto.IC) {
		return false
	}
	snap := cb.proto.IC[pc]
	if snap.Kind != bytecode.ICKindNodeHit {
		return false
	}
	taddr := uint64(cb.proto.GlobalsTaddr)
	var guardFixups []int32

	// X1 = arena base
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 1, regX27,
		uint16(jit.JITContextArenaBaseOffset)))

	// Guard: gen == snap.Shape.
	// X2 = taddr+40; X3 = X1+X2; X4 = [X3]; X4 >>= 32; cmp X4, snap.Shape
	cb.emit(jitarm64.EmitMovXdImm64(nil, 2, taddr+40))
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 3, 1, 2))
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 4, 3, 0))
	cb.emit(jitarm64.EmitLsrXdImm6(nil, 4, 4, 32))
	cb.emit(jitarm64.EmitMovXdImm64(nil, 5, uint64(snap.Shape)))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 4, 5))
	guardFixups = append(guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondNE, 0))

	// X4 = nodeRef (word3 at taddr+24), absolute = X4 + X1.
	cb.emit(jitarm64.EmitMovXdImm64(nil, 2, taddr+24))
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 3, 1, 2))
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 4, 3, 0))
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 4, 4, 1))
	// X4 = node val = [X4 + Index*24 + 8]
	cb.emit(jitarm64.EmitMovXdImm64(nil, 2, uint64(snap.Index)*24+8))
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 3, 4, 2))
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 4, 3, 0))

	// Guard: val != Nil.
	cb.emit(jitarm64.EmitMovXdImm64(nil, 5, uint64(value.Nil)))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 4, 5))
	guardFixups = append(guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0))

	// Store R(A) = X4; b done.
	cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 4, regX26, uint16(a)*8))
	bDoneOff := cb.pos()
	cb.emit([]byte{0x00, 0x00, 0x00, 0x14}) // b done (patched below)

	// miss:
	missOff := cb.pos()
	for _, po := range guardFixups {
		patchBCondArm64(cb, po, missOff)
	}
	emitExitReasonArm64(cb, jit.HelperGetGlobal, pc, int32(a), int32(bx)&0x1FF, (int32(bx)>>9)&0x1FF)

	// done:
	doneOff := cb.pos()
	patchArm64B26(cb, bDoneOff, doneOff)
	return true
}

// emitSETGLOBALArm64 emits SETGLOBAL A Bx: inline NodeHit existing-key
// overwrite fast path (mirror of amd64 emitInlineSetGlobalNodeHit),
// else exit-reason. Same bx split as GETGLOBAL.
func emitSETGLOBALArm64(cb *codeBuf, pc int32, a uint8, bx uint16) {
	if emitInlineSetGlobalNodeHitArm64(cb, pc, a, bx) {
		return
	}
	emitExitReasonArm64(cb, jit.HelperSetGlobal, pc, int32(a), int32(bx)&0x1FF, (int32(bx)>>9)&0x1FF)
}

// emitInlineSetGlobalNodeHitArm64: Gtable[K(Bx)] := R(A) when gen
// matches and the slot's existing value is non-Nil (existing-key
// overwrite never rehashes / never consults __newindex) and the new
// value is non-Nil (writing Nil is delete semantics → slow path).
func emitInlineSetGlobalNodeHitArm64(cb *codeBuf, pc int32, a uint8, bx uint16) bool {
	if cb.proto == nil || cb.proto.GlobalsTaddr == 0 || int(pc) >= len(cb.proto.IC) {
		return false
	}
	snap := cb.proto.IC[pc]
	if snap.Kind != bytecode.ICKindNodeHit {
		return false
	}
	taddr := uint64(cb.proto.GlobalsTaddr)
	var guardFixups []int32

	// X1 = arena base
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 1, regX27,
		uint16(jit.JITContextArenaBaseOffset)))

	// Guard: gen == snap.Shape.
	cb.emit(jitarm64.EmitMovXdImm64(nil, 2, taddr+40))
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 3, 1, 2))
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 4, 3, 0))
	cb.emit(jitarm64.EmitLsrXdImm6(nil, 4, 4, 32))
	cb.emit(jitarm64.EmitMovXdImm64(nil, 5, uint64(snap.Shape)))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 4, 5))
	guardFixups = append(guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondNE, 0))

	// X3 = absolute node val slot addr = arenaBase + nodeRef + Index*24 + 8.
	cb.emit(jitarm64.EmitMovXdImm64(nil, 2, taddr+24))
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 3, 1, 2))
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 4, 3, 0))
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 4, 4, 1))
	cb.emit(jitarm64.EmitMovXdImm64(nil, 2, uint64(snap.Index)*24+8))
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 3, 4, 2))

	// Guard: existing slot val != Nil (key exists; delete goes slow).
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 4, 3, 0))
	cb.emit(jitarm64.EmitMovXdImm64(nil, 5, uint64(value.Nil)))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 4, 5))
	guardFixups = append(guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0))

	// X4 = R(A); Guard: new value != Nil (writing Nil deletes → slow).
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 4, regX26, uint16(a)*8))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 4, 5)) // X5 still NilBits
	guardFixups = append(guardFixups, cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0))

	// Store [X3] = X4; b done.
	cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 4, 3, 0))
	bDoneOff := cb.pos()
	cb.emit([]byte{0x00, 0x00, 0x00, 0x14})

	// miss:
	missOff := cb.pos()
	for _, po := range guardFixups {
		patchBCondArm64(cb, po, missOff)
	}
	emitExitReasonArm64(cb, jit.HelperSetGlobal, pc, int32(a), int32(bx)&0x1FF, (int32(bx)>>9)&0x1FF)

	// done:
	doneOff := cb.pos()
	patchArm64B26(cb, bDoneOff, doneOff)
	return true
}

// patchArm64B26 patches an already-emitted unconditional B at bufOff to
// branch to targetOff (imm26 word-scaled, PC = bufOff).
func patchArm64B26(cb *codeBuf, bufOff, targetOff int32) {
	wordDisp := (targetOff - bufOff) / 4
	insn := uint32(0x14000000) | (uint32(wordDisp) & 0x03FFFFFF)
	cb.bytes[bufOff] = byte(insn)
	cb.bytes[bufOff+1] = byte(insn >> 8)
	cb.bytes[bufOff+2] = byte(insn >> 16)
	cb.bytes[bufOff+3] = byte(insn >> 24)
}

// emitNEWTABLEArm64 emits NEWTABLE A B C via exit-reason (allocation
// must happen host-side). AnalyzeNative rejects B/C >= 256 so the
// packed 9-bit arg slots stay faithful.
func emitNEWTABLEArm64(cb *codeBuf, pc int32, a, b, c uint8) {
	emitExitReasonArm64(cb, jit.HelperNewTable, pc, int32(a), int32(b), int32(c))
}

// emitSETLISTArm64 emits SETLIST A B C via the HelperSetList exit-reason
// (the dispatcher runs host.SetList: doSetList + safepoint, may raise).
// Mirror of amd64 emitSETLIST. AnalyzeNative rejects B=0 (to-top, needs a
// live `top` the segment doesn't track) and C=0 (batch number lives in
// the NEXT instruction word, which the CFG would misdecode) — same reject
// precedent as CALL B=0/C=0 — so only fixed B/C forms reach here.
func emitSETLISTArm64(cb *codeBuf, pc int32, a, b, c uint8) {
	emitExitReasonArm64(cb, jit.HelperSetList, pc, int32(a), int32(b), int32(c))
}

// emitCALLArm64 emits CALL A B C via the exit-reason protocol (issue
// #37 step 2, mirror of amd64 emitCALL): Run's dispatcher invokes
// host.CallBaseline (synchronous callee completion) and reenters.
// AnalyzeNative rejects B=0 / C=0 forms (they depend on a live `top`
// the native segment doesn't maintain per-op) and gates acceptance on
// CALL density.
func emitCALLArm64(cb *codeBuf, pc int32, a, b, c uint8) {
	// Issue #50 Spike 5 EmitCallInline fast path (mirror of amd64
	// emitCALL): only when callInlineEnabled + the CALL site has an IC
	// slot + B != 0 (fixed nargs) and C != 0 (fixed nresults; multret is
	// rejected). The fast path guards then either dispatches
	// segment-to-segment or exit-reasons to HelperExecutePlainCall.
	if callInlineEnabled && b != 0 && c != 0 && cb.proto != nil {
		if callSiteIdx := findCallSiteIndex(cb.proto.CallSitePCs, pc); callSiteIdx >= 0 {
			if emitCallInlineFastPathArm64(cb, pc, a, b, c, callSiteIdx) {
				return
			}
		}
	}
	emitExitReasonArm64(cb, jit.HelperCall, pc, int32(a), int32(b), int32(c))
}

// emitTAILCALLArm64 emits the TAILCALL A B C exit-reason (issue #52;
// mirror of amd64 emitTAILCALL, rewritten off the legacy shim channel).
// Like HelperReturn it ALWAYS terminates the segment run: Run's
// dispatcher loop handles HelperTailCall directly, calling
// host.TailCall and branching on its tri-state return — 0 = Lua tail
// call completed (Run returns 0 WITHOUT DoReturn), 1 = err, 2 = host
// tail call (results in R(A..); Run decodes the trailing dead RETURN at
// pc+1 and finishes via host.DoReturn). No arm reenters the segment, so
// the resume fixup is dropped like HelperReturn's.
//
// No seg2seg deopt guard: TAILCALL is not in seg2segOpsEligible, so a
// Proto containing it never runs as an in-segment callee (same as
// SELF / CONCAT / SETLIST).
func emitTAILCALLArm64(cb *codeBuf, pc int32, a, b, c uint8) {
	emitExitReasonArm64(cb, jit.HelperTailCall, pc, int32(a), int32(b), int32(c))
	cb.pendingResumeOffFixups = cb.pendingResumeOffFixups[:0]
}

// emitSelfTailCallLoopArm64 emits the issue #112 in-segment
// self-tail-call fast path (mirror of the amd64 emitSelfTailCallLoop —
// see its doc for semantics, the full-64-bit identity guard rationale,
// the no-CLOSURE gate, and the mandatory #102 fuel guard):
//
//	ldr  x9, [x26 + A*8]           ; callee value
//	ldr  x10, [x27 + closureRefOff]
//	mov  x11, TagFunction<<48
//	orr  x10, x10, x11             ; boxed self closure
//	cmp  x9, x10
//	b.ne slow
//	<move args>                    ; R(k) = R(A+1+k)
//	<nil-fill>                     ; R(nargs..MaxStack-1) = Nil
//	<hit counter inc>
//	<count the tail call>          ; the frame's tail-call count and flag
//	ldr-sub-str loopFuel; cbnz entry
//	<HelperLoopFuel exit tail>     ; resume -> b entry
//	slow:
func emitSelfTailCallLoopArm64(cb *codeBuf, proto *bytecode.Proto, pc int32, a, b uint8) bool {
	if proto == nil || proto.IsVararg {
		return false
	}
	nargs := int32(b) - 1
	if b == 0 || nargs > int32(proto.NumParams) {
		return false
	}
	for _, ins := range proto.Code {
		if bytecode.Op(ins) == bytecode.CLOSURE {
			return false
		}
	}
	maxStack := int32(proto.MaxStack)

	// Identity guard (full 64-bit compare).
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 9, regX26, uint16(a)*8))
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 10, regX27,
		uint16(jit.JITContextCurrentClosureRefOffset)))
	cb.emit(jitarm64.EmitMovXdImm64(nil, 11, uint64(value.TagFunction)<<48))
	cb.emit(jitarm64.EmitOrrXdXnXm(nil, 10, 10, 11))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 9, 10))
	bneSlowOff := int(cb.pos())
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondNE, 0)) // -> slow

	// Arg move: R(k) = R(A+1+k) (ascending, mirror of doTailCall).
	for k := int32(0); k < nargs; k++ {
		cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 9, regX26, uint16((int32(a)+1+k)*8)))
		cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 9, regX26, uint16(k*8)))
	}
	// Nil-fill [nargs, MaxStack).
	if nargs < maxStack {
		cb.emit(jitarm64.EmitMovXdImm64(nil, 9, uint64(value.Nil)))
		for k := nargs; k < maxStack; k++ {
			cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 9, regX26, uint16(k*8)))
		}
	}
	// Prove-the-path: inc qword [SelfTailCallHitCountAddr].
	cb.emit(jitarm64.EmitMovXdImm64(nil, 9, SelfTailCallHitCountAddr()))
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 10, 9, 0))
	cb.emit(jitarm64.EmitAddXdImm12(nil, 10, 10, 1))
	cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 10, 9, 0))
	// One more tail-call level for the frame, up to the host's limit
	// (mirror of amd64):
	//	ldr  x9, [x27 + frameTailDepthAddrOff]
	//	ldrb w10, [x9]
	//	cmp  x10, #FrameTailDepthMax
	//	b.hs counted
	//	add  x10, x10, #1
	//	strb w10, [x9]
	//	ldr  x9, [x27 + frameTailcallAddrOff]
	//	movz w10, #1
	//	strb w10, [x9]
	//	counted:
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 9, regX27,
		uint16(jit.JITContextFrameTailDepthAddrOffset)))
	cb.emit(jitarm64.EmitLdrbWtFromXnDisp(nil, 10, 9, 0))
	cb.emit(jitarm64.EmitCmpXnImm12(nil, 10, jit.FrameTailDepthMax))
	bhsCountedOff := cb.pos()
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondHS, 0)) // -> counted
	cb.emit(jitarm64.EmitAddXdImm12(nil, 10, 10, 1))
	cb.emit(jitarm64.EmitStrbWtToXnDisp(nil, 10, 9, 0))
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 9, regX27,
		uint16(jit.JITContextFrameTailcallAddrOffset)))
	cb.emit(jitarm64.EmitMovzWdImm16(nil, 10, 1))
	cb.emit(jitarm64.EmitStrbWtToXnDisp(nil, 10, 9, 0))
	patchBCondArm64(cb, bhsCountedOff, cb.pos())
	// Loop back-edge fuel (issue #102): ldr-sub-str + cbnz entry (BB 0).
	cb.emit(jitarm64.EmitLdrWtFromXnDisp(nil, 16, regX27,
		uint16(jit.JITContextLoopFuelOffset)))
	cb.emit(jitarm64.EmitSubXdImm12(nil, 16, 16, 1))
	cb.emit(jitarm64.EmitStrWtToXnDisp(nil, 16, regX27,
		uint16(jit.JITContextLoopFuelOffset)))
	cbnzOff := cb.pos()
	cb.emit(jitarm64.EmitCbnzW(nil, 16, 0))
	cb.addFixupKind(cbnzOff, cbnzOff+4, 0, fixupKindArm64Cond) // -> BB 0
	// Fuel exhausted: HelperLoopFuel round trip, resume -> entry. No
	// seg2seg deopt guard (TAILCALL protos never run as seg2seg callees).
	emitExitReasonArm64(cb, jit.HelperLoopFuel, pc, 0, 0, 0)
	emitResumePreludeIfPendingArm64(cb)
	emitJMPArm64Fixup(cb, 0)

	// slow:
	patchBCondArm64(cb, int32(bneSlowOff), cb.pos())
	return true
}

// emitSELFArm64 emits SELF A B C (R(A+1) := R(B); R(A) := R(B)[RK(C)])
// via the HelperSelf exit-reason (the dispatcher runs host.Self:
// IC-backed method lookup + __index, may raise). Mirror of amd64
// emitSELF. c is an RK operand (the method name is usually a string
// constant, K index >= 256) — it rides the 9-bit c slot of the
// exit-reason packing, so it must NOT be narrowed to uint8.
func emitSELFArm64(cb *codeBuf, pc int32, a, b uint8, c int) {
	emitExitReasonArm64(cb, jit.HelperSelf, pc, int32(a), int32(b), int32(c))
}

// emitCLOSUREArm64 emits the CLOSURE A Bx exit-reason (issue #52; mirror
// of amd64 emitCLOSURE, rewritten off the legacy shim channel). The
// dispatcher calls host.Closure, which builds the closure into R(A) and
// consumes the upvalue pseudo-instructions host-side; the translator's
// walks skip those words (see nextRealPC), so the segment's resume
// entry is the op after the pseudos. Bx exceeds the 9-bit b/c payload
// slots; pack it like GETGLOBAL's 18-bit split (b = low 9, c = high 9).
// No deopt guard: CLOSURE is not in seg2segOpsEligible.
func emitCLOSUREArm64(cb *codeBuf, pc int32, a uint8, bx int) {
	emitExitReasonArm64(cb, jit.HelperClosure, pc, int32(a),
		int32(bx&0x1FF), int32((bx>>9)&0x1FF))
}

// emitCLOSEArm64 emits the CLOSE A exit-reason (issue #52; mirror of
// amd64 emitCLOSE): the dispatcher calls host.Close (closes all open
// upvalues >= R(A); never raises). No deopt guard: CLOSE is not in
// seg2segOpsEligible.
func emitCLOSEArm64(cb *codeBuf, pc int32, a uint8) {
	emitExitReasonArm64(cb, jit.HelperClose, pc, int32(a), 0, 0)
}

// emitFORPREPArm64 emits arm64 FORPREP via shimForPrep + jump to
// FORLOOP block.
func emitFORPREPArm64(cb *codeBuf, pc int32, a uint8, targetBB int) {
	emitCallShimArm64(cb, shimForPrepAddr(), []int32{0, pc, int32(a)})
	emitJMPArm64(cb, targetBB)
}

// emitEQArm64 emits arm64 EQ via shimEq (shim-based fallback for
// non-inline path). The inline path uses inlineRawEqArm64 in
// translator_native_arm64.go.
func emitEQArm64(cb *codeBuf, pc int32, a uint8, b, c int) {
	emitCallShimArm64(cb, shimEqAddr(), []int32{0, pc, int32(b), int32(c)})
	_ = a
}

// emitLTArm64 / emitLEArm64: shim fallback for LT/LE. The inline path
// uses inlineNumericCompareArm64.
func emitLTArm64(cb *codeBuf, pc int32, a uint8, b, c int) {
	emitCallShimArm64(cb, shimCompareAddr(), []int32{0, pc, int32(bytecode.LT), int32(b), int32(c)})
	_ = a
}
func emitLEArm64(cb *codeBuf, pc int32, a uint8, b, c int) {
	emitCallShimArm64(cb, shimCompareAddr(), []int32{0, pc, int32(bytecode.LE), int32(b), int32(c)})
	_ = a
}

// emitTFORLOOPArm64 emits the TFORLOOP A C exit-reason + packed-result
// branch (issue #52; mirror of amd64 emitTFORLOOP, rewritten off the
// legacy shim channel — the old shim version had a TODO'd unconditional
// fall-through). The dispatcher calls host.TForLoop and stores the
// continue verdict into exitArg0 (1 = continue, 0 = exit); the resume
// block reads it back and branches to succBack (the back-edge JMP) or
// succOut, mirroring inlineNumericCompareArm64's slow-block protocol.
// No deopt guard: TFORLOOP is not in seg2segOpsEligible.
func emitTFORLOOPArm64(cb *codeBuf, pc int32, a, c uint8, succBack, succOut int) {
	emitExitReasonArm64(cb, jit.HelperTForLoop, pc, int32(a), 0, int32(c))
	// Bind the resume entry right here (the branch decision must happen
	// in-segment; only the segment knows the successor offsets).
	emitResumePreludeIfPendingArm64(cb)
	// ldr X0, [X27 + exitArg0Off]; cbnz X0 -> succBack; b succOut
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX27,
		uint16(jit.JITContextExitArg0Offset)))
	cbnzOff := cb.pos()
	cb.emit(jitarm64.EmitCbnzW(nil, 0, 0))
	cb.addFixupKind(cbnzOff, cb.pos(), succBack, fixupKindArm64Cond)
	emitJMPArm64Fixup(cb, succOut)
}

// emitNOTArm64 emits arm64 NOT R(A) := not R(B). Never raises.
//
// TODO: full inline implementation is complex on arm64 (imm64 loads
// take 3 or 4 instructions, so laying out the branches with rel19
// offsets requires careful arithmetic). Deferred until native path is
// enabled in production. Returns without emitting -- callers must not
// use this until fixed. For safety, panic.
func emitNOTArm64(cb *codeBuf, a, b uint8) {
	_ = cb
	_ = a
	_ = b
	panic("emitNOTArm64: inline NOT not yet implemented; use amd64-only path")
}
