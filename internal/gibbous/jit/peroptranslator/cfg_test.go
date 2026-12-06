//go:build wangshu_p4

package peroptranslator

import (
	"testing"

	"github.com/Liam0205/wangshu/internal/bytecode"
)

// TestPJ10Native_CFG_LinearReturn: a Proto with LOADK + RETURN is a single
// BB. reachableBlocks returns just the entry.
func TestPJ10Native_CFG_LinearReturn(t *testing.T) {
	proto := &bytecode.Proto{
		Code: []bytecode.Instruction{
			bytecode.EncodeABx(bytecode.LOADK, 0, 0),
			bytecode.EncodeABC(bytecode.RETURN, 0, 2, 0),
		},
		MaxStack: 2,
	}
	c := buildCFG(proto)
	if len(c.blocks) != 1 {
		t.Fatalf("want 1 BB, got %d", len(c.blocks))
	}
	reach := c.reachableBlocks()
	if len(reach) != 1 || !reach[c.entry] {
		t.Fatalf("reachable = %v, want just entry (%d)", reach, c.entry)
	}
	if !c.isReducible() {
		t.Fatal("linear CFG must be reducible")
	}
}

// TestPJ10Native_CFG_IfElse: `if x then y=1 else y=2 end` — TEST + JMP +
// diamond. Two-BB diamond after the test.
func TestPJ10Native_CFG_IfElse(t *testing.T) {
	// Bytecode fragment:
	//   0: TEST     A=0 C=0    ; if R(0) then pc++ (falsy branch)
	//   1: JMP      sBx=2       ; skip truthy branch → pc=4
	//   2: LOADK    A=1 Bx=0    ; truthy: R(1) = 1
	//   3: JMP      sBx=1       ; skip else → pc=5
	//   4: LOADK    A=1 Bx=1    ; else: R(1) = 2
	//   5: RETURN   A=1 B=2 C=0 ; return R(1)
	proto := &bytecode.Proto{
		Code: []bytecode.Instruction{
			bytecode.EncodeABC(bytecode.TEST, 0, 0, 0),
			bytecode.EncodeAsBx(bytecode.JMP, 0, 2),
			bytecode.EncodeABx(bytecode.LOADK, 1, 0),
			bytecode.EncodeAsBx(bytecode.JMP, 0, 1),
			bytecode.EncodeABx(bytecode.LOADK, 1, 1),
			bytecode.EncodeABC(bytecode.RETURN, 1, 2, 0),
		},
		MaxStack: 2,
	}
	c := buildCFG(proto)
	if len(c.blocks) < 4 {
		t.Fatalf("want at least 4 BBs (test, then, else, ret), got %d", len(c.blocks))
	}
	reach := c.reachableBlocks()
	if len(reach) < 4 {
		t.Fatalf("want at least 4 reachable BBs, got %d: %v", len(reach), reach)
	}
	if !c.isReducible() {
		t.Fatal("if/else CFG must be reducible")
	}
}

// TestPJ10Native_CodeBuf_LabelResolve: bind BB0 at offset 0, emit a
// 5-byte JMP with rel32 fixup targeting BB1, bind BB1 at offset 5. After
// resolve, the rel32 must be 0 (BB1 is right after the JMP).
func TestPJ10Native_CodeBuf_LabelResolve(t *testing.T) {
	buf := newCodeBuf(2)
	if err := buf.bindLabel(0); err != nil {
		t.Fatalf("bind BB0: %v", err)
	}
	// Emit `jmp rel32` = 5 bytes (0xe9 + 4-byte disp).
	jmpStart := buf.pos()
	buf.emit([]byte{0xe9, 0, 0, 0, 0})
	buf.addFixup(jmpStart+1, buf.pos(), 1)
	if err := buf.bindLabel(1); err != nil {
		t.Fatalf("bind BB1: %v", err)
	}
	if err := buf.resolveLabels(); err != nil {
		t.Fatalf("resolveLabels: %v", err)
	}
	// rel32 payload at bytes[jmpStart+1..jmpStart+5] should be 0.
	for i := int32(1); i <= 4; i++ {
		if buf.bytes[jmpStart+i] != 0 {
			t.Errorf("rel32 byte %d = %x, want 0", i, buf.bytes[jmpStart+i])
		}
	}
}

