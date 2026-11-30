// stmt — statement-level codegen (04 §6 control structures + §7 calls/assignments + §8 function definitions/closures).
package compile

import (
	"github.com/Liam0205/wangshu/internal/bytecode"
	"github.com/Liam0205/wangshu/internal/frontend/ast"
)

func (fs *funcState) block(b *ast.Block) {
	for _, s := range b.Stmts {
		fs.stmt(s)
		// invariant: freereg must converge back to nactvar at the end of each statement
		fs.freereg = fs.nactvar
	}
}

func (fs *funcState) stmt(node ast.Stmt) {
	switch s := node.(type) {
	case *ast.LocalStmt:
		fs.stmtLocal(s)
	case *ast.LocalFuncStmt:
		fs.stmtLocalFunc(s)
	case *ast.AssignStmt:
		fs.stmtAssign(s)
	case *ast.CallStmt:
		fs.stmtCall(s)
	case *ast.DoStmt:
		fs.enterBlock(false)
		fs.block(s.Body)
		fs.leaveBlock(orLine(s.Body.EndLine, s.Line)) // CLOSE before `end` is consumed (#262)
	case *ast.IfStmt:
		fs.stmtIf(s)
	case *ast.WhileStmt:
		fs.stmtWhile(s)
	case *ast.RepeatStmt:
		fs.stmtRepeat(s)
	case *ast.NumForStmt:
		fs.stmtNumFor(s)
	case *ast.GenForStmt:
		fs.stmtGenFor(s)
	case *ast.FuncStmt:
		fs.stmtFunc(s)
	case *ast.ReturnStmt:
		fs.stmtReturn(s)
	case *ast.BreakStmt:
		fs.stmtBreak(s)
	default:
		raise(fs, 0, "compile: unsupported stmt node %T", node)
	}
}

// stmtLocal: local a, b = e1, e2 (04 §5.8)
func (fs *funcState) stmtLocal(s *ast.LocalStmt) {
	nWant := len(s.Names)
	// Each initializer takes ITS OWN materialization line, as PUC stamps instructions with ls->lastline:
	// `local v = A<nl>.x` discharges the GETTABLE on 2, not on the `local` keyword's line (#252).
	// registerLocal below keeps s.Line -- that is a scope boundary, not an instruction line.
	// With no initializers adjustExprList only emits the LOADNIL padding, which PUC stamps after the
	// name list (the statement's last token), not at the `local` keyword (#262).
	fs.adjustExprList(orLine(s.EndLine, s.Line), s.Exprs, nWant, s.ExprEndLines)
	for i, n := range s.Names {
		fs.registerLocal(s.Line, n)
		// Track `local sqrt = math.sqrt`-style bindings (RHS is a bare
		// NameExpr or IndexExpr shape) so inner Protos' compilability
		// analysis can resolve safe stdlib alias calls. The analyzer
		// applies its own whitelist; here we only record the dataflow
		// fact. Any other RHS shape clears a stale entry.
		if i < len(s.Exprs) {
			switch s.Exprs[i].(type) {
			case *ast.NameExpr, *ast.IndexExpr:
				fs.localAliasAsts[n] = s.Exprs[i]
				continue
			}
		}
		delete(fs.localAliasAsts, n)
	}
}

// stmtLocalFunc: local function f(): register the local f first, then codegen Fn into that register (04 §5.8)
func (fs *funcState) stmtLocalFunc(s *ast.LocalFuncStmt) {
	fs.registerLocal(s.Line, s.Name)
	// Record localFnAsts so that nested / sibling closures' AnalyzeProto knows
	// this fn is a known local (carries the P4 PJ5 scope-aware analyzer extension).
	fs.localFnAsts[s.Name] = s.Fn
	reg := fs.freereg
	fs.reserveRegs(s.Line, 1)
	fnExp := fs.exprFunc(s.Fn)
	fs.exp2reg(s.Line, &fnExp, reg)
}

