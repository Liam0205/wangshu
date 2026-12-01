// codegen — the main AST → bytecode.Proto traversal (04 §5-§9).
//
// expr path: expr() returns an expDesc; deferred materialization is driven
// on demand by the caller via exp2NextReg / exp2RK / goIfTrue etc.
// stmt path: stmt() emits instructions directly and maintains the freereg /
// nactvar invariants.
package compile

import (
	"math"

	"github.com/Liam0205/wangshu/internal/bytecode"
	"github.com/Liam0205/wangshu/internal/frontend/ast"
)

// resolveName resolves a NameExpr along the lexical chain, returning an
// expDesc and its match kind (local/upval/global).
//
// 04 §8.4 lexical scope-chain lookup: this function's locals → already
// captured upvalues → outer chain (following prev) → global fall-through.
// A global's name becomes a constant of this function only, as in PUC's
// singlevar: the enclosing functions the lookup passed through do not use it.
func (fs *funcState) resolveName(line int32, name string) expDesc {
	e := fs.resolveLexical(line, name)
	if e.k == eGlobal {
		e.info = fs.strK(line, name)
	}
	return e
}

// resolveLexical is PUC's singlevaraux: it finds name among this function's
// locals and upvalues, then in the enclosing functions, where a match makes
// name an upvalue of every function on the way. A name found nowhere is a
// global, returned with no constant index (resolveName adds it).
func (fs *funcState) resolveLexical(line int32, name string) expDesc {
	// 1) local of this function
	if r := fs.findLocal(name); r >= 0 {
		return newExp(eLocal, r)
	}
	// 2) already-registered upvalue
	if u := fs.findUpval(name); u >= 0 {
		return newExp(eUpval, u)
	}
	// 3) along the outer chain
	if fs.prev != nil {
		outer := fs.prev.resolveLexical(line, name)
		switch outer.k {
		case eLocal:
			// mark the outer block hasUpval so it CLOSEs on exit
			fs.prev.markUpvalCapture(outer.info)
			idx := fs.addUpval(line, name, true, uint8(outer.info))
			return newExp(eUpval, idx)
		case eUpval:
			idx := fs.addUpval(line, name, false, uint8(outer.info))
			return newExp(eUpval, idx)
		}
	}
	// 4) global
	return newExp(eGlobal, 0)
}

// markUpvalCapture marks the block holding local reg (and all inner blocks)
// hasUpval (04 §6.1 / §8.4).
func (fs *funcState) markUpvalCapture(reg int) {
	for b := fs.bl; b != nil; b = b.prev {
		if reg >= b.nactvarSnap {
			b.hasUpval = true
			return
		}
	}
}

// expr compiles an ast.Expr into an expDesc (deferred materialization).
func (fs *funcState) expr(node ast.Expr) expDesc {
	switch e := node.(type) {
	case *ast.NilExpr:
		return newExp(eNil, 0)
	case *ast.TrueExpr:
		return newExp(eTrue, 0)
	case *ast.FalseExpr:
		return newExp(eFalse, 0)
	case *ast.NumberExpr:
		exp := newExp(eKNum, 0)
		exp.nval = e.Val
		return exp
	case *ast.StringExpr:
		k := fs.strK(e.Line, e.Val)
		return newExp(eK, k)
	case *ast.VarargExpr:
		if !fs.isVararg {
			raise(fs, e.Line, "cannot use '...' outside a vararg function")
		}
		// LUA_COMPAT_VARARG: once the body uses `...` the implicit arg table
		// is no longer needed (upstream lparser: fs->f->is_vararg &=
		// ~VARARG_NEEDSARG; the "arg" local still occupies a register, its
		// value left nil).
		fs.proto.NeedsArg = false
		pc := fs.emitABC(orLine(e.EmitLine, e.Line), bytecode.VARARG, 0, 1, 0)
		return newExp(eVararg, pc)
	case *ast.NameExpr:
		return fs.resolveName(e.Line, e.Name)
	case *ast.ParenExpr:
		// Parentheses force a single value: collapse an inner Call/Vararg
		// into single-value form (04 §9.4).
		//
		// Discharge at the CLOSING paren's line: PUC's primaryexp runs luaK_dischargevars only after
		// check_match(')'), by which point ls->lastline has advanced there (#252).
		inner := fs.expr(e.E)
		fs.dischargeVars(e.EndLine, &inner)
		return inner
	case *ast.IndexExpr:
		return fs.exprIndex(e)
	case *ast.CallExpr:
		return fs.exprCall(e)
	case *ast.MethodCallExpr:
		return fs.exprMethodCall(e)
	case *ast.BinExpr:
		return fs.exprBin(e)
	case *ast.UnExpr:
		return fs.exprUn(e)
	case *ast.FuncExpr:
		return fs.exprFunc(e)
	case *ast.TableExpr:
		return fs.exprTable(e)
	}
	raise(fs, 0, "compile: unsupported expr node %T", node)
	return expDesc{}
}

