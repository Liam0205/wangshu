//go:build wangshu_p3

package wasm

// Closure construction + scoped upvalue closing (PW7, 02-translation §3.7).
//
// CLOSURE/CLOSE both go through helpers: CLOSURE involves arena allocation +
// open/close upvalue chain management (gibbous itself never allocates,
// 00-overview §8); CLOSE closing open upvalues is a Go-side open-chain
// operation. Both reuse the interpreter's makeClosure/closeUpvals, so
// byte-equal holds naturally.
//
// CLOSURE is followed by SubNUps[Bx] pseudo-instructions (MOVE/GETUPVAL
// describing upvalue capture) that the emit layer skips translating
// (translate.go emitOpcode returns skip); makeClosure inside the helper reads
// ci.pc to consume them.

import "github.com/Liam0205/wangshu/internal/bytecode"

// emitClosure CLOSURE A Bx —— R(A) := closure(Proto[Bx]) (02 §3.7.1).
//
//	(call h_closure(base,pc,a,bx))   ;; helper: makeClosure + setReg + safepoint
//	<emitBaseOrRaise>
//
// makeClosure does not enter a Lua frame. The collection at the helper's end
// can run a finalizer, which can move the value stack: the frame takes $base
// from the helper, as for the other helpers that collect.
func (c *Compiler) emitClosure(em *emitter, ins bytecode.Instruction, pc int32) {
	a := int32(bytecode.A(ins))
	bx := int32(bytecode.Bx(ins))
	em.localGet(localBase)
	em.i32Const(pc)
	em.i32Const(a)
	em.i32Const(bx)
	em.call(helperClosure)
	c.emitBaseOrRaise(em)
}

// emitClose CLOSE A —— close all open upvalues ≥ R(A) (02 §3.7.2, pure state operation).
//
//	(call h_close(base,pc,a))   ;; helper: closeUpvals; returns status always 0, discarded
//
// CLOSE has no error and no return value; the helper returns i32 status
// (signature reuses typeForPrep), and the emit side drops it.
func (c *Compiler) emitClose(em *emitter, ins bytecode.Instruction, pc int32) {
	a := int32(bytecode.A(ins))
	em.localGet(localBase)
	em.i32Const(pc)
	em.i32Const(a)
	em.call(helperClose)
	em.drop() // status always 0, discarded
}
