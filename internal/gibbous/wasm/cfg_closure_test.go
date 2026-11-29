//go:build wangshu_p3

package wasm

import (
	"testing"

	"github.com/Liam0205/wangshu/internal/bytecode"
)

// blockStarts returns the start pcs of the blocks of c, in order.
func blockStarts(c *cfg) []int32 {
	starts := make([]int32, len(c.blocks))
	for i, b := range c.blocks {
		starts[i] = b.startPC
	}
	return starts
}

func sameStarts(a, b []int32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestCFG_LoadBoolThatSkipsNothingEndsNoBlock covers `local done = false` followed by a closure
// that captures a variable (issue #382):
//
//	0: LOADBOOL 2 0 0
//	1: CLOSURE  3 0
//	2: MOVE     0 1    (pseudo-instruction)
//	3: RETURN   0 2
//	4: RETURN   0 1
//
// A LOADBOOL with C = 0 is a plain assignment. Treated like one that skips, it makes pc 1 and
// pc 2 block starts, and the block at pc 2 begins with the pseudo-instruction.
func TestCFG_LoadBoolThatSkipsNothingEndsNoBlock(t *testing.T) {
	proto := &bytecode.Proto{
		Code: []bytecode.Instruction{
			insABC(bytecode.LOADBOOL, 2, 0, 0),
			bytecode.EncodeABx(bytecode.CLOSURE, 3, 0),
			insABC(bytecode.MOVE, 0, 1, 0),
			insABC(bytecode.RETURN, 0, 2, 0),
			insABC(bytecode.RETURN, 0, 1, 0),
		},
		SubNUps: []uint8{1},
	}
	c := buildCFG(proto)
	if got, want := blockStarts(c), []int32{0, 4}; !sameStarts(got, want) {
		t.Fatalf("block starts %v, want %v", got, want)
	}
	if n := len(c.reachableBlocks()); n != 1 {
		t.Errorf("%d reachable blocks, want 1", n)
	}
}

// TestCFG_LoadBoolThatSkips keeps the pair a comparison is turned into a boolean with:
//
//	0: LT       1 0 1
//	1: JMP      +1        (to 3)
//	2: LOADBOOL 2 0 1     (skips 3)
//	3: LOADBOOL 2 1 0
//	4: MOVE     3 2
//	5: RETURN   3 2
//
// The LOADBOOL at pc 2 skips, so pc 3 and pc 4 start blocks and its one successor is the block
// at pc 4; nothing else makes pc 4 a block start. The one at pc 3 does not skip and adds no
// block start of its own: pc 5 is not one.
func TestCFG_LoadBoolThatSkips(t *testing.T) {
	proto := &bytecode.Proto{Code: []bytecode.Instruction{
		insABC(bytecode.LT, 1, 0, 1),
		insAsBx(bytecode.JMP, 0, 1),
		insABC(bytecode.LOADBOOL, 2, 0, 1),
		insABC(bytecode.LOADBOOL, 2, 1, 0),
		insABC(bytecode.MOVE, 3, 2, 0),
		insABC(bytecode.RETURN, 3, 2, 0),
	}}
	c := buildCFG(proto)
	if got, want := blockStarts(c), []int32{0, 1, 2, 3, 4}; !sameStarts(got, want) {
		t.Fatalf("block starts %v, want %v", got, want)
	}
	skipping := c.blocks[c.pcToBB[2]]
	if len(skipping.succs) != 1 || skipping.succs[0] != c.pcToBB[4] {
		t.Errorf("successors of the block at pc 2: %v, want [%d]", skipping.succs, c.pcToBB[4])
	}
	plain := c.blocks[c.pcToBB[3]]
	if len(plain.succs) != 1 || plain.succs[0] != c.pcToBB[4] {
		t.Errorf("successors of the block at pc 3: %v, want [%d]", plain.succs, c.pcToBB[4])
	}
}

// TestCompiler_BlockBoundaryInsidePseudoInstructions covers the guard for code the frontend does
// not produce: a jump whose target is a CLOSURE's pseudo-instruction.
//
//	0: TEST     0 0 0
//	1: JMP      +1        (to 3)
//	2: CLOSURE  1 0
//	3: MOVE     0 0       (pseudo-instruction, and a jump target)
//	4: RETURN   0 1
//
// A block starts at pc 3, inside the pseudo-instructions. SupportsAllOpcodes turns the function
// away, and translate, asked anyway, reports an error instead of emitting the word at pc 3 as
// an instruction.
func TestCompiler_BlockBoundaryInsidePseudoInstructions(t *testing.T) {
	c, cleanup := newTestCompiler(t)
	defer cleanup()
	proto := &bytecode.Proto{
		Code: []bytecode.Instruction{
			insABC(bytecode.TEST, 0, 0, 0),
			insAsBx(bytecode.JMP, 0, 1),
			bytecode.EncodeABx(bytecode.CLOSURE, 1, 0),
			insABC(bytecode.MOVE, 0, 0, 0),
			insABC(bytecode.RETURN, 0, 1, 0),
		},
		SubNUps: []uint8{1},
	}
	if c.SupportsAllOpcodes(proto) {
		t.Errorf("SupportsAllOpcodes accepted a block boundary inside a CLOSURE's pseudo-instructions")
	}
	if _, err := c.translate(proto); err == nil {
		t.Errorf("translate emitted a block that starts with a pseudo-instruction")
	}

	// Two pseudo-instructions, the jump landing on the second: the block that holds the
	// CLOSURE ends between them.
	//
	//	0: TEST     0 0 0
	//	1: JMP      +2        (to 4)
	//	2: CLOSURE  2 0
	//	3: MOVE     0 0       (pseudo-instruction)
	//	4: MOVE     0 1       (pseudo-instruction, and a jump target)
	//	5: RETURN   0 1
	between := &bytecode.Proto{
		Code: []bytecode.Instruction{
			insABC(bytecode.TEST, 0, 0, 0),
			insAsBx(bytecode.JMP, 0, 2),
			bytecode.EncodeABx(bytecode.CLOSURE, 2, 0),
			insABC(bytecode.MOVE, 0, 0, 0),
			insABC(bytecode.MOVE, 0, 1, 0),
			insABC(bytecode.RETURN, 0, 1, 0),
		},
		SubNUps: []uint8{2},
	}
	if c.SupportsAllOpcodes(between) {
		t.Errorf("SupportsAllOpcodes accepted a block boundary between two pseudo-instructions")
	}
	if _, err := c.translate(between); err == nil {
		t.Errorf("translate emitted a block that starts with the second pseudo-instruction")
	}

	// The same code with the jump landing after the pseudo-instruction is what the frontend
	// produces for `if a then f = function() return a end end`, and is accepted.
	wellFormed := &bytecode.Proto{
		Code: []bytecode.Instruction{
			insABC(bytecode.TEST, 0, 0, 0),
			insAsBx(bytecode.JMP, 0, 2),
			bytecode.EncodeABx(bytecode.CLOSURE, 1, 0),
			insABC(bytecode.MOVE, 0, 0, 0),
			insABC(bytecode.RETURN, 0, 1, 0),
		},
		SubNUps: []uint8{1},
	}
	if !c.SupportsAllOpcodes(wellFormed) {
		t.Errorf("SupportsAllOpcodes rejected a block that ends after a CLOSURE's pseudo-instructions")
	}
	if _, err := c.translate(wellFormed); err != nil {
		t.Errorf("translate: %v", err)
	}
}