// exprIndex compiles t[k] / t.field.
func (fs *funcState) exprIndex(e *ast.IndexExpr) expDesc {
	// The OBJECT is discharged at the object's own line, not at e.Line (#248).
	//
	// Passing e.Line -- the indexing operator's line -- stamped it onto the object's own instruction: for
	// a global indexed across a newline, GETGLOBAL took the operator's line (2) instead of its own (1).
	//
	// It only shows when an index expression spans a newline AND the object's load is deferred (a global,
	// or another index). A local is already in a register, so nothing is emitted here and the inversion
	// cannot appear -- which is why the existing TestIndexExprLineIsOperatorLine, written with a local,
	// passed throughout.
	//
	// No line is recorded for the GETTABLE itself: it is emitted by whoever discharges this eIndexed, and
	// takes that point's line, as PUC's lastline does (#252 -- see dischargeVars).
	obj := fs.expr(e.Obj)
	tableReg := fs.exp2AnyReg(indexObjLine(e), &obj)
	rk := fs.indexKeyRK(e)
	exp := newExp(eIndexed, tableReg)
	exp.aux = rk
	return exp
}

// indexKeyRK materializes an IndexExpr's key to an RK operand at PUC's two emission points (#262): yindex
// runs luaK_exp2val on a bracket key before `]` is consumed, and luaK_indexed's exp2RK runs after it. The
// first step is exp2Val, not dischargeVars: a key with a pending t/f chain (`B or true`, `B and 1`) is put
// in a register there, so its LOADBOOL/LOADK land on the key's last line, while a bare comparison key
// (empty chain) is only discharged and gets its LOADBOOL pair from the second step, on the `]` line. A name
// key has neither line recorded and uses its own position.
func (fs *funcState) indexKeyRK(e *ast.IndexExpr) int {
	key := fs.expr(e.Key)
	if e.KeyEndLine != 0 {
		fs.exp2Val(e.KeyEndLine, &key)
		return fs.exp2RK(orLine(e.CloseLine, e.KeyEndLine), &key)
	}
	return fs.exp2RK(e.Key.Pos(), &key)
}

// indexObjLine is the line an IndexExpr's object is discharged at: its recorded ObjEndLine (PUC's
// lastline with the indexing operator as the current token), falling back to the object's start line
// for a hand-built AST (#262).
func indexObjLine(e *ast.IndexExpr) int32 {
	if e.ObjEndLine != 0 {
		return e.ObjEndLine
	}
	return e.Obj.Pos()
}

// calleeEndLine reports the line the callee is pushed at: the parser's recorded FnEndLine (PUC's lastline
// when funcargs starts, #262), else -- for a hand-built AST -- a parenthesized callee's closing paren
// (#252), else dflt.
func calleeEndLine(e *ast.CallExpr, dflt int32) int32 {
	if e.FnEndLine != 0 {
		return e.FnEndLine
	}
	if p, ok := e.Fn.(*ast.ParenExpr); ok && p.EndLine != 0 {
		return p.EndLine
	}
	return dflt
}

