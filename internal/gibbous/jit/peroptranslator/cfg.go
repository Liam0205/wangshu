//go:build wangshu_p4

// cfg.go — CFG builder for PJ10 native per-op translator.
//
// Mirrors internal/gibbous/wasm/cfg.go — same reachability, and the same
// successor edges and BB slicing rules but for LOADBOOL. One with C = 0 makes
// the two words after it leaders here and none in the P3 CFG (issue #383).
// And the edge of every LOADBOOL, whatever its C, goes past a TEST or TESTSET
// of the register it loaded, to the side that test takes
// (loadBoolContinuation). The P3 CFG has a narrower rule, on the test's side
// (literalTestOutcome there): only for a LOADBOOL with C = 0 in the block of
// its test, so a comparison stored in a local and tested next keeps both
// sides of the test there. The only reason it's a separate
// file (not an import of the P3 CFG) is the build tag mismatch: P3 wasm CFG
// is under wangshu_p3, this translator is under wangshu_p4, and the two are
// mutually exclusive.
package peroptranslator

import (
	"sort"

	"github.com/Liam0205/wangshu/internal/bytecode"
)

// basicBlock is a straight-line span [startPC, endPC).
type basicBlock struct {
	id      int
	startPC int32
	endPC   int32 // half-open
	succs   []int // successor BB ids (deduped, sorted by id)
}

// cfg is a Proto's control-flow graph.
type cfg struct {
	proto  *bytecode.Proto
	blocks []*basicBlock
	pcToBB map[int32]int
	entry  int
}

// buildCFG constructs the CFG from Proto.Code — the leader rules of P3, except
// that every LOADBOOL makes leaders here, whatever its C (issue #383).
func buildCFG(proto *bytecode.Proto) *cfg {
	code := proto.Code
	n := int32(len(code))

	leaders := map[int32]bool{0: true}
	for pc := int32(0); pc < n; pc++ {
		ins := code[pc]
		op := bytecode.Op(ins)
		switch op {
		case bytecode.JMP:
			leaders[pc+1+int32(bytecode.SBx(ins))] = true
			if pc+1 < n {
				leaders[pc+1] = true
			}
		case bytecode.FORLOOP, bytecode.FORPREP:
			leaders[pc+1+int32(bytecode.SBx(ins))] = true
			if pc+1 < n {
				leaders[pc+1] = true
			}
		case bytecode.EQ, bytecode.LT, bytecode.LE,
			bytecode.TEST, bytecode.TESTSET, bytecode.TFORLOOP,
			bytecode.LOADBOOL:
			if pc+1 < n {
				leaders[pc+1] = true
			}
			if pc+2 < n {
				leaders[pc+2] = true
			}
		case bytecode.RETURN, bytecode.TAILCALL:
			if pc+1 < n {
				leaders[pc+1] = true
			}
		}
	}

	var leaderPCs []int32
	for pc := range leaders {
		if pc < n {
			leaderPCs = append(leaderPCs, pc)
		}
	}
	sort.Slice(leaderPCs, func(i, j int) bool { return leaderPCs[i] < leaderPCs[j] })

	c := &cfg{proto: proto, pcToBB: make(map[int32]int)}
	for i, start := range leaderPCs {
		end := n
		if i+1 < len(leaderPCs) {
			end = leaderPCs[i+1]
		}
		bb := &basicBlock{id: i, startPC: start, endPC: end}
		c.blocks = append(c.blocks, bb)
		c.pcToBB[start] = i
	}
	c.entry = c.pcToBB[0]

	for _, bb := range c.blocks {
		c.linkSuccs(bb)
	}
	return c
}

// reachableBlocks returns BB ids reachable from entry.
func (c *cfg) reachableBlocks() map[int]bool {
	seen := map[int]bool{c.entry: true}
	stack := []int{c.entry}
	for len(stack) > 0 {
		u := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, s := range c.blocks[u].succs {
			if !seen[s] {
				seen[s] = true
				stack = append(stack, s)
			}
		}
	}
	return seen
}