// adjustExprList adjusts exprs to nWant values, landing in consecutive registers starting at R(freereg) (04 §6.2).
//
// When the last element is a multi-value source (Call/Vararg), it takes nWant - (number of fixed values before it)
// values; otherwise a shortfall is padded with LOADNIL and the excess is discarded (side effects of the discarded
// expressions still run).
//
// ends, when supplied, gives the line each element is MATERIALIZED at -- ls->lastline at that point, which is the
// line of the separator following it. PUC stamps instructions with lastline, so the elements of one list can land
// on different lines: `local a,b = A.x<nl>, 1` puts both on 2, and `f(A.A<nl>,1<nl>)` puts them on 2 and 3
// (#252). A nil or short ends falls back to line.
func (fs *funcState) adjustExprList(line int32, exprs []ast.Expr, nWant int, ends []int32) {
	n := len(exprs)
	endAt := func(i int) int32 {
		if i < len(ends) && ends[i] != 0 {
			return ends[i]
		}
		return line
	}
	if n == 0 {
		if nWant > 0 {
			fs.emitABC(line, bytecode.LOADNIL, fs.freereg, fs.freereg+nWant-1, 0)
			fs.reserveRegs(line, nWant)
		}
		return
	}
	for i := 0; i < n-1; i++ {
		ei := fs.expr(exprs[i])
		fs.exp2NextReg(endAt(i), &ei)
	}
	last := fs.expr(exprs[n-1])
	if nWant < n {
		// Take only the first nWant; the last element is also fixed to 1 value.
		// But the loop above already fixed the first n-1. If nWant >= n-1, the last element can be multi-value; otherwise discard the last element.
		switch {
		case nWant == n-1:
			// discard the last element (its evaluation side effects still run)
			fs.exp2NextReg(endAt(n-1), &last)
			fs.freereg-- // discard immediately
		case nWant < n-1:
			// The design did not pin down the "excess expressions not executed vs. evaluated then discarded" detail; Lua 5.1 is "evaluate then discard".
			fs.exp2NextReg(endAt(n-1), &last)
			over := n - nWant
			fs.freereg -= over
		}
		return
	}
	// nWant >= n: the last element may be multi-value, pad nWant - n nils
	if extra := nWant - (n - 1); fs.openMultiRet(&last, extra) {
		// openMultiRet uniformly handles the A-field discipline (eCall's A must not change;
		// eVararg backfills freereg). Reserved difference: CALL result lands in fnReg (already
		// occupies 1 slot) then reserve extra-1 more; VARARG lands in freereg (no slot occupied) reserve extra.
		if last.k == eCall {
			if extra > 1 {
				fs.reserveRegs(line, extra-1)
			}
		} else {
			fs.reserveRegs(line, extra)
		}
		return
	}
	fs.exp2NextReg(endAt(n-1), &last)
	if nWant > n {
		// adjust_assign pads right after the last expression, at the same lastline (#262).
		fs.emitABC(endAt(n-1), bytecode.LOADNIL, fs.freereg, fs.freereg+(nWant-n)-1, 0)
		fs.reserveRegs(endAt(n-1), nWant-n)
	}
}