// TestPJ10Native_CodeBuf_BackwardJump: bind BB0 at 0, skip 5 bytes for a
// dummy instruction, bind BB1 at 5, emit a jmp back to BB0 at offset 5.
// The jmp instruction is 5 bytes so its end is at offset 10.
// After resolve, the rel32 must be bb0_offset - jmp_end = 0 - 10 = -10.
func TestPJ10Native_CodeBuf_BackwardJump(t *testing.T) {
	buf := newCodeBuf(2)
	buf.bindLabel(0)
	buf.emit([]byte{0x90, 0x90, 0x90, 0x90, 0x90}) // 5 nops
	buf.bindLabel(1)
	jmpStart := buf.pos()
	buf.emit([]byte{0xe9, 0, 0, 0, 0})
	buf.addFixup(jmpStart+1, buf.pos(), 0)
	if err := buf.resolveLabels(); err != nil {
		t.Fatalf("resolveLabels: %v", err)
	}
	got := int32(buf.bytes[jmpStart+1]) |
		int32(buf.bytes[jmpStart+2])<<8 |
		int32(buf.bytes[jmpStart+3])<<16 |
		int32(buf.bytes[jmpStart+4])<<24
	if got != -10 {
		t.Errorf("rel32 = %d, want -10", got)
	}
}