// exprCall compiles f(args...); when the last arg is multi-value, sets B=0
// (up to top).
func (fs *funcState) exprCall(e *ast.CallExpr) expDesc {
	fnReg := fs.freereg
	fnExp := fs.expr(e.Fn)
	// The callee materializes at the line of ITS OWN last token, which is where ls->lastline stands before
	// the argument list is scanned. It differs from e.Line only when the callee itself spans lines: the
	// `(0<nl>)` in `(0<nl>)(A.A)` ends on 2, so its LOADK is stamped 2, not 1. A callee that does NOT end
	// in a consumed token keeps its start line -- `t.x<nl>{1}` puts GETTABLE on 1, because the `{` that
	// follows has not been scanned when the index is discharged (#252).
	fs.exp2NextReg(calleeEndLine(e, e.Line), &fnExp)
	nargs := fs.compileArgList(e.Args, e.Line, e.ArgEndLines)
	b := nargs + 1
	if nargs < 0 { // last arg is multi-value
		b = 0
	}
	// Only the CALL takes the argument list's line, matching funcargs' luaK_fixline; the callee's
	// own materialization above takes FnEndLine, which is distinct from the argument line whenever the
	// argument list starts on a later line. Using one line for both moved the callee's GETTABLE onto
	// the argument line, so `t.x\n{1}` reported the wrong line for indexing a nil.
	pc := fs.emitABC(e.ArgsLine, bytecode.CALL, fnReg, b, 2) // C=2 default single value, may be changed later
	fs.freereg = fnReg + 1                                   // the call result occupies R(fnReg), 1 slot by default
	if fs.calleeIsMathIntrinsic(e.Fn) {
		fs.proto.IntrinsicCallPCs = append(fs.proto.IntrinsicCallPCs, int32(pc))
	}
	return expDesc{k: eCall, info: pc, tJmp: NoJump, fJmp: NoJump}
}

// calleeIsMathIntrinsic reports whether a CALL's callee expression names a
// recognized math intrinsic (issue #77): a direct `math.<name>` field
// access, or a bare name bound to one via `local f = math.<name>`
// (tracked in localAliasAsts). Only the syntactic shape is checked —
// `math` being shadowed / reassigned at run time is caught by the
// segment's runtime intrinsic-identity guard, so this only feeds the
// CALL-density promotion heuristic (a false positive risks an
// unprofitable promotion, never a wrong result).
func (fs *funcState) calleeIsMathIntrinsic(fn ast.Expr) bool {
	switch e := fn.(type) {
	case *ast.IndexExpr:
		return isMathIntrinsicIndex(e)
	case *ast.NameExpr:
		if rhs, ok := fs.localAliasAsts[e.Name]; ok {
			if idx, ok := rhs.(*ast.IndexExpr); ok {
				return isMathIntrinsicIndex(idx)
			}
		}
	}
	return false
}

// isMathIntrinsicIndex reports whether an IndexExpr is `math.<name>` with
// <name> in bytecode.MathIntrinsicNames (dot-field access parses to an
// IndexExpr with a StringExpr key).
func isMathIntrinsicIndex(idx *ast.IndexExpr) bool {
	obj, ok := idx.Obj.(*ast.NameExpr)
	if !ok || obj.Name != "math" {
		return false
	}
	key, ok := idx.Key.(*ast.StringExpr)
	if !ok {
		return false
	}
	return bytecode.MathIntrinsicNames[key.Val]
}

// exprMethodCall compiles obj:m(args) — SELF + CALL.
func (fs *funcState) exprMethodCall(e *ast.MethodCallExpr) expDesc {
	baseReg := fs.freereg
	recv := fs.expr(e.Recv)
	// The receiver is discharged at the METHOD NAME's line, unlike an indexed object (#248 assumed the
	// exprIndex shape here, which is wrong for `:`). PUC's `field` calls luaK_exp2anyreg before skipping
	// the `.`, so an indexed object keeps its own line; primaryexp's `:` arm skips the colon and reads the
	// name FIRST and only then calls luaK_self, whose exp2anyreg sees lastline at the name. `A.b<nl>:m()`
	// therefore reports "attempt to index global 'A'" on 2 (#262).
	fs.exp2NextReg(e.Line, &recv) // R(baseReg) = obj
	// SELF stores the receiver to R(baseReg+1) before it reads RK(C), so that register is taken
	// before the method name gets its operand: a name whose constant index does not fit an RK
	// operand is loaded to a register, and it has to be one above the pair (luaK_self reserves
	// both registers first as well).
	fs.reserveRegs(e.Line, 1)
	method := newExp(eK, fs.strK(e.Line, e.Method))
	rk := fs.exp2RK(e.Line, &method)
	fs.emitABC(e.Line, bytecode.SELF, baseReg, baseReg, rk)
	fs.freeExp(&method)
	nargs := fs.compileArgList(e.Args, e.Line, e.ArgEndLines)
	b := nargs + 1 + 1 // self + nargs
	if nargs < 0 {
		b = 0
	}
	// SELF above keeps the method-name line (luaK_self); only the CALL moves (luaK_fixline).
	pc := fs.emitABC(e.ArgsLine, bytecode.CALL, baseReg, b, 2)
	fs.freereg = baseReg + 1
	return expDesc{k: eCall, info: pc, tJmp: NoJump, fJmp: NoJump}
}