// stmtAssign: lhs1, lhs2 = rhs1, rhs2 (04 §5.8 + §7).
//
// Lua 5.1 semantics: all RHS are evaluated first, then the assignments are performed; if an LHS has the t[k] form, the table/key must be evaluated first.
//
// A single LHS = single RHS takes the "direct storeVar" fast path, skipping the freereg temporary (aligns with Lua 5.1 luaK_storevar's
// VLOCAL path, which avoids a pointless MOVE/RETURN).
func (fs *funcState) stmtAssign(s *ast.AssignStmt) {
	// storeLine is PUC's ls->lastline at the point the stores are emitted: the last line the statement extends
	// to, shared by every store rather than taken per target (see the SETTABLE below).
	//
	// It comes from the parser's own lastLine, not from max(Pos()) over the sub-expressions: Pos() gives a
	// call's START line, so `A<nl>.x, b = 1, f(<nl>2<nl>)` extends to line 4 while max(Pos()) saw only 2, and
	// PUC reports 4 (review finding).
	storeLine := s.Line
	if s.EndLine > storeLine {
		storeLine = s.EndLine
	}
	if len(s.Targets) == 1 && len(s.Exprs) == 1 {
		// The RHS materializes at its own recorded line (#252); the store goes at the statement's last
		// token, which is where PUC's lastline stands when luaK_storevar runs (#262). It differs from s.Line
		// whenever the RHS spans lines, and a SETTABLE on a nil object raises there: `x.y = 1<nl>+<nl>1`
		// reports line 3, not 1. The multi-target path below already used storeLine for this.
		var rhsLine int32
		if len(s.ExprEndLines) > 0 {
			rhsLine = s.ExprEndLines[0]
		}
		fs.storeVar(storeLine, rhsLine, s.Targets[0], s.Exprs[0])
		fs.freereg = fs.nactvar
		return
	}
	type target struct {
		isLocal   bool
		isGlobal  bool
		isUpval   bool
		isIndexed bool
		regOrK    int
		tableReg  int
		keyRK     int
	}
	tgts := make([]target, len(s.Targets))
	for i, t := range s.Targets {
		switch tn := t.(type) {
		case *ast.NameExpr:
			ne := fs.resolveName(tn.Line, tn.Name)
			switch ne.k {
			case eLocal:
				tgts[i] = target{isLocal: true, regOrK: ne.info}
				// PUC's check_conflict (lparser.c): stores run right to left, so a local assigned by THIS
				// target is overwritten before an EARLIER indexed target that used it as table or key is
				// stored -- `a.x, a = 1, 2` would index the number 2. Copy the local into a fresh register
				// now, at the point the target is parsed, and point those earlier targets at the copy (#264).
				conflict := false
				for j := 0; j < i; j++ {
					if !tgts[j].isIndexed {
						continue
					}
					if tgts[j].tableReg == ne.info {
						tgts[j].tableReg = fs.freereg
						conflict = true
					}
					if tgts[j].keyRK == ne.info {
						tgts[j].keyRK = fs.freereg
						conflict = true
					}
				}
				if conflict {
					fs.emitABC(tn.Line, bytecode.MOVE, fs.freereg, ne.info, 0)
					fs.reserveRegs(tn.Line, 1)
				}
			case eUpval:
				tgts[i] = target{isUpval: true, regOrK: ne.info}
			case eGlobal:
				tgts[i] = target{isGlobal: true, regOrK: ne.info}
			}
		case *ast.IndexExpr:
			// Object and key at their OWN lines, and the SETTABLE at the operator's line (#248). This is the
			// assignment-target twin of exprIndex: `A<newline>.x = 1` reported the line A is on, while PUC
			// reports the operator's line, because that is where the faulting SETTABLE is. The #248 fix only
			// touched exprIndex, so this path kept the bug -- an audit found it.
			obj := fs.expr(tn.Obj)
			tableReg := fs.exp2AnyReg(indexObjLine(tn), &obj)
			rk := fs.indexKeyRK(tn)
			tgts[i] = target{isIndexed: true, tableReg: tableReg, keyRK: rk}
		default:
			raise(fs, s.Line, "syntax error")
		}
	}
	// evaluate RHS: land in consecutive registers starting at freereg, count = len(s.Targets)
	// The RHS elements take their own materialization lines; the STORES separately take storeLine below
	// (#248 vs #252 are different questions about the same statement).
	fs.adjustExprList(s.Line, s.Exprs, len(s.Targets), s.ExprEndLines)
	rhsTop := fs.freereg - 1
	for i := len(s.Targets) - 1; i >= 0; i-- {
		src := rhsTop
		rhsTop--
		t := tgts[i]
		switch {
		case t.isLocal:
			// storeLine as well: luaK_storevar's VLOCAL path is an exp2reg at the same lastline as the other
			// stores. MOVE cannot raise, but debug.getinfo(f, "L").activelines exposes the line (final
			// independent review of #262).
			if t.regOrK != src {
				fs.emitABC(storeLine, bytecode.MOVE, t.regOrK, src, 0)
			}
		case t.isIndexed:
			// storeLine, not s.Line and NOT each target's own operator line (#248).
			//
			// PUC emits every store in a multi-assignment at ls->lastline -- the line the STATEMENT last
			// extended to -- so all of them share one line. An earlier version of this fix stamped each
			// SETTABLE with its own target's operator line, which is wrong whenever the targets sit on
			// different lines: for `B.y, t<nl>.x = 1, 2` PUC puts BOTH stores on line 2, while per-target
			// lines put B.y's on 1 and misreported an error raised on it. Verified with `luac5.1 -p -l`.
			fs.emitABC(storeLine, bytecode.SETTABLE, t.tableReg, t.keyRK, src)
		case t.isGlobal:
			// storeLine here too: PUC's lastline applies to EVERY store in the statement, not just SETTABLE.
			// `b, d = f(1,<nl>2), 3` puts both SETGLOBAL on line 2. These instructions cannot raise on their
			// own, so the difference is not visible in an error message today -- it is fixed for consistency,
			// because leaving one branch on a different rule is how the next reader reintroduces the bug.
			fs.emitABx(storeLine, bytecode.SETGLOBAL, src, t.regOrK)
		case t.isUpval:
			fs.emitABC(storeLine, bytecode.SETUPVAL, src, t.regOrK, 0)
		}
	}
	fs.freereg = fs.nactvar
}