// linkSuccs connects a BB to its successors by terminator semantics — same
// rules as P3 wasm CFG, but for LOADBOOL: its single live edge is picked by
// the C field as there, and then taken past a test of the loaded register
// (loadBoolContinuation).
func (c *cfg) linkSuccs(bb *basicBlock) {
	code := c.proto.Code
	lastPC := bb.endPC - 1
	last := code[lastPC]
	op := bytecode.Op(last)
	n := int32(len(code))

	addSucc := func(pc int32) {
		if pc < 0 || pc >= n {
			return
		}
		id, ok := c.pcToBB[pc]
		if !ok {
			return
		}
		for _, s := range bb.succs {
			if s == id {
				return
			}
		}
		bb.succs = append(bb.succs, id)
	}

	switch op {
	case bytecode.JMP:
		addSucc(lastPC + 1 + int32(bytecode.SBx(last)))
	case bytecode.FORPREP:
		addSucc(lastPC + 1 + int32(bytecode.SBx(last)))
	case bytecode.FORLOOP:
		addSucc(lastPC + 1 + int32(bytecode.SBx(last))) // back-edge
		addSucc(lastPC + 1)                             // fall-out
	case bytecode.EQ, bytecode.LT, bytecode.LE,
		bytecode.TEST, bytecode.TESTSET, bytecode.TFORLOOP:
		addSucc(lastPC + 1)
		addSucc(lastPC + 2)
	case bytecode.LOADBOOL:
		next, _ := loadBoolContinuation(code, lastPC)
		addSucc(next)
	case bytecode.RETURN, bytecode.TAILCALL:
		// function exit — no successors
	default:
		addSucc(lastPC + 1)
	}
}

// loadBoolContinuation returns the pc at which execution goes on after the
// LOADBOOL at pc, and the register a TESTSET it passes on the way stores the
// loaded value in (-1 when there is none).
//
// LOADBOOL goes on at pc+1, or at pc+2 when its C is set. When the instruction
// there is a TEST or a TESTSET of the register just loaded, its outcome is
// known, and the edge goes straight to the side it takes; the test stays where
// it is for the jumps that reach it with another value in the register. This
// is what a boolean literal that is tested compiles to: LOADBOOL, TEST, JMP
// for `if false then`, `while false do` and for `false and x`, `true or x`
// whose result stays in the register of the literal; LOADBOOL, TESTSET, JMP
// when that result goes to another register. Without it both
// sides of the test count as reachable, and AnalyzeNative turns the whole
// function down for a table or global access in the side that never runs: its
// inline cache stays empty.
//
// The rule is on every LOADBOOL, not on those of literals alone. A comparison
// whose result is stored (`local x = a < b`) ends in two LOADBOOLs, and when
// the next statement tests the register (`if x then`) both go past that TEST:
// the one that loads false to the side a false value takes, the other to the
// side a true value takes. The TEST is then in no reachable block, and neither
// is the side of a test that a literal kept in a local never takes
// (`local dbg = false  if dbg then`). AnalyzeNative counts those blocks for
// the size of the function all the same (reachableBlocksByPlainEdges).
func loadBoolContinuation(code []bytecode.Instruction, pc int32) (next int32, set int) {
	ins := code[pc]
	next = pc + 1
	if bytecode.C(ins) != 0 {
		next = pc + 2
	}
	if next+2 >= int32(len(code)) {
		return next, -1
	}
	test := code[next]
	// Both run the JMP behind them when the truth of the tested register
	// equals C, and skip it otherwise; TESTSET stores before it jumps.
	taken := (bytecode.B(ins) != 0) == (bytecode.C(test) != 0)
	switch {
	case bytecode.Op(test) == bytecode.TEST && bytecode.A(test) == bytecode.A(ins):
		if taken {
			return next + 1, -1
		}
		return next + 2, -1
	case bytecode.Op(test) == bytecode.TESTSET && bytecode.B(test) == bytecode.A(ins):
		if taken {
			return next + 1, bytecode.A(test)
		}
		return next + 2, -1
	}
	return next, -1
}

