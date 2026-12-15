//go:build wangshu_p3

package wasm

import (
	"testing"

	"github.com/Liam0205/wangshu/internal/bytecode"
	"github.com/Liam0205/wangshu/internal/value"
)

// TestCFG_TestOfABooleanLiteral builds what a tested boolean literal compiles to,
//
//	0: LOADBOOL 1 <literal> 0
//	1: TEST or TESTSET of register 1
//	2: JMP      +1        (to 4)
//	3: LOADK    2 0
//	4: RETURN   0 1
//
// and checks that the block of the test has the one successor the test takes: the JMP at
// pc 2 when the truth of the literal equals the test's C, the instruction at pc 3 otherwise.
// The side it does not take is unreachable unless something else leads there, which decides
// whether SupportsAllOpcodes looks at it: the LOADK at pc 3 loads a string constant, which P3
// does not translate.
func TestCFG_TestOfABooleanLiteral(t *testing.T) {
	cases := []struct {
		name    string
		literal int
		test    bytecode.Instruction
		known   bool
		succ    int32 // pc of the one successor when known
	}{
		{"false, TEST C=0 (if false then)", 0, insABC(bytecode.TEST, 1, 0, 0), true, 2},
		{"true, TEST C=0", 1, insABC(bytecode.TEST, 1, 0, 0), true, 3},
		{"false, TEST C=1", 0, insABC(bytecode.TEST, 1, 0, 1), true, 3},
		{"true, TEST C=1 (true or x as a condition)", 1, insABC(bytecode.TEST, 1, 0, 1), true, 2},
		{"false, TESTSET C=0 (z = false and x)", 0, insABC(bytecode.TESTSET, 0, 1, 0), true, 2},
		{"true, TESTSET C=0", 1, insABC(bytecode.TESTSET, 0, 1, 0), true, 3},
		{"true, TESTSET C=1 (z = true or x)", 1, insABC(bytecode.TESTSET, 0, 1, 1), true, 2},
		{"false, TESTSET C=1", 0, insABC(bytecode.TESTSET, 0, 1, 1), true, 3},
		{"TEST of another register", 0, insABC(bytecode.TEST, 2, 0, 0), false, 0},
		{"TESTSET from another register", 0, insABC(bytecode.TESTSET, 1, 2, 0), false, 0},
	}
	comp, done := newTestCompiler(t)
	defer done()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			proto := &bytecode.Proto{
				Code: []bytecode.Instruction{
					insABC(bytecode.LOADBOOL, 1, tc.literal, 0),
					tc.test,
					insAsBx(bytecode.JMP, 0, 1),
					bytecode.EncodeABx(bytecode.LOADK, 2, 0),
					insABC(bytecode.RETURN, 0, 1, 0),
				},
				MaxStack:     3,
				Consts:       make([]value.Value, 1),
				StringLits:   []string{"s"},
				StringLitIdx: []int32{0},
			}
			c := buildCFG(proto)
			blk := c.blocks[c.pcToBB[1]]
			if blk.startPC != 0 {
				t.Fatalf("the test's block starts at pc %d, want 0", blk.startPC)
			}
			if !tc.known {
				if len(blk.succs) != 2 {
					t.Errorf("successors %v, want the blocks at pc 2 and pc 3", blk.succs)
				}
				if comp.SupportsAllOpcodes(proto) {
					t.Errorf("SupportsAllOpcodes accepted a function that can reach the LOADK of a string")
				}
				return
			}
			if len(blk.succs) != 1 || blk.succs[0] != c.pcToBB[tc.succ] {
				t.Fatalf("successors %v, want [%d] (the block at pc %d)", blk.succs, c.pcToBB[tc.succ], tc.succ)
			}
			reach := c.reachableBlocks()
			if got, want := reach[c.pcToBB[3]], tc.succ == 3; got != want {
				t.Errorf("the block at pc 3 reachable: %v, want %v", got, want)
			}
			if got, want := comp.SupportsAllOpcodes(proto), tc.succ == 2; got != want {
				t.Errorf("SupportsAllOpcodes = %v, want %v", got, want)
			}
		})
	}
}

// TestCFG_TestOfABooleanLiteral_NotInTheSameBlock: a test that something else jumps to is a
// block start, and the LOADBOOL in front of it says nothing about the value a jump brings.
//
//	0: TEST     0 0 0
//	1: JMP      +1        (to 3)
//	2: LOADBOOL 1 0 0
//	3: TEST     1 0 0     (reached from pc 1 as well)
//	4: JMP      +1        (to 6)
//	5: LOADK    2 0
//	6: RETURN   0 1
func TestCFG_TestOfABooleanLiteral_NotInTheSameBlock(t *testing.T) {
	proto := &bytecode.Proto{Code: []bytecode.Instruction{
		insABC(bytecode.TEST, 0, 0, 0),
		insAsBx(bytecode.JMP, 0, 1),
		insABC(bytecode.LOADBOOL, 1, 0, 0),
		insABC(bytecode.TEST, 1, 0, 0),
		insAsBx(bytecode.JMP, 0, 1),
		bytecode.EncodeABx(bytecode.LOADK, 2, 0),
		insABC(bytecode.RETURN, 0, 1, 0),
	}}
	c := buildCFG(proto)
	blk := c.blocks[c.pcToBB[3]]
	if blk.startPC != 3 {
		t.Fatalf("the test's block starts at pc %d, want 3", blk.startPC)
	}
	if len(blk.succs) != 2 {
		t.Errorf("successors %v, want the blocks at pc 4 and pc 5", blk.succs)
	}
	// A LOADBOOL with C set skips the test and ends its block.
	proto.Code[2] = insABC(bytecode.LOADBOOL, 1, 0, 1)
	c = buildCFG(proto)
	if blk := c.blocks[c.pcToBB[3]]; blk.startPC != 3 || len(blk.succs) != 2 {
		t.Errorf("after a LOADBOOL with C set: block from pc %d with successors %v, want pc 3 and two", blk.startPC, blk.succs)
	}
}