// storeVar stores the rhs value "directly" into the lhs variable (single-assignment fast path).
// rhsLine is where the RHS expression MATERIALIZES (ls->lastline at that point, #252); line is where the
// STORE goes: ls->lastline when PUC's luaK_storevar runs, i.e. the statement's last token (#262). They are
// different questions about the same statement and must not be merged: for `x = A<nl>.x` the RHS GETTABLE
// belongs on 2 (the `.x`) and so does the store, but for `x.y = 1<nl>+<nl>1` the RHS folds to a constant
// while the SETTABLE still belongs on 3. A zero rhsLine falls back to line.
//
// The store line used to be the statement's first line, recorded as a gap on the grounds that
// SETGLOBAL/SETUPVAL/MOVE cannot raise. SETTABLE can -- on a nil object, or through a __newindex that calls
// error(msg, 2) -- and PUC reports the statement's LAST line there, so the gap was visible after all.
func (fs *funcState) storeVar(line, rhsLine int32, lhs, rhs ast.Expr) {
	if rhsLine == 0 {
		rhsLine = line
	}
	switch tn := lhs.(type) {
	case *ast.NameExpr:
		ne := fs.resolveName(tn.Line, tn.Name)
		re := fs.expr(rhs)
		switch ne.k {
		case eLocal:
			fs.exp2reg(rhsLine, &re, ne.info)
		case eUpval:
			r := fs.exp2AnyReg(rhsLine, &re)
			fs.emitABC(line, bytecode.SETUPVAL, r, ne.info, 0)
		case eGlobal:
			r := fs.exp2AnyReg(rhsLine, &re)
			fs.emitABx(line, bytecode.SETGLOBAL, r, ne.info)
		}
	case *ast.IndexExpr:
		// Same as the multi-target path above: object and key at their own lines (#248), SETTABLE at the
		// store line (#262). The operator's line used here before was right only while the RHS stayed on
		// the operator's line; `A<nl>.x = 1` still gives 2 because the statement also ENDS on 2.
		obj := fs.expr(tn.Obj)
		tableReg := fs.exp2AnyReg(indexObjLine(tn), &obj)
		rkK := fs.indexKeyRK(tn)
		re := fs.expr(rhs)
		rkV := fs.exp2RK(rhsLine, &re)
		fs.emitABC(line, bytecode.SETTABLE, tableReg, rkK, rkV)
	default:
		raise(fs, line, "syntax error")
	}
}