// compileArgList lays args into consecutive registers; returns -1 when the
// last arg is multi-value, otherwise the fixed count.
// ends, when supplied, gives the line each argument is MATERIALIZED at (see adjustExprList): the line of the
// separator that follows it, which is what PUC's lastline holds by then. `f(A.A<nl>,1<nl>)` therefore puts
// the first argument's GETTABLE on 2 and the second's LOADK on 3 (#252).
func (fs *funcState) compileArgList(args []ast.Expr, line int32, ends []int32) int {
	n := len(args)
	if n == 0 {
		return 0
	}
	endAt := func(i int) int32 {
		if i < len(ends) && ends[i] != 0 {
			return ends[i]
		}
		return line
	}
	for i := 0; i < n-1; i++ {
		ai := fs.expr(args[i])
		fs.exp2NextReg(endAt(i), &ai)
	}
	last := fs.expr(args[n-1])
	if fs.openMultiRet(&last, -1) {
		return -1
	}
	fs.exp2NextReg(endAt(n-1), &last)
	return n
}

// binEndLine is the posfix-time line of a binary expression: the parser's EndLine, falling back to the
// operator's line for a hand-built AST that left it zero (same convention as the other #262 end-line
// fields).
func binEndLine(e *ast.BinExpr) int32 {
	return orLine(e.EndLine, e.Line)
}