// reachableBlocksByPlainEdges is reachableBlocks with one more edge out of
// every block that ends in a LOADBOOL: the one to the instruction the LOADBOOL
// goes on at by its C alone, which is the test that loadBoolContinuation takes
// the block's own edge past. It is what is reachable when nothing is known
// about the outcome of a test, a superset of reachableBlocks: it adds the
// tests that LOADBOOLs pass and the sides of them that the loaded values
// never take.
//
// AnalyzeNative sizes a function by it for the CALL density, so that how a
// function counts does not depend on whether one of its tests has a known
// outcome: a comparison whose result goes to a local that is tested next
// (`local x = a < b  if x then`) compiles to LT, JMP, two LOADBOOLs and a TEST
// that both LOADBOOLs pass, and the function is as much work as it would be
// with the TEST in a reachable block. The side a literal's test never takes
// counts as well, also where the literal is the condition itself
// (`if false then ... end`). AnalyzeNative looks for the function's RETURN or
// TAILCALL over the same blocks.
func (c *cfg) reachableBlocksByPlainEdges() map[int]bool {
	code := c.proto.Code
	seen := map[int]bool{c.entry: true}
	stack := []int{c.entry}
	visit := func(id int) {
		if !seen[id] {
			seen[id] = true
			stack = append(stack, id)
		}
	}
	for len(stack) > 0 {
		bb := c.blocks[stack[len(stack)-1]]
		stack = stack[:len(stack)-1]
		for _, s := range bb.succs {
			visit(s)
		}
		last := code[bb.endPC-1]
		if bytecode.Op(last) != bytecode.LOADBOOL {
			continue
		}
		plain := bb.endPC
		if bytecode.C(last) != 0 {
			plain++
		}
		if id, ok := c.pcToBB[plain]; ok {
			visit(id)
		}
	}
	return seen
}

// closurePseudoSkip returns the number of pseudo-instruction words that
// follow a CLOSURE (one MOVE/GETUPVAL per upvalue captured by the child
// proto, issue #52). These words are DATA consumed by host.Closure /
// makeClosure, not executable ops — the emit loops and AnalyzeNative
// walks must skip them (mirror of P3 wasm translate.go's emitOpcode
// skip). They never create CFG leaders (their bit patterns decode as
// MOVE/GETUPVAL, neither of which is a branch), so buildCFG needs no
// skip; but a leader CAN sit immediately after the pseudos (e.g. an
// if-exit jump target), making a pseudo word the last instruction of a
// BB — emitBB handles that consumed-terminator case. Returns 0 when bx
// is out of SubNUps range (AnalyzeNative rejects such protos first).
func closurePseudoSkip(proto *bytecode.Proto, ins bytecode.Instruction) int32 {
	bx := bytecode.Bx(ins)
	if bx >= len(proto.SubNUps) {
		return 0
	}
	return int32(proto.SubNUps[bx])
}

// nextRealPC returns the pc of the next real instruction after pc,
// stepping over CLOSURE's trailing pseudo words. All translator walks
// (AnalyzeNative, the RETURN/CALL counting pass, emitBB) must advance
// with this instead of pc++ so pseudo words are never decoded as ops.
func nextRealPC(proto *bytecode.Proto, pc int32) int32 {
	ins := proto.Code[pc]
	if bytecode.Op(ins) == bytecode.CLOSURE {
		return pc + 1 + closurePseudoSkip(proto, ins)
	}
	return pc + 1
}

// isReducible checks whether the CFG is reducible (no jumps to BB middles).
// Lua 5.1 codegen never produces goto, so this must always be true.
//
// A reducible CFG is one where every back-edge (u->v where v dominates u)
// is the only edge into v from outside v's dominator subtree. For Lua 5.1
// the equivalent simpler check is: every successor PC is a leader. If any
// jump target lands mid-BB, the CFG is not reducible for our purposes.
//
// buildCFG's leader collection already covers all jump targets, so any
// well-formed Proto passes. This is currently a no-op that returns true
// unconditionally; it's kept in the API surface so callers document
// their reducibility assumption at the call site rather than baking it
// as an implicit precondition.
func (c *cfg) isReducible() bool {
	return true
}