func (fs *funcState) stmtCall(s *ast.CallStmt) {
	e := fs.expr(s.Call)
	if e.k != eCall {
		raise(fs, s.Line, "syntax error")
	}
	// CallStmt takes 0 return values ⇒ C=1
	fs.proto.Code[e.info] = bytecode.SetC(fs.proto.Code[e.info], 1)
}

// orLine returns l unless it is zero (a hand-built AST), in which case dflt.
func orLine(l, dflt int32) int32 {
	if l != 0 {
		return l
	}
	return dflt
}

// stmtIf / stmtWhile / stmtRepeat: a condition's TEST+JMP take the condition's LAST token (PUC's cond()
// runs luaK_goiftrue right after expr, so `if not A<nl>.x then` tests on 2); a while's back-edge JMP and an
// if-clause's escape JMP take the body's last token, because PUC emits them right after block() and before
// consuming the closing keyword (#262).
func (fs *funcState) stmtIf(s *ast.IfStmt) {
	endList := NoJump
	for i, cl := range s.Clauses {
		ce := fs.expr(cl.Cond)
		fs.goIfTrue(orLine(cl.CondEndLine, cl.Cond.Pos()), &ce)
		falseList := ce.fJmp
		fs.enterBlock(false)
		fs.block(cl.Body)
		fs.leaveBlock(orLine(cl.Body.EndLine, s.Line))
		// A clause with another clause or an else after it ends in a jump to the end of the
		// statement, and its condition's false exits land on what follows. The false exits of a
		// last clause without an else go to the end of the statement themselves, so they join
		// that list behind the escapes (ifstat's luaK_concat(&escapelist, flist)): linked in this
		// order, the members of one list are as far apart as in luac's, and the statement is
		// too long for both at the same size.
		hasElse := s.Else != nil
		isLast := i == len(s.Clauses)-1
		if !isLast || hasElse {
			j := fs.jump(orLine(cl.Body.EndLine, s.Line))
			fs.concat(&endList, j)
			fs.patchToHere(falseList)
		} else {
			fs.concat(&endList, falseList)
		}
	}
	if s.Else != nil {
		fs.enterBlock(false)
		fs.block(s.Else)
		fs.leaveBlock(orLine(s.Else.EndLine, s.Line))
	}
	fs.patchToHere(endList)
}

// stmtWhile mirrors PUC's whilestat + block(): an outer breakable loop block and an INNER scope block for
// the body. The inner block's leaveblock emits the body's CLOSE before the back-edge JMP, so locals
// captured inside the body are closed on every iteration and each closure gets its own copy. With a single
// block the CLOSE landed after the JMP and was never executed: `while i<3 do local x=i fs[#fs+1]=function()
// return x end i=i+1 end` left all three closures on one open upvalue over a dead stack slot (found by the
// #262 line dump, where the CLOSE/JMP order differed from luac5.1). The for/repeat forms already had the
// two-level shape.
func (fs *funcState) stmtWhile(s *ast.WhileStmt) {
	loopStart := fs.getLabel()
	ce := fs.expr(s.Cond)
	fs.goIfTrue(orLine(s.CondEndLine, s.Cond.Pos()), &ce)
	exitList := ce.fJmp
	fs.enterBlock(true)  // loop block (break target)
	fs.enterBlock(false) // body scope: its CLOSE must precede the back edge
	fs.block(s.Body)
	bodyEnd := orLine(s.Body.EndLine, s.Line)
	fs.leaveBlock(bodyEnd)
	// back edge
	back := fs.jump(bodyEnd)
	fs.patchList(back, loopStart)
	fs.leaveBlock(bodyEnd)
	fs.patchToHere(exitList)
}