// exprBin compiles a binary expression; arithmetic folds, comparisons go
// through EQ/LT/LE, logicals go through short-circuit.
//
// Two lines are in play, mirroring PUC's two emission points (#262). e.Line is the operator's line: that
// is where luaK_infix runs, so the LEFT operand materializes there (and/or's TEST+JMP too). e.EndLine is
// ls->lastline when luaK_posfix runs -- the right operand's last token -- so the RIGHT operand's
// materialization and the operation itself (ADD..POW, EQ/LT/LE + JMP, CONCAT) are stamped with it. The
// user-visible consequence is the error line: `error("boom"%<nl>0)` must report line 2, the line of `0`.
func (fs *funcState) exprBin(e *ast.BinExpr) expDesc {
	switch e.Op {
	case ast.OpAnd:
		l := fs.expr(e.L)
		fs.goIfTrue(e.Line, &l) // if l is false, jump (linked into fJmp); if true, continue (fall into right subexpr)
		r := fs.expr(e.R)
		// Match Lua 5.1 luaK_posfix(OPR_AND): first dischargeVars(e2) to
		// collapse VCALL/VVARARG into single-value form — otherwise an
		// eCall carrying a jump chain would be misrouted through
		// adjustExprList's multi-value branch and the jump chain would
		// never be patched (JMP sBx=-1 infinite loop).
		fs.dischargeVars(binEndLine(e), &r)
		fs.concat(&r.fJmp, l.fJmp)
		return r
	case ast.OpOr:
		l := fs.expr(e.L)
		fs.goIfFalse(e.Line, &l)
		r := fs.expr(e.R)
		fs.dischargeVars(binEndLine(e), &r)
		fs.concat(&r.tJmp, l.tJmp)
		return r
	case ast.OpEq, ast.OpNe, ast.OpLt, ast.OpLe, ast.OpGt, ast.OpGe:
		return fs.exprCompare(e)
	case ast.OpConcat:
		return fs.exprConcat(e)
	}
	// arithmetic
	// Match Lua 5.1 luaK_infix: the left operand must be materialized to RK
	// before the right subexpression is compiled — otherwise the right's
	// CALL/GETGLOBAL etc. would clobber the register the left result is about
	// to land in. The exemption = upstream isnumeral: eKNum with no pending
	// jump chain. A jump-chained eKNum (e.g. `(a and 7 or -1)`), if
	// deferred, has TESTSET in its chain skip the right subexpr's
	// instructions (wrong evaluation order); folding it drops the chain
	// outright (NoRegister placeholder → out-of-bounds panic).
	l := fs.expr(e.L)
	lrk := -1
	if !isNumeral(&l) {
		lrk = fs.exp2RK(e.Line, &l)
	}
	r := fs.expr(e.R)
	if folded, ok := constFold(e.Op, &l, &r); ok {
		out := newExp(eKNum, 0)
		out.nval = folded
		return out
	}
	// Materialization order in the numeral-left (delayed) path follows
	// PUC codearith: o2 = exp2RK(e2) BEFORE o1 = exp2RK(e1). The order
	// decides which literal registers a constant slot first, and +-0
	// dedup by numeric equality keeps the FIRST sign: 0 % -0 must put
	// -0 in the shared zero slot so a later literal 0 prints "-0"
	// (oracle diff fuzz catch). Non-numeral left was already
	// materialized before the right subtree (luaK_infix order).
	// Both happen inside codearith, i.e. at posfix time, so they take e.EndLine (#262). A numeral left
	// deferred past infix is materialized here too, hence EndLine for it as well -- `1 %<nl>0` puts the
	// MOD (and its operands, if any needed a register) on line 2.
	end := binEndLine(e)
	rb := lrk
	var rc int
	if rb < 0 {
		rc = fs.exp2RK(end, &r)
		rb = fs.exp2RK(end, &l)
	} else {
		rc = fs.exp2RK(end, &r)
	}
	// Order: free the higher-numbered temp first, then the lower one
	// (keeps the stack discipline).
	if rb > rc {
		if !bytecode.IsK(rb) {
			fs.freeReg(rb)
		}
		if !bytecode.IsK(rc) {
			fs.freeReg(rc)
		}
	} else {
		if !bytecode.IsK(rc) {
			fs.freeReg(rc)
		}
		if !bytecode.IsK(rb) {
			fs.freeReg(rb)
		}
	}
	op := arithOpcode(e.Op)
	pc := fs.emitABC(end, op, 0, rb, rc)
	return expDesc{k: eRelocable, info: pc, tJmp: NoJump, fJmp: NoJump}
}

func arithOpcode(op ast.BinOp) bytecode.OpCode {
	switch op {
	case ast.OpAdd:
		return bytecode.ADD
	case ast.OpSub:
		return bytecode.SUB
	case ast.OpMul:
		return bytecode.MUL
	case ast.OpDiv:
		return bytecode.DIV
	case ast.OpMod:
		return bytecode.MOD
	case ast.OpPow:
		return bytecode.POW
	}
	return bytecode.ADD
}

// isNumeral is equivalent to upstream lcode.c isnumeral: only a plain
// numeric literal (with no pending jump chain) may be deferred /
// participate in constant folding.
func isNumeral(e *expDesc) bool {
	return e.k == eKNum && !e.hasJumps()
}

// constFold computes the result at compile time when both sides are plain
// numeric literals (isNumeral).
func constFold(op ast.BinOp, l, r *expDesc) (float64, bool) {
	if !isNumeral(l) || !isNumeral(r) {
		return 0, false
	}
	a, b := l.nval, r.nval
	var res float64
	switch op {
	case ast.OpAdd:
		res = a + b
	case ast.OpSub:
		res = a - b
	case ast.OpMul:
		res = a * b
	case ast.OpDiv:
		// PUC constfolding: do not attempt to divide by 0.
		if b == 0 {
			return 0, false
		}
		res = a / b
	case ast.OpMod:
		if b == 0 {
			return 0, false
		}
		res = a - math.Floor(a/b)*b
	case ast.OpPow:
		res = math.Pow(a, b)
	default:
		return 0, false
	}
	// PUC constfolding: do not attempt to produce NaN. Beyond keeping
	// the constant table free of NaN, refusing changes which literal
	// registers the FIRST zero constant slot -- ±0 dedup by numeric
	// equality is first-come-wins, so folding here where PUC does not
	// flips print(-0) between "0" and "-0" (oracle diff fuzz catch:
	// print(000%0, -0)).
	if res != res {
		return 0, false
	}
	return res, true
}