// TestPJ10Native_CFG_LoadBoolPastItsTest: a LOADBOOL followed by a TEST or a
// TESTSET of the register it loaded has one live successor, the side the test
// takes, and the other side is not reachable through it. A test of another
// register, or one a jump reaches with another value, is left alone.
func TestPJ10Native_CFG_LoadBoolPastItsTest(t *testing.T) {
	// The code after the LOADBOOL at pc 0 is the same in every case:
	//   1: <test>            ; the instruction under test
	//   2: JMP      sBx=1    ; → pc 4
	//   3: LOADK    A=2 Bx=0
	//   4: RETURN   A=2 B=2
	// so the test "runs its JMP" when the continuation is 2 and "skips it"
	// when it is 3.
	for _, c := range []struct {
		name     string
		loadB    int // the value LOADBOOL loads into R(1)
		test     bytecode.Instruction
		wantNext int32
		wantSet  int
	}{
		{"false, TEST C=0 (if false then)", 0, bytecode.EncodeABC(bytecode.TEST, 1, 0, 0), 2, -1},
		{"true, TEST C=0", 1, bytecode.EncodeABC(bytecode.TEST, 1, 0, 0), 3, -1},
		{"false, TEST C=1", 0, bytecode.EncodeABC(bytecode.TEST, 1, 0, 1), 3, -1},
		{"true, TEST C=1 (true or x as a condition)", 1, bytecode.EncodeABC(bytecode.TEST, 1, 0, 1), 2, -1},
		{"false, TESTSET C=0 stores", 0, bytecode.EncodeABC(bytecode.TESTSET, 0, 1, 0), 2, 0},
		{"true, TESTSET C=0 skips", 1, bytecode.EncodeABC(bytecode.TESTSET, 0, 1, 0), 3, -1},
		{"true, TESTSET C=1 stores", 1, bytecode.EncodeABC(bytecode.TESTSET, 0, 1, 1), 2, 0},
		{"false, TESTSET C=1 skips", 0, bytecode.EncodeABC(bytecode.TESTSET, 0, 1, 1), 3, -1},
		{"TEST of another register", 0, bytecode.EncodeABC(bytecode.TEST, 2, 0, 0), 1, -1},
		{"TESTSET from another register", 0, bytecode.EncodeABC(bytecode.TESTSET, 1, 2, 0), 1, -1},
		{"no test at all", 0, bytecode.EncodeABx(bytecode.LOADK, 2, 0), 1, -1},
	} {
		t.Run(c.name, func(t *testing.T) {
			proto := &bytecode.Proto{
				Code: []bytecode.Instruction{
					bytecode.EncodeABC(bytecode.LOADBOOL, 1, c.loadB, 0),
					c.test,
					bytecode.EncodeAsBx(bytecode.JMP, 0, 1),
					bytecode.EncodeABx(bytecode.LOADK, 2, 0),
					bytecode.EncodeABC(bytecode.RETURN, 2, 2, 0),
				},
				MaxStack: 3,
			}
			next, set := loadBoolContinuation(proto.Code, 0)
			if next != c.wantNext || set != c.wantSet {
				t.Errorf("loadBoolContinuation = pc %d, store to %d; want pc %d, store to %d", next, set, c.wantNext, c.wantSet)
			}
			g := buildCFG(proto)
			entry := g.blocks[g.entry]
			if len(entry.succs) != 1 || g.blocks[entry.succs[0]].startPC != c.wantNext {
				t.Fatalf("the LOADBOOL block has successors %v, want the one block that starts at pc %d", entry.succs, c.wantNext)
			}
			reach := g.reachableBlocks()
			// Past its test, the LOADBOOL reaches the JMP or the LOADK and not the
			// other. The instruction at pc 1 is reached only when it was left alone,
			// and then the LOADK is reached only if that instruction is a test.
			op := bytecode.Op(c.test)
			leftAlone := c.wantNext == 1
			isTest := op == bytecode.TEST || op == bytecode.TESTSET
			for pc, want := range map[int32]bool{1: leftAlone, 2: c.wantNext != 3, 3: c.wantNext == 3 || (leftAlone && isTest)} {
				if got := reach[g.pcToBB[pc]]; got != want {
					t.Errorf("the block at pc %d: reachable %v, want %v", pc, got, want)
				}
			}
		})
	}

	t.Run("C set", func(t *testing.T) {
		// LOADBOOL with C skips one instruction; the test it lands on is at pc 2.
		code := []bytecode.Instruction{
			bytecode.EncodeABC(bytecode.LOADBOOL, 1, 1, 1),
			bytecode.EncodeABC(bytecode.LOADBOOL, 1, 0, 0),
			bytecode.EncodeABC(bytecode.TEST, 1, 0, 0),
			bytecode.EncodeAsBx(bytecode.JMP, 0, 1),
			bytecode.EncodeABx(bytecode.LOADK, 2, 0),
			bytecode.EncodeABC(bytecode.RETURN, 2, 2, 0),
		}
		if next, set := loadBoolContinuation(code, 0); next != 4 || set != -1 {
			t.Errorf("from pc 0: pc %d, store to %d; want pc 4, no store", next, set)
		}
		if next, set := loadBoolContinuation(code, 1); next != 3 || set != -1 {
			t.Errorf("from pc 1: pc %d, store to %d; want pc 3, no store", next, set)
		}
	})

	t.Run("at the end of the code", func(t *testing.T) {
		code := []bytecode.Instruction{
			bytecode.EncodeABC(bytecode.LOADBOOL, 0, 0, 0),
			bytecode.EncodeABC(bytecode.RETURN, 0, 2, 0),
		}
		if next, set := loadBoolContinuation(code, 0); next != 1 || set != -1 {
			t.Errorf("pc %d, store to %d; want pc 1, no store", next, set)
		}
	})
}