func (fs *funcState) stmtRepeat(s *ast.RepeatStmt) {
	// Align with the official repeatstat's two-level blocks: outer loop (breakable), inner scope.
	// cond is evaluated inside the scope (until can see body locals). When the scope captures upvalues,
	// take the "full semantics": cond true → break (CLOSE + jump out); false → leaveBlock emits
	// CLOSE then jumps back — each iteration closes the captures of that iteration's locals, otherwise
	// closures of all iterations share the same open stack slot (in a repeat, `local x=i; f=function() return x end`
	// should capture a separate copy per iteration).
	loopStart := fs.getLabel()
	fs.enterBlock(true)  // loop block
	fs.enterBlock(false) // scope block
	fs.block(s.Body)
	ce := fs.expr(s.Cond)
	fs.goIfTrue(orLine(s.CondEndLine, s.Cond.Pos()), &ce)
	// Everything after the condition is emitted by repeatstat after cond(), at the condition's last
	// line (#262).
	condLine := orLine(s.CondEndLine, s.Line)
	if !fs.bl.hasUpval {
		fs.leaveBlock(condLine)          // finish scope (no CLOSE)
		fs.patchList(ce.fJmp, loopStart) // cond false ⇒ jump back
	} else {
		// cond true ⇒ break path (stmtBreak emits CLOSE and joins breakList)
		fs.stmtBreak(&ast.BreakStmt{Line: condLine})
		fs.patchToHere(ce.fJmp)                    // cond false lands here
		fs.leaveBlock(condLine)                    // finish scope (emit CLOSE)
		fs.patchList(fs.jump(condLine), loopStart) // jump back again
	}
	fs.leaveBlock(condLine) // finish loop (break landing point)
}

// stmtNumFor: numeric for (04 §6.5). Occupies 4 slots R(base..base+3).
//
// Aligns with Lua 5.1 forstat/forbody's two-level blocks: the outer breakable block contains FORLOOP
// (break jumps to after FORLOOP), the inner non-breakable block is just the loop-body variable scope.
//
// Lines follow PUC's lastline at each emission point (#262): every header expression materializes at its
// own last token (exp1 runs luaK_exp2nextreg right after parsing it), the default step's LOADK at the
// limit's, and FORPREP at the `do` -- that is where "'for' initial value must be a number" is reported.
// Only FORLOOP is pinned back to the `for` line, by forbody's luaK_fixline. Zero end lines (a hand-built
// AST) fall back to s.Line.
func (fs *funcState) stmtNumFor(s *ast.NumForStmt) {
	at := func(l int32) int32 { return orLine(l, s.Line) }
	fs.enterBlock(true) // outer breakable (holds three internal control slots)
	base := fs.freereg
	initE := fs.expr(s.Init)
	fs.exp2NextReg(at(s.ExprEndLines[0]), &initE) // R(base)
	limitE := fs.expr(s.Limit)
	fs.exp2NextReg(at(s.ExprEndLines[1]), &limitE) // R(base+1)
	if s.Step != nil {
		stepE := fs.expr(s.Step)
		fs.exp2NextReg(at(s.ExprEndLines[2]), &stepE) // R(base+2)
	} else {
		stepLine := at(s.ExprEndLines[2])
		k := fs.numK(stepLine, 1)
		fs.emitABx(stepLine, bytecode.LOADK, base+2, k)
		fs.reserveRegs(stepLine, 1)
	}
	fs.registerLocal(s.Line, "(for index)")
	fs.registerLocal(s.Line, "(for limit)")
	fs.registerLocal(s.Line, "(for step)")
	prep := fs.emitAsBx(at(s.DoLine), bytecode.FORPREP, base, NoJump)
	fs.enterBlock(false) // inner: loop-body variable scope
	fs.registerLocal(s.Line, s.Var)
	fs.reserveRegs(s.Line, 1)
	fs.block(s.Body)
	fs.leaveBlock(orLine(s.Body.EndLine, s.Line)) // close v's scope (before FORLOOP)
	loopPC := fs.pc()
	fs.fixJump(s.Line, prep, loopPC)
	// FORLOOP jumps one instruction farther than FORPREP does, so its offset is checked too.
	fs.emitAsBx(s.Line, bytecode.FORLOOP, base, NoJump)
	fs.fixJump(s.Line, loopPC, prep+1)
	fs.leaveBlock(s.Line) // outer: break lands after FORLOOP; pop the three control slots
}