// exprCompare compiles a comparison; three forms EQ/LT/LE, with ?= / > / >=
// mapped via swap + negate.
func (fs *funcState) exprCompare(e *ast.BinExpr) expDesc {
	op := e.Op
	swap := false
	want := 1
	var ic bytecode.OpCode
	switch op {
	case ast.OpEq:
		ic = bytecode.EQ
	case ast.OpNe:
		ic = bytecode.EQ
		want = 0
	case ast.OpLt:
		ic = bytecode.LT
	case ast.OpLe:
		ic = bytecode.LE
	case ast.OpGt:
		ic = bytecode.LT
		swap = true
	case ast.OpGe:
		ic = bytecode.LE
		swap = true
	}
	l := fs.expr(e.L)
	// PUC luaK_infix materializes a comparison's left operand with
	// luaK_exp2RK BEFORE the right subtree is parsed (the `default` arm,
	// which — unlike the arith arm — has no `if (!isnumeral(v))` deferral).
	// The order decides which literal registers a constant slot first, and
	// ±0 dedup is first-come-wins: in `0*-0 ~= 0%0` the folded -0 left must
	// claim the shared zero slot before `0%0`'s +0 literals, so a later
	// literal 0 prints "-0" (oracle diff fuzz catch: print(0*-0~=0%0,0)).
	rb := fs.exp2RK(e.Line, &l)
	r := fs.expr(e.R)
	// The right operand, the comparison and its JMP are all codecomp, i.e. posfix time: e.EndLine (#262).
	end := binEndLine(e)
	rc := fs.exp2RK(end, &r)
	if !bytecode.IsK(rc) {
		fs.freeReg(rc)
	}
	if !bytecode.IsK(rb) {
		fs.freeReg(rb)
	}
	if swap {
		rb, rc = rc, rb
	}
	fs.emitABC(end, ic, want, rb, rc)
	pc := fs.jump(end)
	return expDesc{k: eJmp, info: pc, tJmp: NoJump, fJmp: NoJump}
}

// exprConcat compiles a..b..c — right-associative, folded into a single
// CONCAT(B..C).
func (fs *funcState) exprConcat(e *ast.BinExpr) expDesc {
	// collect all right-expanded operands: a..(b..(c..d)) flattened to [a,b,c,d]
	//
	// Each operand but the last is pushed by luaK_infix of the `..` that FOLLOWS it, so it takes that
	// operator's line; the last operand and the CONCAT itself are emitted by the innermost luaK_posfix,
	// at the last operand's last token -- which is every level's EndLine (#262). `1<nl>..<nl>2<nl>..<nl>A.x`
	// therefore reads LOADK 2, LOADK 4, GETTABLE 5, CONCAT 5.
	parts := []ast.Expr{e.L}
	lines := []int32{e.Line}
	cur := e.R
	for {
		if be, ok := cur.(*ast.BinExpr); ok && be.Op == ast.OpConcat {
			parts = append(parts, be.L)
			lines = append(lines, be.Line)
			cur = be.R
			continue
		}
		parts = append(parts, cur)
		lines = append(lines, binEndLine(e))
		break
	}
	base := fs.freereg
	for i, p := range parts {
		pe := fs.expr(p)
		fs.exp2NextReg(lines[i], &pe)
	}
	last := fs.freereg - 1
	pc := fs.emitABC(binEndLine(e), bytecode.CONCAT, 0, base, last)
	// free base..last (A is patched later at exp2reg time; the register
	// watermark first drops back below base)
	for fs.freereg > base {
		fs.freereg--
	}
	return expDesc{k: eRelocable, info: pc, tJmp: NoJump, fJmp: NoJump}
}