// TestTranslate_TestOfABooleanLiteral runs the same five instructions with a number at pc 3,
//
//	0: LOADBOOL 1 <literal> 0
//	1: TEST or TESTSET of register 1
//	2: JMP      +1        (to 4)
//	3: LOADK    2 0       (9)
//	4: RETURN   0 1
//
// and reads the registers afterwards. R2 tells which side ran: it keeps its 7 when the test
// takes its JMP and is 9 when it skips it. R0 is the target of the TESTSETs: it gets the
// literal when the test takes its JMP and keeps its 5 otherwise. The frontend only emits
// tests of a literal that take their JMP; the other half is covered here alone.
func TestTranslate_TestOfABooleanLiteral(t *testing.T) {
	num := func(n float64) uint64 { return uint64(value.NumberValue(n)) }
	boolBits := func(b int) uint64 {
		if b != 0 {
			return uint64(value.True)
		}
		return uint64(value.False)
	}
	cases := []struct {
		name    string
		literal int
		test    bytecode.Instruction
		taken   bool
		stores  bool
	}{
		{"false, TEST C=0", 0, insABC(bytecode.TEST, 1, 0, 0), true, false},
		{"true, TEST C=0", 1, insABC(bytecode.TEST, 1, 0, 0), false, false},
		{"false, TEST C=1", 0, insABC(bytecode.TEST, 1, 0, 1), false, false},
		{"true, TEST C=1", 1, insABC(bytecode.TEST, 1, 0, 1), true, false},
		{"false, TESTSET C=0 stores", 0, insABC(bytecode.TESTSET, 0, 1, 0), true, true},
		{"true, TESTSET C=0 skips", 1, insABC(bytecode.TESTSET, 0, 1, 0), false, false},
		{"true, TESTSET C=1 stores", 1, insABC(bytecode.TESTSET, 0, 1, 1), true, true},
		{"false, TESTSET C=1 skips", 0, insABC(bytecode.TESTSET, 0, 1, 1), false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, holder, cleanup := setupTranslator(t)
			defer cleanup()
			proto := &bytecode.Proto{
				Code: []bytecode.Instruction{
					insABC(bytecode.LOADBOOL, 1, tc.literal, 0),
					tc.test,
					insAsBx(bytecode.JMP, 0, 1),
					bytecode.EncodeABx(bytecode.LOADK, 2, 0),
					insABC(bytecode.RETURN, 0, 1, 0),
				},
				MaxStack:     3,
				Consts:       []value.Value{value.NumberValue(9)},
				StringLitIdx: []int32{-1},
			}
			if !c.SupportsAllOpcodes(proto) {
				t.Fatal("the proto should be supported")
			}
			gc, err := c.Compile(proto, nil)
			if err != nil {
				t.Fatalf("Compile: %v", err)
			}
			defer func() { _ = gc.(*p3Code).Dispose() }()
			mem := holder.Memory()
			mem.WriteUint64Le(0, num(5))
			mem.WriteUint64Le(8, num(6))
			mem.WriteUint64Le(16, num(7))
			if status := gc.(*p3Code).Run(make([]uint64, 1), 0); status != 0 {
				t.Fatalf("run status=%d pendingErr=%v", status, gc.(*p3Code).PendingErr())
			}
			r0, _ := mem.ReadUint64Le(0)
			r1, _ := mem.ReadUint64Le(8)
			r2, _ := mem.ReadUint64Le(16)
			if r1 != boolBits(tc.literal) {
				t.Errorf("R1 = %#x, want the literal %#x", r1, boolBits(tc.literal))
			}
			wantR2 := num(9)
			if tc.taken {
				wantR2 = num(7)
			}
			if r2 != wantR2 {
				t.Errorf("R2 = %#x, want %#x (the test takes its JMP: %v)", r2, wantR2, tc.taken)
			}
			wantR0 := num(5)
			if tc.stores {
				wantR0 = boolBits(tc.literal)
			}
			if r0 != wantR0 {
				t.Errorf("R0 = %#x, want %#x (the TESTSET stores: %v)", r0, wantR0, tc.stores)
			}
		})
	}
}