// stmtGenFor: generic for (04 §6.6). Occupies R(base..base+2) + loop variables. Two-level blocks as above.
func (fs *funcState) stmtGenFor(s *ast.GenForStmt) {
	fs.enterBlock(true)
	base := fs.freereg
	fs.adjustExprList(s.Line, s.Exprs, 3, s.ExprEndLines)
	fs.registerLocal(s.Line, "(for generator)")
	fs.registerLocal(s.Line, "(for state)")
	fs.registerLocal(s.Line, "(for control)")
	prep := fs.jump(orLine(s.DoLine, s.Line)) // jump to TFORLOOP; emitted after `do` (#262)
	bodyPC := fs.pc()
	fs.enterBlock(false)
	for _, n := range s.Names {
		fs.registerLocal(s.Line, n)
		fs.reserveRegs(s.Line, 1)
	}
	fs.block(s.Body)
	fs.leaveBlock(orLine(s.Body.EndLine, s.Line))
	fs.patchToHere(prep)
	// forbody's luaK_fixline stamps TFORLOOP with forlist's `line`, read right after `in` -- the
	// iterator list's first token -- so a non-callable generator is reported there (#262).
	fs.emitABC(orLine(s.IterLine, s.Line), bytecode.TFORLOOP, base, 0, len(s.Names))
	back := fs.jump(orLine(s.Body.EndLine, s.Line))
	fs.patchList(back, bodyPC)
	fs.leaveBlock(s.Line)
}

// stmtFunc: function a.b.c:m() ...end (04 §8.2)
func (fs *funcState) stmtFunc(s *ast.FuncStmt) {
	// convert to the equivalent AssignStmt form
	assign := &ast.AssignStmt{
		Line:    s.Line,
		Targets: []ast.Expr{s.Target},
		Exprs:   []ast.Expr{s.Fn},
	}
	first := len(fs.proto.Code)
	fs.stmtAssign(assign)
	// PUC's funcstat ends with luaK_fixline(fs, line) -- "definition `happens' in the first line" -- which
	// stamps the STORE back to the `function` keyword's line while leaving the object load and the CLOSURE on
	// their own lines. Our desugaring to AssignStmt loses that, so `function<nl>A<nl>.b() end` blamed the
	// operator's line (3) where PUC blames 1 (#248, found by audit after two earlier sites were fixed).
	//
	// Only the LAST instruction is refixed, matching luaK_fixline, which rewrites just fs->f->lineinfo[pc-1].
	if n := len(fs.proto.Code); n > first {
		fs.proto.LineInfo[n-1] = s.Line
	}
}