// exprUn compiles a unary expression; -/not/#.
//
// Everything here runs in PUC's luaK_prefix, after the operand has been parsed, so the operand's
// materialization and the UNM/NOT/LEN take e.EndLine -- the operand's last token -- not the operator's
// line: `-A<nl>.x` puts GETTABLE and UNM on 2 (#262).
func (fs *funcState) exprUn(e *ast.UnExpr) expDesc {
	sub := fs.expr(e.E)
	end := orLine(e.EndLine, e.Line)
	switch e.Op {
	case ast.OpUnm:
		// constant folding: -numeric-literal (isnumeral: a jump-chained
		// value cannot be folded, the chain would be dropped)
		if isNumeral(&sub) {
			out := newExp(eKNum, 0)
			out.nval = -sub.nval
			return out
		}
		fs.exp2AnyReg(end, &sub)
		fs.freeExp(&sub)
		pc := fs.emitABC(end, bytecode.UNM, 0, sub.info, 0)
		return expDesc{k: eRelocable, info: pc, tJmp: NoJump, fJmp: NoJump}
	case ast.OpNot:
		// short-circuit: for a jump-chained expression just swap t/f
		fs.exp2AnyReg(end, &sub)
		fs.freeExp(&sub)
		pc := fs.emitABC(end, bytecode.NOT, 0, sub.info, 0)
		out := expDesc{k: eRelocable, info: pc, tJmp: sub.fJmp, fJmp: sub.tJmp}
		return out
	case ast.OpLen:
		fs.exp2AnyReg(end, &sub)
		fs.freeExp(&sub)
		pc := fs.emitABC(end, bytecode.LEN, 0, sub.info, 0)
		return expDesc{k: eRelocable, info: pc, tJmp: NoJump, fJmp: NoJump}
	}
	return expDesc{}
}

// exprFunc compiles a function literal (nested Proto + CLOSURE).
func (fs *funcState) exprFunc(e *ast.FuncExpr) expDesc {
	if len(fs.proto.Protos) >= bytecode.MaxBx {
		// CLOSURE names the function by its index in Bx. pushclosure grows f->p with the limit
		// and the message of the constant table.
		raise(fs, e.Line, "constant table overflow")
	}
	proto := fs.cg.compileFunc(fs, e)
	idx := uint32(len(fs.cg.protos) - 1) // most recently registered ProtoID
	fs.proto.Protos = append(fs.proto.Protos, idx)
	fs.proto.SubNUps = append(fs.proto.SubNUps, uint8(len(proto.UpvalDescs)))
	closureIdx := len(fs.proto.Protos) - 1
	// PUC's body() runs pushclosure after check_match(TK_END), so the CLOSURE and its upvalue
	// pseudo-instructions carry the `end` line (#262). A zero EndLine (hand-built AST) keeps Line.
	closeLine := orLine(e.EndLine, e.Line)
	pc := fs.emitABx(closeLine, bytecode.CLOSURE, 0, closureIdx)
	// followed by nupvals pseudo-instructions
	for _, u := range proto.UpvalDescs {
		if u.InStack {
			fs.emitABC(closeLine, bytecode.MOVE, 0, int(u.Idx), 0)
		} else {
			fs.emitABC(closeLine, bytecode.GETUPVAL, 0, int(u.Idx), 0)
		}
	}
	return expDesc{k: eRelocable, info: pc, tJmp: NoJump, fJmp: NoJump}
}

// emitSetList emits SETLIST (matching upstream luaK_setlist): when the batch
// number c exceeds the 9-bit C field (MaxBC=511), emit C=0 followed by a
// bare batch-number instruction — the old implementation had EncodeABC
// silently &0x1FF-truncate C, so batch 512 wrapped to 0 and the interpreter
// swallowed the next normal instruction as the batch number (a table
// constructor with >25550 items would hang).
func (fs *funcState) emitSetList(line int32, tReg, b, batchNo int) {
	if batchNo <= bytecode.MaxBC {
		fs.emitABC(line, bytecode.SETLIST, tReg, b, batchNo)
		return
	}
	fs.emitABC(line, bytecode.SETLIST, tReg, b, 0)
	fs.emit(line, bytecode.Instruction(batchNo)) // upstream also emits a bare word via luaK_code
}