// TestPJ10Native_CFG_PlainEdgesReachTheTestAndBothSides: the blocks counted
// for a function's size. A comparison stored in a register and tested next is
// LT, JMP, LOADBOOL, LOADBOOL, TEST, JMP: both LOADBOOLs go past the TEST, so
// reachableBlocks leaves the TEST out, and reachableBlocksByPlainEdges has it.
// After a literal the side the test never takes is left out as well, and the
// plain edges reach that too. Without a LOADBOOL the two sets are the same.
func TestPJ10Native_CFG_PlainEdgesReachTheTestAndBothSides(t *testing.T) {
	for _, c := range []struct {
		name           string
		code           []bytecode.Instruction
		reached, sized int
	}{
		// `local x = a < b  if x then c = c + 1 end  return c`
		{"a comparison that is tested", []bytecode.Instruction{
			bytecode.EncodeABC(bytecode.LT, 1, 0, 1),
			bytecode.EncodeAsBx(bytecode.JMP, 0, 1),
			bytecode.EncodeABC(bytecode.LOADBOOL, 3, 0, 1),
			bytecode.EncodeABC(bytecode.LOADBOOL, 3, 1, 0),
			bytecode.EncodeABC(bytecode.TEST, 3, 0, 0),
			bytecode.EncodeAsBx(bytecode.JMP, 0, 1),
			bytecode.EncodeABC(bytecode.ADD, 2, 2, 256),
			bytecode.EncodeABC(bytecode.RETURN, 2, 2, 0),
		}, 7, 8},
		// `local x = false  if x then c = c + 1 end  return c`
		{"a literal that is tested", []bytecode.Instruction{
			bytecode.EncodeABC(bytecode.LOADBOOL, 3, 0, 0),
			bytecode.EncodeABC(bytecode.TEST, 3, 0, 0),
			bytecode.EncodeAsBx(bytecode.JMP, 0, 1),
			bytecode.EncodeABC(bytecode.ADD, 2, 2, 256),
			bytecode.EncodeABC(bytecode.RETURN, 2, 2, 0),
		}, 3, 5},
		// The plain edge of a LOADBOOL with C set is the one over the next
		// instruction: the RETURN it skips is not counted.
		{"a LOADBOOL that skips an instruction on its way to the test", []bytecode.Instruction{
			bytecode.EncodeABC(bytecode.LOADBOOL, 3, 1, 1),
			bytecode.EncodeABC(bytecode.RETURN, 2, 2, 0),
			bytecode.EncodeABC(bytecode.TEST, 3, 0, 0),
			bytecode.EncodeAsBx(bytecode.JMP, 0, 1),
			bytecode.EncodeABC(bytecode.ADD, 2, 2, 256),
			bytecode.EncodeABC(bytecode.RETURN, 2, 2, 0),
		}, 3, 5},
		{"no LOADBOOL", []bytecode.Instruction{
			bytecode.EncodeABC(bytecode.TEST, 0, 0, 0),
			bytecode.EncodeAsBx(bytecode.JMP, 0, 1),
			bytecode.EncodeABC(bytecode.ADD, 2, 2, 256),
			bytecode.EncodeABC(bytecode.RETURN, 2, 2, 0),
		}, 4, 4},
		// Only a LOADBOOL has a plain edge: what a JMP goes over stays out.
		{"an instruction a JMP goes over", []bytecode.Instruction{
			bytecode.EncodeAsBx(bytecode.JMP, 0, 1),
			bytecode.EncodeABC(bytecode.ADD, 2, 2, 256),
			bytecode.EncodeABC(bytecode.RETURN, 2, 2, 0),
		}, 2, 2},
	} {
		g := buildCFG(&bytecode.Proto{Code: c.code, MaxStack: 4})
		reach, plain := g.reachableBlocks(), g.reachableBlocksByPlainEdges()
		reached, sized := 0, 0
		for id, bb := range g.blocks {
			if reach[id] && !plain[id] {
				t.Errorf("%s: the block at pc %d is reachable and not reached by the plain edges", c.name, bb.startPC)
			}
			if reach[id] {
				reached += int(bb.endPC - bb.startPC)
			}
			if plain[id] {
				sized += int(bb.endPC - bb.startPC)
			}
		}
		if reached != c.reached || sized != c.sized {
			t.Errorf("%s: %d instructions reachable, %d by plain edges; want %d and %d", c.name, reached, sized, c.reached, c.sized)
		}
	}
}