// stmtReturn: tail-call recognition (04 §9.4).
//
// PUC's retstat emits the RETURN (luaK_ret) right after explist1, so it carries the list's last line,
// not the `return` keyword's: `return<nl>A.x` puts RETURN on 2. Only a bare `return` keeps its own
// line. The single-value path below discharges the value at that same line, which is what moves a
// deferred GETTABLE there too (#262).
func (fs *funcState) stmtReturn(s *ast.ReturnStmt) {
	if len(s.Exprs) == 0 {
		fs.emitABC(s.Line, bytecode.RETURN, 0, 1, 0)
		return
	}
	retLine := s.Line
	if n := len(s.ExprEndLines); n > 0 && s.ExprEndLines[n-1] != 0 {
		retLine = s.ExprEndLines[n-1]
	}
	if len(s.Exprs) == 1 {
		switch ce := s.Exprs[0].(type) {
		case *ast.CallExpr:
			// tail call
			e := fs.exprCall(ce)
			ins := fs.proto.Code[e.info]
			fs.proto.Code[e.info] = bytecode.EncodeABC(bytecode.TAILCALL,
				bytecode.A(ins), bytecode.B(ins), 0)
			fs.emitABC(retLine, bytecode.RETURN, bytecode.A(ins), 0, 0)
			return
		case *ast.MethodCallExpr:
			e := fs.exprMethodCall(ce)
			ins := fs.proto.Code[e.info]
			fs.proto.Code[e.info] = bytecode.EncodeABC(bytecode.TAILCALL,
				bytecode.A(ins), bytecode.B(ins), 0)
			fs.emitABC(retLine, bytecode.RETURN, bytecode.A(ins), 0, 0)
			return
		case *ast.VarargExpr:
			// return ... returns all varargs (multi-value to top), cannot be collapsed to a single value
			base := fs.freereg
			ve := fs.expr(ce)
			fs.openMultiRet(&ve, -1)
			fs.emitABC(retLine, bytecode.RETURN, base, 0, 0)
			return
		}
		// Single non-Call value: if it is ELocal/ENonReloc, use its register directly (avoids a pointless MOVE).
		// An expression with a pending jump chain (e.g. the short-circuit chain of `return (not c) and m`) cannot take
		// the fast path — a direct RETURN skips exp2reg's chain backfill, leaving the chain's JMP landing point dangling
		// (sBx self-loop, an infinite loop that hangs at runtime).
		single := fs.expr(s.Exprs[0])
		fs.dischargeVars(retLine, &single)
		if single.k == eNonReloc && !single.hasJumps() {
			fs.emitABC(retLine, bytecode.RETURN, single.info, 2, 0)
			return
		}
		// RETURN must read the register exp2reg actually materialized
		// into (single.info), not a pre-captured freereg: exp2NextReg
		// first frees the expression's own temp (freereg drops back)
		// and re-materializes one slot lower, so a base captured
		// BEFORE the call can point one past the value. The or-chain
		// `return f()or(f())` landed its result in R(1) but emitted
		// RETURN A=2, returning stale stack garbage (issue #125; PUC
		// luac emits RETURN 1 2 here).
		fs.exp2NextReg(retLine, &single)
		fs.emitABC(retLine, bytecode.RETURN, single.info, 2, 0)
		fs.freereg = single.info
		return
	}
	// ordinary return: multi-value, the last element goes to top via B=0
	base := fs.freereg
	n := len(s.Exprs)
	// Each returned expression materializes at its own line (the following comma's), as PUC's lastline
	// does (#252); the RETURN takes the last one (#262).
	endAt := func(i int) int32 {
		if i < len(s.ExprEndLines) && s.ExprEndLines[i] != 0 {
			return s.ExprEndLines[i]
		}
		return s.Line
	}
	for i := 0; i < n-1; i++ {
		ei := fs.expr(s.Exprs[i])
		fs.exp2NextReg(endAt(i), &ei)
	}
	last := fs.expr(s.Exprs[n-1])
	if fs.openMultiRet(&last, -1) {
		fs.emitABC(retLine, bytecode.RETURN, base, 0, 0)
		return
	}
	fs.exp2NextReg(endAt(n-1), &last)
	fs.emitABC(retLine, bytecode.RETURN, base, n+1, 0)
	fs.freereg = base
}

func (fs *funcState) stmtBreak(s *ast.BreakStmt) {
	// Align with the official breakstat: walk from the innermost block up to the breakable block, accumulating the upval
	// flag along the way — the capture marks for loop variables / body locals live on the inner blocks; looking only at
	// the loop block itself would miss emitting CLOSE, and after break the open upvalues would still point at the stack
	// slots about to be overwritten (reading stale values / nil).
	upval := false
	var bl *blockCnt
	for b := fs.bl; b != nil; b = b.prev {
		if b.isLoop {
			bl = b
			break
		}
		upval = upval || b.hasUpval
	}
	if bl == nil {
		raise(fs, s.Line, "no loop to break")
	}
	if upval || bl.hasUpval {
		fs.emitABC(s.Line, bytecode.CLOSE, bl.nactvarSnap, 0, 0)
	}
	pc := fs.jump(s.Line)
	fs.concat(&bl.breakList, pc)
}