// exprTable compiles a table constructor: NEWTABLE + interleaved emission in
// source order of SETTABLE (key-value fields, emitted inline) and SETLIST
// (positional fields, flushed once a batch fills).
//
// **Order is semantics** (same as the PUC lparser.c constructor loop):
// later writes overwrite earlier ones — in `{B,0,C,[1]=""}` the [1]=""
// SETTABLE runs first, then the trailing SETLIST overwrites t[1]=B.
// The old implementation split positional/key-value items into two phases
// (all SETLIST first, then all SETTABLE), reversing the overwrite direction
// (caught by cgo oracle diff fuzz).
func (fs *funcState) exprTable(e *ast.TableExpr) expDesc {
	tReg := fs.freereg
	ntLine := orLine(e.NewTableLine, e.Line)
	pc := fs.emitABC(ntLine, bytecode.NEWTABLE, tReg, 0, 0) // B/C patched later
	fs.reserveRegs(ntLine, 1)

	flush := bytecode.FieldsPerFlush
	pending := 0 // items landed in R(tReg+1+pending) for the current batch
	batchNo := 1 // batch number (SETLIST's C)
	nArr := 0    // total positional items (patched into NEWTABLE B)
	nHash := 0   // total key-value items (patched into NEWTABLE C)

	// Find the index of the last positional item (multi-value expansion
	// applies only to it, matching PUC: only the trailing positional item
	// of a constructor keeps multi-value).
	lastPositional := -1
	for i := len(e.Items) - 1; i >= 0; i-- {
		if e.Items[i].Key == nil {
			lastPositional = i
			break
		}
	}
	lastIsMulti := lastPositional == len(e.Items)-1

	// Lines follow PUC's lastline at each emission point (#262): a key-value field's key is discharged
	// before `]`, its value and SETTABLE at the value's last token (recfield); a positional item is
	// pushed at the separator that follows it, or at `}` when it is the last field; a mid-constructor
	// SETLIST flush carries the line of the item that filled the batch and the final one the `}` line
	// (lastlistfield). `{<nl>[nil]<nl>=<nl>1}` therefore reports "table index is nil" on line 4, as PUC
	// does. Zero item lines (a hand-built AST) fall back to the constructor's line.
	at := func(l int32) int32 { return orLine(l, e.Line) }
	for i, it := range e.Items {
		if it.Key != nil {
			// key-value field: SETTABLE inline (this is where the order
			// semantics live).
			// The key goes through exp2val before `]` (yindex) and exp2RK after `=` (recfield), so a
			// short-circuit key is put in a register on the key's last line while a bare comparison
			// key's LOADBOOL pair lands on the `=` line (see indexKeyRK).
			ke := fs.expr(it.Key)
			fs.exp2Val(at(it.KeyEndLine), &ke)
			rkK := fs.exp2RK(at(it.EqLine), &ke)
			ve := fs.expr(it.Val)
			rkV := fs.exp2RK(at(it.EndLine), &ve)
			fs.emitABC(at(it.EndLine), bytecode.SETTABLE, tReg, rkK, rkV)
			if !bytecode.IsK(rkV) {
				fs.freeReg(rkV)
			}
			if !bytecode.IsK(rkK) {
				fs.freeReg(rkK)
			}
			nHash++
			continue
		}
		nArr++
		itemLine := at(it.EndLine)
		ve := fs.expr(it.Val)
		if i == lastPositional && lastIsMulti && fs.openMultiRet(&ve, -1) {
			fs.emitSetList(at(e.CloseLine), tReg, 0, batchNo)
			fs.freereg = tReg + 1
			pending = 0
			continue
		}
		fs.exp2NextReg(itemLine, &ve)
		pending++
		if pending == flush {
			fs.emitSetList(itemLine, tReg, flush, batchNo)
			fs.freereg = tReg + 1
			pending = 0
			batchNo++
		}
	}
	if pending > 0 {
		// lastlistfield flushes the final batch after check_match('}'), so it takes the `}` line even when
		// the last positional item was pushed earlier (k=v fields followed it).
		fs.emitSetList(at(e.CloseLine), tReg, pending, batchNo)
		fs.freereg = tReg + 1
	}

	// patch NEWTABLE's B/C
	ins := fs.proto.Code[pc]
	ins = bytecode.SetB(ins, int(bytecode.Int2Fb(uint32(nArr))))
	ins = bytecode.SetC(ins, int(bytecode.Int2Fb(uint32(nHash))))
	fs.proto.Code[pc] = ins

	// expose the NEWTABLE landing site as ENonReloc (already in R(tReg))
	return expDesc{k: eNonReloc, info: tReg, tJmp: NoJump, fJmp: NoJump}
}
