//go:build wangshu_p4 && arm64

// translator_native_arm64.go - arm64 counterpart of translator_native.go.
//
// Mirrors the amd64 CFG-based emit pipeline with arm64 encodings:
//   - X26 = valueStackBase (analog of amd64 RBX)
//   - X27 = jitCtx         (analog of amd64 R15)
//   - X28 = Go G           (permanent; no save/restore ritual)
//
// The op subset is identical to amd64's opSupported gate: only ops
// whose emit sequence makes NO shim call to Go (RETURN is dispatched
// Go-side, arithmetic and compare go through inline NEON FADD/FSUB/...
// + FCMPE). This avoids the mmap-morestack incompatibility that
// crashes Go's stack unwinder under nested + concurrent load.
package peroptranslator

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/Liam0205/wangshu/internal/bytecode"
	"github.com/Liam0205/wangshu/internal/gibbous/jit"
	jitarm64 "github.com/Liam0205/wangshu/internal/gibbous/jit/arm64"
	"github.com/Liam0205/wangshu/internal/value"
)

// nativeCode is the arm64 bridge.GibbousCode implementation for the
// native emit path. Same shape as the amd64 nativeCode but built by
// arm64-specific emit sequences.
type nativeCode struct {
	proto    *bytecode.Proto
	codePage *jitarm64.CodePage
	jitCtx   *jit.JITContext
	host     jit.P4HostState

	retA  int32
	retB  int32
	retPC int32

	// callICs / callSitePCs are the per-CALL-site inline cache (issue
	// #50 Spike 1; mirror of amd64 nativeCode).
	callICs     []CallIC
	callSitePCs []int32

	// hostCalleeForgets: see the amd64 nativeCode.
	hostCalleeForgets uint64
}

func (c *nativeCode) Proto() *bytecode.Proto { return c.proto }

func (c *nativeCode) Run(stack []uint64, base uint32) (status int32) {
	NativeRunCount.Add(1)
	defer func() {
		if r := recover(); r != nil {
			if len(stack) > 0 {
				stack[0] = 1
			}
			status = 1
		}
	}()
	if c.codePage == nil || c.jitCtx == nil || c.host == nil {
		if len(stack) > 0 {
			stack[0] = 1
		}
		return 1
	}
	// Refcount acquire, same protocol as p4Code.Run / PerOpCode.Run /
	// amd64 nativeCode.Run. See internal/gibbous/jit/amd64/codepage_linux.go
	// for the refcount + deferred munmap rationale. This is the PJ10
	// native emit main execution path on arm64.
	if !c.codePage.Enter() {
		if len(stack) > 0 {
			stack[0] = 1
		}
		return 1
	}
	defer c.codePage.Exit()
	c.jitCtx.BeginNativeFrame(c.host.FuelConsultGen())
	c.host.RefreshJitCtxAddrs(c.jitCtx, int32(base))
	c.jitCtx.SetHostRef(hostIfaceHeader(c.host))

	jitCtxAddr := uintptr(unsafe.Pointer(c.jitCtx))
	vsBaseAddr := c.jitCtx.ValueStackBase()
	rawStatus := jitarm64.CallJITSpec(c.codePage.Addr(), jitCtxAddr, vsBaseAddr)
	// Exit-reason dispatcher loop (issue #37, mirroring amd64): the mmap
	// segment cannot call Go shims at all on arm64 (BL into a Go function
	// from an unregistered code page breaks the stack unwinder), so ops
	// like GETUPVAL / CALL / GETGLOBAL lower to an exit-reason packing +
	// RET. Handle the request Go-side and reenter via codePage +
	// resumeOff until the segment returns a non-helper status. arm64
	// needs no saveGoG dance: X28 = G is permanent and the trampoline
	// reloads X26/X27 on every entry.
	for uint32(rawStatus) == jit.ExitInlineHelper {
		// HelperReturn terminates the run: multi-return Protos lower
		// each RETURN to this exit-reason so every site carries its
		// own (a, b, pc).
		arg0 := c.jitCtx.ExitArg0()
		if arg0&jit.HelperCodeMask != jit.HelperLoopFuel {
			if st := c.host.SettleSegmentFuel(c.jitCtx, int32((arg0>>42)&0x3FFFFF)); st != 0 {
				return st
			}
		}
		if arg0&jit.HelperCodeMask == jit.HelperReturn {
			a := int32((arg0 >> 16) & 0xFF)
			b := int32((arg0 >> 24) & 0x1FF)
			pc := int32((arg0 >> 42) & 0x3FFFFF)
			return c.host.DoReturn(int32(base), pc, a, b)
		}
		// HelperTailCall also terminates the run (issue #52; mirror of
		// amd64): 0 = Lua tail call completed (frame replaced + driven
		// to completion — return WITHOUT DoReturn), 2 = host callee
		// (results at R(A..top); finish via the trailing dead RETURN at
		// pc+1, whose B=0 multret DoReturn reads the live top), else
		// error.
		if arg0&jit.HelperCodeMask == jit.HelperTailCall {
			TailCallRunCount.Add(1)
			a := int32((arg0 >> 16) & 0xFF)
			b := int32((arg0 >> 24) & 0x1FF)
			cc := int32((arg0 >> 33) & 0x1FF)
			pc := int32((arg0 >> 42) & 0x3FFFFF)
			switch st := c.host.TailCall(int32(base), pc, a, b, cc); st {
			case 0:
				return 0
			case 2:
				retIns := c.proto.Code[pc+1]
				return c.host.DoReturn(int32(base), pc+1,
					int32(bytecode.A(retIns)), int32(bytecode.B(retIns)))
			default:
				return 1
			}
		}
		// Snapshot resumeOff BEFORE dispatching: HelperCall drives the
		// callee synchronously, and a recursive call into this same
		// Proto reenters this same nativeCode and clobbers the shared
		// per-Proto jitCtx (resumeOff / exitArg0 / addr fields).
		resumeOff := c.jitCtx.ResumeOff()
		if !c.dispatchHelper(int32(base)) {
			return 1
		}
		// Arena may have grown during the host call; refresh addr
		// fields before reentering the mmap segment. This also repairs
		// any jitCtx fields a recursive inner Run overwrote.
		c.host.RefreshJitCtxAddrs(c.jitCtx, int32(base))
		c.jitCtx.SetHostRef(hostIfaceHeader(c.host))
		vsBaseAddr = c.jitCtx.ValueStackBase()
		resumeAddr := c.codePage.Addr() + uintptr(resumeOff)
		rawStatus = jitarm64.CallJITSpec(resumeAddr, jitCtxAddr, vsBaseAddr)
	}
	status = int32(rawStatus)
	if status == 0 {
		if st := c.host.SettleSegmentFuel(c.jitCtx, c.retPC); st != 0 {
			return st
		}
		if drStatus := c.host.DoReturn(int32(base), c.retPC, c.retA, c.retB); drStatus != 0 {
			status = drStatus
		}
	}
	return status
}

func (c *nativeCode) PendingErr() error    { return nil }
func (c *nativeCode) Slot() (uint32, bool) { return 0, false }

// IsPJ10Native marks this code as the CFG-based PJ10 native path. See
// amd64 counterpart for rationale.
func (c *nativeCode) IsPJ10Native() bool { return true }

// NativeSegEntryAddr returns the mmap segment's entry address (issue #50
// Spike 5 segment-to-segment dispatch). Mirror of amd64. Returns 0 when
// disposed. Implements bridge.NativeSegAddrer.
func (c *nativeCode) NativeSegEntryAddr() uint64 {
	if c == nil || c.codePage == nil {
		return 0
	}
	return uint64(c.codePage.Addr())
}

// NativeNeverExitsSegment reports whether this segment never exits to a
// Go helper mid-execution (issue #50 Spike 5). Mirror of amd64.
func (c *nativeCode) NativeNeverExitsSegment() bool {
	return c != nil && ProtoSeg2SegEligible(c.proto)
}

// NativeSeg2SegRetCount returns the callee's uniform RETURN value count,
// or -1 when RETURN sites disagree (issue #155). Mirror of amd64. The
// bridge.NativeSegAddrer interface is satisfied via runtime type
// assertion, so omitting this mirror silently breaks the assertion and
// disables ALL seg2seg dispatch on this arch (CalleeNeverExitsSegment
// and CalleeSegAddr both resolve through the same assert).
func (c *nativeCode) NativeSeg2SegRetCount() int32 {
	if c == nil {
		return -1
	}
	return ProtoSeg2SegRetCount(c.proto)
}

// Dispose releases the mmap'd code page. Safe under concurrent Run: the
// refcount protocol defers the actual munmap until the last active Run's
// Exit. See amd64 counterpart / internal/gibbous/jit/amd64/codepage_linux.go.
func (c *nativeCode) Dispose() {
	if c == nil || c.codePage == nil {
		return
	}
	_ = c.codePage.Dispose()
	c.codePage = nil
}

// hostIfaceHeader / dispatchHelper (arch-shared) live in
// translator_native_dispatch.go.

// PreferNative reports whether Compiler should skip shape-spec fast
// paths and route this Proto directly to the native emitter. See amd64
// counterpart for rationale.
func PreferNative(proto *bytecode.Proto) bool {
	if !AnalyzeNative(proto) {
		return false
	}
	c := buildCFG(proto)
	reach := c.reachableBlocks()
	live := 0
	hasBigBodyBB := false
	for id, bb := range c.blocks {
		if !reach[id] {
			continue
		}
		live++
		if id > 0 && bb.endPC-bb.startPC >= 4 {
			hasBigBodyBB = true
		}
	}
	return live >= 2 && hasBigBodyBB
}

// AnalyzeNative reports whether the arm64 native path can handle the Proto.
// Identical acceptance criteria as amd64.
func AnalyzeNative(proto *bytecode.Proto) bool {
	if proto == nil || len(proto.Code) == 0 || len(proto.Code) > maxNativePC+1 {
		return false
	}
	// String-constant LOADK is accepted (issue #69): the per-State
	// privatized proto.Consts already holds the interned MakeGC(TagString,
	// ref) bits, so emitLOADKArm64 bakes a stable imm64 like EQ-K (#56).
	// Safe under the non-moving arena; #12 (copy-compact) would need to
	// enumerate these baked GCRefs. Mirror of amd64.
	if proto.IsVararg {
		return false
	}
	c := buildCFG(proto)
	if !c.isReducible() {
		return false
	}
	reach := c.reachableBlocks()
	for id, bb := range c.blocks {
		if !reach[id] {
			continue
		}
		// Walk real instructions only: nextRealPC steps over CLOSURE's
		// trailing pseudo words (data, not ops — issue #52).
		for pc := bb.startPC; pc < bb.endPC; {
			ins := proto.Code[pc]
			op := bytecode.Op(ins)
			if !opSupported(op) {
				return false
			}
			switch op {
			case bytecode.ADD, bytecode.SUB, bytecode.MUL, bytecode.DIV,
				bytecode.LT, bytecode.LE:
				// Inline arith/compare fast paths require numeric K
				// operands (reg operands get runtime IsNumber guards
				// whose misses ride the exit-reason slow path to
				// host.Arith / host.Compare — issue #37 step 7 restored
				// these after the blanket rejection). Reject Protos
				// whose K would fall through, same gate as amd64.
				if bytecode.B(ins) >= 256 {
					kidx := bytecode.B(ins) - 256
					if kidx < 0 || kidx >= len(proto.Consts) {
						return false
					}
					if !value.IsNumber(value.Value(proto.Consts[kidx])) {
						return false
					}
				}
				if bytecode.C(ins) >= 256 {
					kidx := bytecode.C(ins) - 256
					if kidx < 0 || kidx >= len(proto.Consts) {
						return false
					}
					if !value.IsNumber(value.Value(proto.Consts[kidx])) {
						return false
					}
				}
			case bytecode.EQ:
				// inlineRawEqArm64 handles any 64-bit-comparable K
				// (numeric, nil, bool, or interned string) — same
				// acceptance as amd64 inlineRawEq: string K slots are
				// interned at LoadProgram time (before any promotion),
				// so the boxed bits are stable and ptr-equal ↔
				// string-equal. Only reject out-of-range kidx.
				for _, rk := range [2]int{bytecode.B(ins), bytecode.C(ins)} {
					if rk >= 256 {
						kidx := rk - 256
						if kidx < 0 || kidx >= len(proto.Consts) {
							return false
						}
					}
				}
			case bytecode.CALL:
				// CALL rides the exit-reason path; the dispatcher runs
				// host.CallBaseline which drives the callee to
				// completion synchronously. B=0 (args to top) and C=0
				// (multret) depend on a live `top` the native segment
				// doesn't maintain per-op — reject those forms. Same
				// gate as amd64.
				if bytecode.B(ins) == 0 || bytecode.C(ins) == 0 {
					return false
				}
			case bytecode.TAILCALL:
				// TAILCALL rides the HelperTailCall exit-reason (issue
				// #52). B=0 (args to top) needs a live `top` — reject,
				// mirror of CALL. C is ALWAYS 0 for TAILCALL (luac
				// convention), so no C gate. Run's host arm finishes
				// via the trailing dead RETURN at pc+1 — require it
				// defensively. Same gate as amd64.
				if bytecode.B(ins) == 0 {
					return false
				}
				if pc+1 >= int32(len(proto.Code)) {
					return false
				}
				if ret := proto.Code[pc+1]; bytecode.Op(ret) != bytecode.RETURN ||
					bytecode.B(ret) != 0 {
					return false
				}
			case bytecode.CLOSURE:
				// CLOSURE rides the HelperClosure exit-reason (issue #52).
				// Bx must be in SubNUps range so closurePseudoSkip can
				// step the walks over the trailing pseudo words. Same
				// gate as amd64.
				if bx := bytecode.Bx(ins); bx >= len(proto.SubNUps) {
					return false
				}
				// A BB boundary strictly inside the pseudo run would make
				// the next BB start mid-pseudo and decode data as ops —
				// reject (same gate as amd64, which says where such a
				// boundary comes from).
				if pc+1+closurePseudoSkip(proto, ins) > bb.endPC {
					return false
				}
			case bytecode.GETGLOBAL, bytecode.SETGLOBAL:
				// Only enter native emit when the IC snapshot says
				// NodeHit — the inline fast path is a gen check + fixed
				// node slot access. An un-warmed site would pay an
				// exit-reason round trip per access, which loses to
				// shape-spec / interpreter (amd64 measured a ~14%
				// Transform CallInto regression without this gate).
				if int(pc) >= len(proto.IC) {
					return false
				}
				if proto.IC[pc].Kind != bytecode.ICKindNodeHit {
					return false
				}
			case bytecode.GETTABLE, bytecode.SETTABLE:
				// ArrayHit gets the inline fast path; NodeHit rides the
				// exit-reason slow path (host.GetTable/SetTable are
				// byte-equal to the interpreter's IC path). Un-warmed
				// (None) or meta/megamorphic sites stay on P1 — those
				// would exit on every access. Same gate as amd64.
				if int(pc) >= len(proto.IC) {
					return false
				}
				if k := proto.IC[pc].Kind; k != bytecode.ICKindArrayHit &&
					k != bytecode.ICKindNodeHit {
					return false
				}
			case bytecode.NEWTABLE:
				// NEWTABLE rides the exit-reason path (host allocates).
				// B/C carry Fb-encoded presize hints; the packed arg
				// slots are 9-bit so larger hints would truncate —
				// reject (same as amd64).
				if bytecode.B(ins) >= 256 || bytecode.C(ins) >= 256 {
					return false
				}
			case bytecode.SETLIST:
				// SETLIST rides the exit-reason path (host.SetList runs
				// doSetList). B=0 (fill "to top", needs a live `top`) and
				// C=0 (batch number lives in the NEXT instruction word,
				// which the CFG would misdecode as an op) depend on
				// run-time state the segment can't supply — reject those
				// forms. Same gate as amd64 (mirror of CALL B=0/C=0).
				if bytecode.B(ins) == 0 || bytecode.C(ins) == 0 {
					return false
				}
			}
			pc = nextRealPC(proto, pc)
		}
	}
	// Count RETURNs: single-return Protos use the fast
	// `mov x0, #0; ret` exit + Go-side DoReturn(retA/retB/retPC);
	// multi-return Protos lower each RETURN to a HelperReturn
	// exit-reason (TranslateProtoNative sets codeBufProto.MultiReturn).
	// A Proto without a RETURN or a TAILCALL is not compiled.
	//
	// CALL density gate (mirror of amd64): every CALL is an exit-reason
	// round trip (mmap RET -> Go dispatch -> host.CallBaseline -> mmap
	// reentry) costing roughly 15-25 interpreted ops. On amd64 the
	// measured break-even was totalOps/callCount >= 16; arm64 round-trip
	// cost is the same order (trampoline + dispatch, no reflection), so
	// start from the same threshold and re-measure on hardware when the
	// full op set has landed (issue #40 stage 2 bench pass).
	// Math-intrinsic CALL sites (issue #77) emit inline (FSQRT / FRINTM /
	// ...) not exit-reason round trips, so they must not count toward the
	// CALL-density gate (mirror of the amd64 AnalyzeNative). Frontend
	// recorded the pcs; they still add to totalOps but not callCount.
	var intrinsicCallPC map[int32]bool
	if len(proto.IntrinsicCallPCs) > 0 {
		intrinsicCallPC = make(map[int32]bool, len(proto.IntrinsicCallPCs))
		for _, p := range proto.IntrinsicCallPCs {
			intrinsicCallPC[p] = true
		}
	}
	returnCount := 0
	callCount := 0
	totalOps := 0
	tailCallCount := 0
	// The size of the function and its exits are counted over the blocks
	// its plain edges reach (reachableBlocksByPlainEdges), which is what
	// was reachable before a LOADBOOL's edge went past its test: a function
	// whose bytecode has such a test is sized, and found to have an exit,
	// as it was then. Its calls are those that can run.
	sized := c.reachableBlocksByPlainEdges()
	for id, bb := range c.blocks {
		if !sized[id] {
			continue
		}
		for pc := bb.startPC; pc < bb.endPC; pc = nextRealPC(proto, pc) {
			totalOps++
			switch bytecode.Op(proto.Code[pc]) {
			case bytecode.RETURN:
				returnCount++
			case bytecode.TAILCALL:
				tailCallCount++
			case bytecode.CALL:
				if reach[id] && !intrinsicCallPC[pc] {
					callCount++
				}
			}
		}
	}
	// TAILCALL is also a run-terminating teardown (HelperTailCall — Run
	// finishes Go-side on all three arms), so a proto whose only exits
	// are tail calls (its trailing RETURNs are CFG-unreachable) is fine.
	// Mirror of amd64.
	if returnCount == 0 && tailCallCount == 0 {
		return false
	}
	// CALL density gate — relaxed for seg2seg (issue #50 Spike 5): a
	// segment-to-segment-eligible Proto's recursive/self CALLs dispatch
	// directly into the callee segment with no host round trip, so the
	// amortization argument doesn't apply. Keep the gate otherwise.
	if callCount > 0 && totalOps/callCount < 16 &&
		!(segToSegEnabled && seg2segOpsEligible(proto)) {
		return false
	}
	return true
}

// opSupported: arm64 subset. Ops beyond the original 18-op mmap-safe
// set are added stepwise as the exit-reason protocol port progresses
// (issue #37): GETUPVAL / SETUPVAL landed first (simplest end-to-end
// round trip — never raise, no IC gate). LEN / MOD / POW mirror the
// amd64 acceptance (issue #45 followup): LEN lowers to a HelperLen
// exit-reason and MOD / POW ride the plain HelperArithSlow lowering
// (no inline NEON — the dispatcher re-derives the op from
// proto.Code[pc] and runs host.Arith / host.Len, byte-equal to the
// interpreter). SELF / CONCAT mirror the amd64 acceptance (issue #52):
// both lower to exit-reasons (HelperSelf / HelperConcat — IC-backed
// method lookup / doConcat happen Go-side, may raise), so one
// `obj:method()` or `..` no longer kicks the whole proto off native.
// SETLIST mirrors the amd64 acceptance (issue #68): it lowers to a
// HelperSetList exit-reason (doSetList + safepoint, may raise);
// AnalyzeNative rejects B=0 / C=0 forms. TAILCALL / TFORLOOP / CLOSURE
// / CLOSE complete the sweep (issue #52): all four lower to
// exit-reasons (HelperTailCall terminates the run on the Lua arm like
// HelperReturn; HelperTForLoop passes the continue verdict back through
// exitArg0 like HelperCompareSlow; HelperClosure consumes the upvalue
// pseudo-instructions host-side and the emit loop skips them).
func opSupported(op bytecode.OpCode) bool {
	switch op {
	case bytecode.MOVE, bytecode.LOADK, bytecode.LOADBOOL, bytecode.LOADNIL,
		bytecode.ADD, bytecode.SUB, bytecode.MUL, bytecode.DIV,
		bytecode.MOD, bytecode.POW,
		bytecode.NOT, bytecode.LEN,
		bytecode.EQ, bytecode.LT, bytecode.LE,
		bytecode.TEST, bytecode.TESTSET,
		bytecode.JMP, bytecode.FORPREP, bytecode.FORLOOP,
		bytecode.GETUPVAL, bytecode.SETUPVAL,
		bytecode.CALL, bytecode.TAILCALL,
		bytecode.GETGLOBAL, bytecode.SETGLOBAL,
		bytecode.GETTABLE, bytecode.SETTABLE, bytecode.NEWTABLE,
		bytecode.UNM,
		bytecode.SELF, bytecode.CONCAT, bytecode.SETLIST,
		bytecode.TFORLOOP, bytecode.CLOSURE, bytecode.CLOSE,
		bytecode.RETURN:
		return true
	default:
		return false
	}
}

// TranslateProtoNative is the arm64 entry called from init() to route
// native compile requests through the CFG + emit pipeline.
func TranslateProtoNative(proto *bytecode.Proto, host jit.P4HostState) (*nativeCode, error) {
	if host == nil {
		return nil, errors.New("peroptranslator: nil P4HostState")
	}
	if !AnalyzeNative(proto) {
		return nil, errors.New("peroptranslator: proto not supported by native path")
	}
	c := buildCFG(proto)
	buf := newCodeBuf(len(c.blocks))
	consts := make([]uint64, len(proto.Consts))
	for i, v := range proto.Consts {
		consts[i] = uint64(v)
	}
	icSnap := snapshotProtoIC(proto)
	buf.proto = &codeBufProto{Consts: consts, IC: icSnap}
	// Bake the globals table byte offset for the GETGLOBAL / SETGLOBAL
	// NodeHit inline fast path (same identity-is-stable contract as the
	// amd64 emit and P3 wasm's emitGetGlobal).
	buf.proto.GlobalsTaddr = uint32(host.GlobalsRaw() & 0x0000_FFFF_FFFF_FFFF)
	// Multi-return detection + CALL-site pc collection (mirror of
	// amd64): more than one reachable RETURN switches emitTerminatorArm64
	// to the HelperReturn exit-reason lowering. CALL pcs go into
	// CallSitePCs for the per-site inline cache (issue #50 Spike 1).
	{
		reach := c.reachableBlocks()
		returns := 0
		var callPCs []int32
		for id, bb := range c.blocks {
			if !reach[id] {
				continue
			}
			for pc := bb.startPC; pc < bb.endPC; pc = nextRealPC(proto, pc) {
				switch bytecode.Op(proto.Code[pc]) {
				case bytecode.RETURN:
					returns++
				case bytecode.CALL:
					callPCs = append(callPCs, pc)
				}
			}
		}
		buf.proto.MultiReturn = returns > 1
		buf.proto.CallSitePCs = callPCs
	}

	// Allocate CallIC backing array pre-emit so a future arm64 emit
	// can bake per-site slot addresses as imm64 (mirror of amd64;
	// issue #50 Spike 2). Currently unused by arm64 emit — the
	// segment guard will land after amd64 is proven.
	if n := len(buf.proto.CallSitePCs); n > 0 {
		buf.proto.CallICs = make([]CallIC, n)
	}

	// Prologue: reload X26 = vsBase from jitCtx (X27+off). arm64 doesn't
	// need the amd64 saveGoG dance because X28 = G is permanent on Go
	// arm64 ABIInternal.
	buf.emit(jitarm64.EmitLdrXtFromXnDisp(nil, regX26, regX27,
		uint16(jit.JITContextValueStackBaseOffset)))

	reach := c.reachableBlocks()
	for id, bb := range c.blocks {
		if !reach[id] {
			continue
		}
		if err := buf.bindLabel(id); err != nil {
			return nil, fmt.Errorf("bindLabel BB %d: %w", id, err)
		}
		if err := emitBBArm64(buf, c, bb, id); err != nil {
			return nil, fmt.Errorf("emit BB %d: %w", id, err)
		}
	}
	if err := buf.resolveLabels(); err != nil {
		return nil, fmt.Errorf("resolveLabels: %w", err)
	}
	page, err := jitarm64.MmapCode(buf.bytes)
	if err != nil {
		return nil, err
	}
	NativeCompileCount.Add(1)
	// buf.proto.CallICs was allocated pre-emit.
	return &nativeCode{
		proto:       proto,
		codePage:    page,
		jitCtx:      jit.NewJITContext(),
		host:        host,
		retA:        buf.proto.RetA,
		retB:        buf.proto.RetB,
		retPC:       buf.proto.RetPC,
		callICs:     buf.proto.CallICs,
		callSitePCs: buf.proto.CallSitePCs,
	}, nil
}

func emitBBArm64(buf *codeBuf, c *cfg, bb *basicBlock, bbID int) error {
	code := c.proto.Code
	lastPC := bb.endPC - 1
	if lastPC < bb.startPC {
		return nil
	}
	// Emit straight-line prefix. nextRealPC steps over CLOSURE's
	// trailing pseudo words (data, not ops — issue #52).
	pc := bb.startPC
	for pc < lastPC {
		if err := emitLinearOpArm64(buf, code[pc], pc); err != nil {
			return err
		}
		pc = nextRealPC(c.proto, pc)
	}
	if pc > lastPC {
		// The last real op was a CLOSURE whose pseudo words run to the
		// BB boundary — the "terminator" slot holds a pseudo word, not
		// an op. Bind the CLOSURE's resume entry and fall through to
		// the single successor (mirror of amd64 emitBB).
		if len(bb.succs) != 1 {
			return fmt.Errorf("pseudo-consumed terminator with %d succs at pc %d", len(bb.succs), lastPC)
		}
		emitResumePreludeIfPendingArm64(buf)
		emitJMPArm64Fixup(buf, bb.succs[0])
		return nil
	}
	termIns := code[lastPC]
	return emitTerminatorArm64(buf, c, bb, bbID, termIns, lastPC)
}

func emitLinearOpArm64(buf *codeBuf, ins bytecode.Instruction, pc int32) error {
	emitResumePreludeIfPendingArm64(buf)
	op := bytecode.Op(ins)
	a := uint8(bytecode.A(ins))
	bReg := uint8(bytecode.B(ins))
	bRK := bytecode.B(ins)
	cRK := bytecode.C(ins)
	bx := bytecode.Bx(ins)

	switch op {
	case bytecode.MOVE:
		emitMOVEArm64(buf, a, bReg)
	case bytecode.LOADK:
		if buf.proto == nil || int(bx) >= len(buf.proto.Consts) {
			return fmt.Errorf("LOADK: const idx %d out of range", bx)
		}
		emitLOADKArm64(buf, a, buf.proto.Consts[bx])
	case bytecode.LOADBOOL:
		emitLOADBOOLArm64_valueOnly(buf, a, bReg)
	case bytecode.LOADNIL:
		emitLOADNILArm64(buf, a, bReg)
	case bytecode.GETUPVAL:
		// Issue #50 Spike 5: inline GETUPVAL in-segment so a seg2seg
		// callee never exits mid-segment to fetch an upvalue.
		if inlineGetUpvalEnabled {
			emitGETUPVALInlineArm64(buf, a, bReg)
		} else {
			emitGETUPVALArm64(buf, a, bReg)
		}
	case bytecode.SETUPVAL:
		emitSETUPVALArm64(buf, a, bReg)
	case bytecode.CALL:
		emitCALLArm64(buf, pc, a, bReg, uint8(cRK))
	case bytecode.GETGLOBAL:
		emitGETGLOBALArm64(buf, pc, a, uint16(bx))
	case bytecode.SETGLOBAL:
		emitSETGLOBALArm64(buf, pc, a, uint16(bx))
	case bytecode.GETTABLE:
		emitGETTABLEArm64(buf, pc, a, bReg, cRK)
	case bytecode.SETTABLE:
		emitSETTABLEArm64(buf, pc, a, bRK, cRK)
	case bytecode.NEWTABLE:
		emitNEWTABLEArm64(buf, pc, a, bReg, uint8(cRK))
	case bytecode.UNM:
		emitUNMArm64(buf, pc, a, bReg)
	case bytecode.NOT:
		emitNOTArm64Inline(buf, a, bReg)
	case bytecode.LEN:
		emitLENArm64(buf, pc, a, bReg)
	case bytecode.ADD, bytecode.SUB, bytecode.MUL, bytecode.DIV:
		// Inline NEON fast path; IsNumber guard misses (string
		// coercion / metamethod operands) ride the exit-reason slow
		// path to host.Arith — byte-equal to the interpreter (issue
		// #37 step 7 restores this after the blanket rejection).
		if !inlineArithNEONArm64WithGuard(buf, op, pc, a, bRK, cRK) {
			return fmt.Errorf("emitLinearOpArm64: inline arith failed pc=%d", pc)
		}
	case bytecode.MOD, bytecode.POW:
		// No inline NEON (FMOD/POW have no single-instruction lowering);
		// plain HelperArithSlow exit-reason, mirror of amd64 emitARITH's
		// non-inline shape. The dispatcher re-derives the op from
		// proto.Code[pc].
		emitExitReasonArm64(buf, jit.HelperArithSlow, pc, int32(a), int32(bRK), int32(cRK))
	case bytecode.SELF:
		emitSELFArm64(buf, pc, a, bReg, cRK)
	case bytecode.CONCAT:
		emitCONCATArm64(buf, pc, a, bReg, uint8(cRK))
	case bytecode.SETLIST:
		emitSETLISTArm64(buf, pc, a, bReg, uint8(cRK))
	case bytecode.CLOSURE:
		emitCLOSUREArm64(buf, pc, a, int(bx))
	case bytecode.CLOSE:
		emitCLOSEArm64(buf, pc, a)
	default:
		return fmt.Errorf("emitLinearOpArm64: unsupported op %v at pc %d", op, pc)
	}
	return nil
}

func emitTerminatorArm64(buf *codeBuf, c *cfg, bb *basicBlock, bbID int, ins bytecode.Instruction, pc int32) error {
	emitResumePreludeIfPendingArm64(buf)
	op := bytecode.Op(ins)
	a := uint8(bytecode.A(ins))
	b := uint8(bytecode.B(ins))
	bRK := bytecode.B(ins)
	cRK := bytecode.C(ins)

	switch op {
	case bytecode.RETURN:
		multiRet := buf.proto != nil && buf.proto.MultiReturn
		// Issue #50 Spike 5: dual-semantics RETURN. When running as a
		// segment-to-segment callee (segCallDepth > 0) the RETURN tears
		// the frame down in-segment and rets back into the caller
		// segment, for BOTH single- and multi-return Protos.
		if segToSegEnabled {
			emitReturnDualSemanticsArm64(buf, a, b, pc, multiRet)
			break
		}
		if multiRet {
			// Multi-return Proto (seg2seg off): each RETURN site packs
			// its own (a, b, pc) into a HelperReturn exit-reason.
			emitExitReasonArm64(buf, jit.HelperReturn, pc, int32(a), int32(b), 0)
			buf.pendingResumeOffFixups = buf.pendingResumeOffFixups[:0]
			break
		}
		if buf.proto != nil {
			buf.proto.RetA = int32(a)
			buf.proto.RetB = int32(b)
			buf.proto.RetPC = pc
		}
		// mov x0, #0; ret
		buf.emit(jitarm64.EmitMovXdImm64(nil, 0, 0))
		buf.emit(jitarm64.EmitRet(nil))
	case bytecode.JMP:
		if len(bb.succs) != 1 {
			return fmt.Errorf("JMP with %d succs at pc %d", len(bb.succs), pc)
		}
		if bytecode.SBx(ins) < 0 {
			// Back-edge JMP (while/repeat loop): same airtight-loop
			// class as FORLOOP — route through the fuel guard so a
			// budgeted State keeps its billing cadence (issue #102).
			emitLoopFuelBackEdgeArm64(buf, pc, bb.succs[0])
			break
		}
		emitJMPArm64Fixup(buf, bb.succs[0])
	case bytecode.FORPREP:
		if len(bb.succs) != 1 {
			return fmt.Errorf("FORPREP with %d succs at pc %d", len(bb.succs), pc)
		}
		emitFORPREPArm64Inline(buf, pc, a, bb.succs[0])
	case bytecode.FORLOOP:
		if len(bb.succs) != 2 {
			return fmt.Errorf("FORLOOP with %d succs at pc %d", len(bb.succs), pc)
		}
		emitFORLOOPArm64Inline(buf, pc, a, bb.succs[0], bb.succs[1])
	case bytecode.LT, bytecode.LE:
		if len(bb.succs) != 2 {
			return fmt.Errorf("%v with %d succs at pc %d", op, len(bb.succs), pc)
		}
		if !inlineNumericCompareArm64(buf, op, pc, a, bRK, cRK, bb.succs[0], bb.succs[1]) {
			return fmt.Errorf("emitTerminatorArm64: inline compare failed pc=%d", pc)
		}
	case bytecode.EQ:
		if len(bb.succs) != 2 {
			return fmt.Errorf("EQ with %d succs at pc %d", len(bb.succs), pc)
		}
		if !inlineRawEqArm64(buf, pc, a, bRK, cRK, bb.succs[0], bb.succs[1]) {
			return fmt.Errorf("emitTerminatorArm64: inline EQ failed pc=%d", pc)
		}
	case bytecode.TEST:
		if len(bb.succs) != 2 {
			return fmt.Errorf("TEST with %d succs at pc %d", len(bb.succs), pc)
		}
		emitTESTArm64Inline(buf, a, uint8(bytecode.C(ins)), bb.succs[0], bb.succs[1])
	case bytecode.TESTSET:
		if len(bb.succs) != 2 {
			return fmt.Errorf("TESTSET with %d succs at pc %d", len(bb.succs), pc)
		}
		emitTESTSETArm64Inline(buf, a, b, uint8(bytecode.C(ins)), bb.succs[0], bb.succs[1])
	case bytecode.LOADBOOL:
		emitLOADBOOLArm64_valueOnly(buf, a, b)
		if len(bb.succs) != 1 {
			return fmt.Errorf("LOADBOOL terminator with %d succs at pc %d", len(bb.succs), pc)
		}
		// The edge may pass a TESTSET of the loaded register
		// (loadBoolContinuation); its store is done here.
		if _, set := loadBoolContinuation(c.proto.Code, pc); set >= 0 {
			emitLOADBOOLArm64_valueOnly(buf, uint8(set), b)
		}
		emitJMPArm64Fixup(buf, bb.succs[0])
	case bytecode.TAILCALL:
		// Issue #112: mono self-tail-call loops in-segment (mirror of
		// amd64); guard miss / other callees terminate the run via the
		// HelperTailCall exit-reason (issue #52): Run's arm finishes
		// Go-side on all three host.TailCall arms. No successor jump,
		// no resume reentry — the trailing RETURN BB stays
		// CFG-unreachable and unemitted.
		emitSelfTailCallLoopArm64(buf, c.proto, pc, a, b)
		emitTAILCALLArm64(buf, pc, a, b, uint8(cRK))
	case bytecode.TFORLOOP:
		if len(bb.succs) != 2 {
			return fmt.Errorf("TFORLOOP with %d succs at pc %d", len(bb.succs), pc)
		}
		// linkSuccs: succs[0] = pc+1 (the back-edge JMP), succs[1] = pc+2
		// (exit past the JMP).
		emitTFORLOOPArm64(buf, pc, a, uint8(cRK), bb.succs[0], bb.succs[1])
	default:
		if err := emitLinearOpArm64(buf, ins, pc); err != nil {
			return err
		}
		if len(bb.succs) == 1 {
			emitJMPArm64Fixup(buf, bb.succs[0])
		}
	}
	return nil
}

// emitJMPArm64Fixup emits an unconditional B with a rel26 fixup.
func emitJMPArm64Fixup(buf *codeBuf, targetBB int) {
	patchOff := buf.pos()
	// Placeholder: b #0 (encoding 0x14000000)
	buf.emit([]byte{0x00, 0x00, 0x00, 0x14})
	buf.addFixupKind(patchOff, buf.pos(), targetBB, fixupKindArm64B26)
}

// inlineArithNEONArm64WithGuard emits inline NEON arith with an
// IsNumber guard on each reg operand. Guard fail rides the exit-reason
// slow path (HelperArithSlow → host.Arith — byte-equal coercion /
// __add semantics; issue #37 step 7 replaced the old `mov X0,#1; ret`
// generic-error exit that forced AnalyzeNative to reject arith
// entirely).
//
// Layout (K-K falls through to inlineArithNEONArm64 with no guard):
//
//	[guard-B]            ldr X0, [X26+B*8]
//	                     mov X4, qNanBoxBase (16B)
//	                     cmp X0, X4
//	                     b.hs slow
//	[guard-C]            same pattern, only if c is reg
//	<inline NEON body>   ldr / fmov / fadd/... / fmov X0,D0 / str
//	b done
//	slow:                <exit-reason HelperArithSlow>
//	done:                (next op binds the resume prelude)
//
// No NaN result guard is needed on arm64 (unlike amd64's SSE, which
// generates the negative "real indefinite" 0xFFF8... that aliases the
// tag space): AArch64 generated NaNs are the positive default NaN
// (0x7FF8...), and NaN propagation preserves the input operand — the
// value world only holds canonical positive NaNs, so the fast path
// can't produce a tag-space-aliasing result.
//
// Reg operands go through the guard; K operands are always numeric
// (AnalyzeNative rejected non-numeric K).
func inlineArithNEONArm64WithGuard(cb *codeBuf, op bytecode.OpCode, pc int32, a uint8, b, c int) bool {
	// K-K shape: no guard, no exit path, direct inline.
	if b >= 256 && c >= 256 {
		return inlineArithNEONArm64(cb, op, a, b, c)
	}

	// Record guard b.hs offsets so we can patch them once slow_off known.
	var guardFixups []int32
	emitRegNumberGuardArm64 := func(reg int) {
		if reg >= 256 {
			return
		}
		// ldr X0, [X26 + reg*8]
		cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(reg)*8))
		// mov X4, qNanBoxBase (16B): any raw uint64 >= this constant is
		// a tagged non-number.
		cb.emit(jitarm64.EmitMovXdImm64(nil, 4, 0xFFF8_0000_0000_0000))
		// cmp X0, X4
		cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 4))
		// b.hs slow (placeholder imm19=0, patched later)
		guardFixups = append(guardFixups, cb.pos())
		cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondHS, 0))
	}
	emitRegNumberGuardArm64(b)
	emitRegNumberGuardArm64(c)

	// Fast-path body (mirrors inlineArithNEONArm64 without the return
	// value, since we've already committed to the fast path).
	if !inlineLoadOperandToDArm64(cb, 0, b) {
		return false
	}
	if !inlineLoadOperandToDArm64(cb, 1, c) {
		return false
	}
	switch op {
	case bytecode.ADD:
		cb.emit(jitarm64.EmitFaddDdDnDm(nil, 0, 0, 1))
	case bytecode.SUB:
		cb.emit(jitarm64.EmitFsubDdDnDm(nil, 0, 0, 1))
	case bytecode.MUL:
		cb.emit(jitarm64.EmitFmulDdDnDm(nil, 0, 0, 1))
	case bytecode.DIV:
		cb.emit(jitarm64.EmitFdivDdDnDm(nil, 0, 0, 1))
	default:
		return false
	}
	cb.emit(jitarm64.EmitFmovXdFromDn(nil, 0, 0))
	cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 0, regX26, uint16(a)*8))

	// b done (skip slow block on success).
	bDoneOff := cb.pos()
	cb.emit([]byte{0x00, 0x00, 0x00, 0x14})

	// slow: exit-reason to host.Arith (the dispatcher re-derives the op
	// from proto.Code[pc]; resume binds at the next op's prelude).
	slowOff := cb.pos()
	for _, po := range guardFixups {
		patchBCondArm64(cb, po, slowOff)
	}
	// Seg2seg callee deopt: an arith guard miss while running as a
	// segment-to-segment callee (segCallDepth>0) unwinds the call chain
	// instead of exiting to host.Arith mid-segment (issue #50 Spike 5).
	emitSegCallDeoptGuardArm64(cb)
	emitExitReasonArm64(cb, jit.HelperArithSlow, pc, int32(a), int32(b), int32(c))

	// done:
	patchArm64B26(cb, bDoneOff, cb.pos())
	return true
}

// inlineArithNEONArm64 emits inline NEON double-precision arith for
// ADD/SUB/MUL/DIV. Supports reg-reg / reg-K / K-reg / K-K when K is
// numeric. Sequence per operand:
//
//	<load B to D0>   ; ldr Xt, [X26+B*8]; fmov D0, Xt   (or) movz X0, K; fmov D0, X0
//	<load C to D1>   ; ditto to D1
//	fADD/FSUB/... D0, D0, D1
//	fmov X0, D0
//	str X0, [X26+A*8]
//
// Returns true on success.
func inlineArithNEONArm64(cb *codeBuf, op bytecode.OpCode, a uint8, b, c int) bool {
	if !inlineLoadOperandToDArm64(cb, 0, b) {
		return false
	}
	if !inlineLoadOperandToDArm64(cb, 1, c) {
		return false
	}
	switch op {
	case bytecode.ADD:
		cb.emit(jitarm64.EmitFaddDdDnDm(nil, 0, 0, 1))
	case bytecode.SUB:
		cb.emit(jitarm64.EmitFsubDdDnDm(nil, 0, 0, 1))
	case bytecode.MUL:
		cb.emit(jitarm64.EmitFmulDdDnDm(nil, 0, 0, 1))
	case bytecode.DIV:
		cb.emit(jitarm64.EmitFdivDdDnDm(nil, 0, 0, 1))
	default:
		return false
	}
	// fmov X0, D0
	cb.emit(jitarm64.EmitFmovXdFromDn(nil, 0, 0))
	// str X0, [X26 + A*8]
	cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 0, regX26, uint16(a)*8))
	return true
}

// inlineLoadOperandToDArm64 loads RK operand into Dd. reg -> ldr X0 +
// fmov Dd, X0. K -> movz X0, imm64 + fmov Dd, X0.
func inlineLoadOperandToDArm64(cb *codeBuf, dd uint8, rk int) bool {
	if rk < 256 {
		// ldr Xt=0, [X26+rk*8]; fmov Dd, X0
		cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(rk)*8))
		cb.emit(jitarm64.EmitFmovDdFromXn(nil, dd, 0))
		return true
	}
	kidx := rk - 256
	if cb.proto == nil || kidx < 0 || kidx >= len(cb.proto.Consts) {
		return false
	}
	kbits := cb.proto.Consts[kidx]
	if !value.IsNumber(value.Value(kbits)) {
		return false
	}
	// mov X0, imm64 (4 instr movz+movk×3); fmov Dd, X0
	cb.emit(jitarm64.EmitMovXdImm64(nil, 0, kbits))
	cb.emit(jitarm64.EmitFmovDdFromXn(nil, dd, 0))
	return true
}

// inlineNumericCompareArm64 emits guarded inline FCMPE + B.cond for
// LT/LE. Semantics: cond = (RK(B) op RK(C)); if cond != A then pc++
// (succSkip); else fall through to JMP target (succExec).
//
// Reg operands get IsNumber guards; guard misses (string ordering /
// __lt / __le metamethods) ride the exit-reason slow path to
// host.Compare, whose packed result bit0 is handed back through
// exitArg0 and branched on in the in-segment resume block (issue #37
// step 7 — this replaced the blanket AnalyzeNative rejection).
//
// FCMPE flags after `fcmpe Dn, Dm`:
//   - ordered:   N=1 iff Dn < Dm, Z=1 iff Dn == Dm
//   - unordered: {N=0, Z=0, C=1, V=1} (NaN operand)
//
// Lua: a NaN operand makes LT/LE false, so the branch condition must
// treat unordered as cond=false. The signed integer condition codes
// (GE/LT/GT/LE) get unordered WRONG (LT: N!=V is true for {N=0,V=1});
// the FP-safe codes below resolve unordered to the correct successor
// with no extra branch:
//
//	LT + A=1: exec when B<C        -> CondMI (N=1;    unordered false)
//	LT + A=0: exec when NOT(B<C)   -> CondPL (N=0;    unordered true)
//	LE + A=1: exec when B<=C       -> CondLS (C=0|Z=1; unordered false)
//	LE + A=0: exec when NOT(B<=C)  -> CondHI (C=1&Z=0; unordered true)
func inlineNumericCompareArm64(cb *codeBuf, op bytecode.OpCode, pc int32, a uint8, b, c int, succExec, succSkip int) bool {
	if op != bytecode.LT && op != bytecode.LE {
		return false
	}
	// K operands must be numeric (AnalyzeNative enforces; double-check
	// so a stale gate can't emit a bogus imm compare).
	for _, rk := range [2]int{b, c} {
		if rk >= 256 {
			kidx := rk - 256
			if cb.proto == nil || kidx < 0 || kidx >= len(cb.proto.Consts) {
				return false
			}
			if !value.IsNumber(value.Value(cb.proto.Consts[kidx])) {
				return false
			}
		}
	}
	// IsNumber guards for reg operands.
	var guardFixups []int32
	emitRegNumberGuard := func(reg int) {
		if reg >= 256 {
			return
		}
		cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(reg)*8))
		cb.emit(jitarm64.EmitMovXdImm64(nil, 4, qNanBoxBaseArm64))
		cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 4))
		guardFixups = append(guardFixups, cb.pos())
		cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondHS, 0))
	}
	emitRegNumberGuard(b)
	emitRegNumberGuard(c)

	if !inlineLoadOperandToDArm64(cb, 0, b) {
		return false
	}
	if !inlineLoadOperandToDArm64(cb, 1, c) {
		return false
	}
	// fcmpe D0, D1
	cb.emit(jitarm64.EmitFcmpeDnDm(nil, 0, 1))
	var cond uint8
	switch op {
	case bytecode.LT:
		if a == 0 {
			cond = jitarm64.CondPL
		} else {
			cond = jitarm64.CondMI
		}
	case bytecode.LE:
		if a == 0 {
			cond = jitarm64.CondHI
		} else {
			cond = jitarm64.CondLS
		}
	}
	// B.<cond> <succExec>  (placeholder imm19=0)
	patchOff := cb.pos()
	cb.emit(jitarm64.EmitBCond(nil, cond, 0))
	cb.addFixupKind(patchOff, cb.pos(), succExec, fixupKindArm64Cond)
	// B <succSkip>
	emitJMPArm64Fixup(cb, succSkip)

	// Slow block: guard misses land here.
	if len(guardFixups) > 0 {
		slowOff := cb.pos()
		for _, po := range guardFixups {
			patchBCondArm64(cb, po, slowOff)
		}
		emitCompareExitTailArm64(cb, op, pc, a, b, c, succExec, succSkip)
	}
	return true
}

// emitNOTArm64Inline emits R(A) := not R(B) inline (no shim).
//
// Lua truthiness: only nil and false are falsy; everything else truthy.
// Value encoding: value.Nil and value.False are specific NaN-box bits;
// need to check `R(B) == Nil || R(B) == False`.
//
// Sequence:
//
//	ldr X0, [X26 + B*8]           ; load R(B)
//	mov X1, #value.Nil            ; imm64 (4 instr)
//	cmp X0, X1
//	b.eq  isFalsy                 ; +N to isFalsy label
//	mov X1, #value.False          ; imm64
//	cmp X0, X1
//	b.ne  notFalsy                ; skip past True store
//	isFalsy:
//	mov X0, #value.True
//	b   done
//	notFalsy:
//	mov X0, #value.False
//	done:
//	str X0, [X26 + A*8]
//
// Layout gets tricky because imm64 movz+3xmovk = 16 bytes each. Use
// forward-branch-then-back approach:
//
//	Load R(B) -> X0
//	Compare X0 with Nil (via imm64 in X1); if equal -> X0 = True, done
//	Compare X0 with False; if equal -> X0 = True, done
//	Else X0 = False
//	Store X0 back
//
// This is ~48 bytes. Not tiny but no shim call.
func emitNOTArm64Inline(cb *codeBuf, a, b uint8) {
	nilBits := uint64(value.Nil)
	falseBits := uint64(value.False)
	trueBits := uint64(value.True)

	// ldr X0, [X26 + B*8]
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(b)*8))
	// Assume falsy; will overwrite if turns out to be truthy.
	// mov X2, #True (16 bytes)
	cb.emit(jitarm64.EmitMovXdImm64(nil, 2, trueBits))
	// mov X3, #False (16 bytes)
	cb.emit(jitarm64.EmitMovXdImm64(nil, 3, falseBits))
	// mov X4, #Nil (16 bytes)
	cb.emit(jitarm64.EmitMovXdImm64(nil, 4, nilBits))

	// cmp X0, X4 (nil)
	cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 4))
	// b.eq +N (skip false-compare and store nil-case-true directly)
	// Layout:
	//   [pos0] b.eq +M  -> jump to `mov X0, X2; str; end`
	//   [pos1] cmp X0, X3 (false)
	//   [pos2] b.eq +K  -> jump to `mov X0, X2; str; end`
	//   [pos3] mov X0, X3          ; not-falsy result = False (which we
	//                                already have in X3)
	//   [pos4] b +L to end
	//   [pos5] mov X0, X2          ; falsy result = True
	//   [pos6] end: str X0, [X26+A*8]
	//
	// Fixed 4-byte instructions make offsets predictable.

	// Save the position to patch b.eq later.
	beq1Off := int32(len(cb.bytes))
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0)) // placeholder

	// cmp X0, X3 (false)
	cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 3))
	beq2Off := int32(len(cb.bytes))
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0)) // placeholder

	// Truthy path: R(A) := False (X3 already holds False)
	// mov X0, X3
	cb.emit(jitarm64.EmitMovXdFromXn(nil, 0, 3))
	// b +to_end
	bEndOff := int32(len(cb.bytes))
	cb.emit([]byte{0x00, 0x00, 0x00, 0x14}) // placeholder b

	// Falsy path: R(A) := True (X2 holds True)
	falsyLabelOff := int32(len(cb.bytes))
	cb.emit(jitarm64.EmitMovXdFromXn(nil, 0, 2))

	// End: store back.
	endLabelOff := int32(len(cb.bytes))
	cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 0, regX26, uint16(a)*8))

	// Patch fixups.
	// b.eq (nil case) -> falsyLabelOff
	{
		wordDisp := (falsyLabelOff - beq1Off) / 4
		insn := uint32(cb.bytes[beq1Off]) | uint32(cb.bytes[beq1Off+1])<<8 |
			uint32(cb.bytes[beq1Off+2])<<16 | uint32(cb.bytes[beq1Off+3])<<24
		insn &= 0xFF00001F
		insn |= (uint32(wordDisp) & 0x7FFFF) << 5
		cb.bytes[beq1Off] = byte(insn)
		cb.bytes[beq1Off+1] = byte(insn >> 8)
		cb.bytes[beq1Off+2] = byte(insn >> 16)
		cb.bytes[beq1Off+3] = byte(insn >> 24)
	}
	// b.eq (false case) -> falsyLabelOff
	{
		wordDisp := (falsyLabelOff - beq2Off) / 4
		insn := uint32(cb.bytes[beq2Off]) | uint32(cb.bytes[beq2Off+1])<<8 |
			uint32(cb.bytes[beq2Off+2])<<16 | uint32(cb.bytes[beq2Off+3])<<24
		insn &= 0xFF00001F
		insn |= (uint32(wordDisp) & 0x7FFFF) << 5
		cb.bytes[beq2Off] = byte(insn)
		cb.bytes[beq2Off+1] = byte(insn >> 8)
		cb.bytes[beq2Off+2] = byte(insn >> 16)
		cb.bytes[beq2Off+3] = byte(insn >> 24)
	}
	// b (falsy skip) -> endLabelOff
	{
		wordDisp := (endLabelOff - bEndOff) / 4
		insn := uint32(0x14000000) | (uint32(wordDisp) & 0x03FFFFFF)
		cb.bytes[bEndOff] = byte(insn)
		cb.bytes[bEndOff+1] = byte(insn >> 8)
		cb.bytes[bEndOff+2] = byte(insn >> 16)
		cb.bytes[bEndOff+3] = byte(insn >> 24)
	}
}

// emitFORPREPArm64Inline emits inline FORPREP with IsNumber guards
// (issue #78; arm64 mirror of the amd64 emitFORPREP): guard R(A),
// R(A+1), R(A+2) as numbers, then R(A) := R(A) - R(A+2) and jump to
// the FORLOOP block. A guard miss exits via HelperForPrep, whose host
// side performs PUC 5.1 coercion-then-error and normalizes the slots;
// the resume re-jumps to the FORLOOP block. Without the guards a
// non-number limit's NaN-box was consumed as a NaN double and the
// loop exited zero-iteration without the interpreter's error.
func emitFORPREPArm64Inline(cb *codeBuf, pc int32, a uint8, targetBB int) {
	// IsNumber guards on R(A), R(A+1), R(A+2): raw >= qNanBoxBase
	// (unsigned) means tagged non-number -> slow.
	var guardFixups []int32
	for _, reg := range []uint8{a, a + 1, a + 2} {
		cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(reg)*8))
		cb.emit(jitarm64.EmitMovXdImm64(nil, 4, qNanBoxBaseArm64))
		cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 4))
		guardFixups = append(guardFixups, cb.pos())
		cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondHS, 0))
	}
	// ldr X0, [X26 + A*8]     (index)
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(a)*8))
	// fmov D0, X0
	cb.emit(jitarm64.EmitFmovDdFromXn(nil, 0, 0))
	// ldr X0, [X26 + (A+2)*8] (step)
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(a+2)*8))
	// fmov D1, X0
	cb.emit(jitarm64.EmitFmovDdFromXn(nil, 1, 0))
	// fsub D0, D0, D1
	cb.emit(jitarm64.EmitFsubDdDnDm(nil, 0, 0, 1))
	// fmov X0, D0
	cb.emit(jitarm64.EmitFmovXdFromDn(nil, 0, 0))
	// str X0, [X26 + A*8]
	cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 0, regX26, uint16(a)*8))
	// b targetBB (rel26 fixup)
	emitJMPArm64Fixup(cb, targetBB)

	// Slow block: guard misses land here.
	slowOff := cb.pos()
	for _, po := range guardFixups {
		patchBCondArm64(cb, po, slowOff)
	}
	// Seg2seg callee: deopt-redo (host.ForPrep either raises — no
	// partial state — or the whole call redoes on the baseline).
	emitSegCallDeoptGuardArm64(cb)
	emitExitReasonArm64(cb, jit.HelperForPrep, pc, int32(a), 0, 0)
	// Resume: host.ForPrep normalized the slots; jump to FORLOOP.
	// FORPREP is a terminator, so the only pending fixup is ours.
	emitResumePreludeIfPendingArm64(cb)
	emitJMPArm64Fixup(cb, targetBB)
}

// emitLoopFuelBackEdgeArm64 emits the issue #102 loop back-edge fuel
// guard followed by the back-edge jump (mirror of the amd64
// emitLoopFuelBackEdge — see its doc for the design rationale):
//
//	ldr  w16, [x27, #loopFuelOff]
//	sub  w16, w16, #1
//	str  w16, [x27, #loopFuelOff]
//	cbnz w16, succBack             ; fuel remaining — take the back edge
//	<seg2seg deopt guard>          ; callee: deopt-redo, never exit mid-seg
//	<exit-reason HelperLoopFuel>   ; host.LoopPreempt bills+refills+checks
//	resume: ldr x26, [x27+vsBaseOff]
//	b succBack
func emitLoopFuelBackEdgeArm64(cb *codeBuf, pc int32, succBack int) {
	cb.emit(jitarm64.EmitLdrWtFromXnDisp(nil, 16, regX27,
		uint16(jit.JITContextLoopFuelOffset)))
	cb.emit(jitarm64.EmitSubXdImm12(nil, 16, 16, 1))
	cb.emit(jitarm64.EmitStrWtToXnDisp(nil, 16, regX27,
		uint16(jit.JITContextLoopFuelOffset)))
	// cbnz w16, succBack (rel19 fixup — resolveLabels' fixupKindArm64Cond
	// patches bits 5..23, the shared imm19 slot of B.cond/CBZ/CBNZ).
	cbnzOff := cb.pos()
	cb.emit(jitarm64.EmitCbnzW(nil, 16, 0))
	cb.addFixupKind(cbnzOff, cbnzOff+4, succBack, fixupKindArm64Cond)
	// Fuel exhausted.
	emitSegCallDeoptGuardArm64(cb)
	emitExitReasonArm64(cb, jit.HelperLoopFuel, pc, 0, 0, 0)
	// Resume: LoopPreempt refilled; take the back edge. The terminator
	// prelude cleared earlier pendings, so the only pending fixup is ours.
	emitResumePreludeIfPendingArm64(cb)
	emitJMPArm64Fixup(cb, succBack)
}

// emitFORLOOPArm64Inline emits inline FORLOOP back-edge (mirror of
// amd64 emitFORLOOP).
//
// Semantics:
//
//	R(A) += R(A+2)
//	if step > 0: cond = R(A) <= R(A+1)
//	else:        cond = R(A) >= R(A+1)
//	if cond: R(A+3) := R(A); jmp fuel   ; issue #102 back-edge fuel guard
//	else:    jmp succOut
//
// arm64 encoding: fixed-4-byte instructions. Layout is straightforward
// forward-branch on inequality.
func emitFORLOOPArm64Inline(cb *codeBuf, pc int32, a uint8, succBack, succOut int) {
	// ldr X0, [X26 + A*8]; fmov D0, X0        ; D0 = idx
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(a)*8))
	cb.emit(jitarm64.EmitFmovDdFromXn(nil, 0, 0))
	// ldr X0, [X26 + (A+2)*8]; fmov D2, X0    ; D2 = step
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(a+2)*8))
	cb.emit(jitarm64.EmitFmovDdFromXn(nil, 2, 0))
	// fadd D0, D0, D2
	cb.emit(jitarm64.EmitFaddDdDnDm(nil, 0, 0, 2))
	// fmov X0, D0; str X0, [X26+A*8]          ; write back idx
	cb.emit(jitarm64.EmitFmovXdFromDn(nil, 0, 0))
	cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 0, regX26, uint16(a)*8))
	// ldr X0, [X26 + (A+1)*8]; fmov D1, X0    ; D1 = limit
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(a+1)*8))
	cb.emit(jitarm64.EmitFmovDdFromXn(nil, 1, 0))
	// mov X3, #0; fmov D3, X3                 ; D3 = 0
	cb.emit(jitarm64.EmitMovXdImm64(nil, 3, 0))
	cb.emit(jitarm64.EmitFmovDdFromXn(nil, 3, 3))
	// fcmpe D2, D3                            ; step vs 0
	cb.emit(jitarm64.EmitFcmpeDnDm(nil, 2, 3))
	// b.gt stepPositive
	//
	// Layout (each instruction is 4 bytes):
	//
	//   [pos_A]  b.gt +N     (to stepPositive)
	//   step<=0 block:
	//   [pos_A + 4]  fcmpe D0, D1
	//   [pos_A + 8]  b.ge condTrue
	//   [pos_A +12]  b     condFalse
	//   stepPositive:
	//   [pos_A +16]  fcmpe D1, D0    ; note: compare limit vs idx
	//   [pos_A +20]  b.ge condTrue
	//   [pos_A +24]  b     condFalse
	//   condTrue:
	//   [pos_A +28]  fmov X0, D0
	//   [pos_A +32]  str X0, [X26 + (A+3)*8]
	//   [pos_A +36]  b fuel (static +8: skip condFalse)
	//   condFalse:
	//   [pos_A +40]  b succOut (rel26 fixup)
	//   fuel:
	//   [pos_A +44]  <emitLoopFuelBackEdgeArm64>  ; issue #102: dec fuel,
	//                cbnz succBack, else HelperLoopFuel round trip

	posA := int32(len(cb.bytes))
	// b.gt +4 -> stepPositive (pos_A+16). wordDisp = (16-0)/4 = 4.
	// b.cond imm19 field = wordDisp = 4.
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondGT, 4))
	// step<=0 block:
	// fcmpe D0, D1
	cb.emit(jitarm64.EmitFcmpeDnDm(nil, 0, 1))
	// b.ge +N -> condTrue (pos_A+28). Current PC (after emit) = pos_A+8;
	// but for b.cond, imm19 = (target - PC_of_b.cond) / 4 = (28 - 8)/4 = 5.
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondGE, 5))
	// b -> condFalse (pos_A+40). PC_of_b = pos_A+12. imm26 = (40-12)/4 = 7.
	cb.emit([]byte{0x07, 0x00, 0x00, 0x14})
	// stepPositive:
	// fcmpe D1, D0
	cb.emit(jitarm64.EmitFcmpeDnDm(nil, 1, 0))
	// b.ge +N -> condTrue (pos_A+28). PC_of_b.cond = pos_A+20. imm19 = (28-20)/4 = 2.
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondGE, 2))
	// b -> condFalse (pos_A+40). PC = pos_A+24. imm26 = (40-24)/4 = 4.
	cb.emit([]byte{0x04, 0x00, 0x00, 0x14})
	// condTrue:
	// fmov X0, D0
	cb.emit(jitarm64.EmitFmovXdFromDn(nil, 0, 0))
	// str X0, [X26 + (A+3)*8]
	cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 0, regX26, uint16(a+3)*8))
	// b fuel (static +2 words: skip condFalse's single b). The back edge
	// itself is taken inside emitLoopFuelBackEdgeArm64 — via its cbnz on
	// the fuel decrement (issue #102).
	cb.emit([]byte{0x02, 0x00, 0x00, 0x14})
	// condFalse:
	outOff := int32(len(cb.bytes))
	cb.emit([]byte{0x00, 0x00, 0x00, 0x14})
	cb.addFixupKind(outOff, outOff+4, succOut, fixupKindArm64B26)
	_ = posA
	// fuel: dec loopFuel; cbnz succBack; exhausted -> HelperLoopFuel.
	emitLoopFuelBackEdgeArm64(cb, pc, succBack)
}

// inlineRawEqArm64 emits inline 64-bit bit-equality for EQ. Semantics
// same as amd64 inlineRawEq: if types differ, false; same-type
// primitives are bit-equal; GCRef types compare by pointer identity
// (strings are interned so ptr-equal ↔ string-equal). Two registers
// whose bits differ may still have an __eq to run when both are tables
// or both userdata; that form ends in emitEqMetamethodCheckArm64. A K
// operand is never a table or a userdata, so the forms with one need no
// such check. K operands bake the boxed constant as a
// mov imm64 (string K slots were interned at LoadProgram time, before
// promotion, so the bits are stable). Returns false only when a K
// index is out of range (AnalyzeNative already rejected those).
func inlineRawEqArm64(cb *codeBuf, pc int32, a uint8, b, c int, succExec, succSkip int) bool {
	// Two IEEE exceptions break the raw-bit rule for numbers (issue
	// #103; mirror of amd64 inlineRawEq):
	//   - NaN: the value world canonicalizes every NaN to the single
	//     canonNaN bit pattern, so two NaN operands are bit-identical —
	//     yet PUC's luai_numeq says NaN == NaN is FALSE.
	//   - Negative zero: -0.0 and +0.0 differ in bits but compare EQUAL.
	// Each check is emitted only when a K operand doesn't already rule
	// it out (see the amd64 doc for the skip conditions).
	needNaN := true  // equal bits could be canonNaN
	needZero := true // differing bits could be a +/-0 pair
	for _, rk := range [2]int{b, c} {
		if rk >= 256 {
			kidx := rk - 256
			if cb.proto == nil || kidx < 0 || kidx >= len(cb.proto.Consts) {
				return false
			}
			if cb.proto.Consts[kidx] != value.CanonNaN() {
				needNaN = false
			}
			if cb.proto.Consts[kidx]<<1 != 0 {
				needZero = false
			}
		}
	}
	// Load RK(B) into X0.
	if b < 256 {
		// ldr X0, [X26 + B*8]
		cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(b)*8))
	} else {
		cb.emit(jitarm64.EmitMovXdImm64(nil, 0, cb.proto.Consts[b-256]))
	}
	// Load RK(C) into X1.
	if c < 256 {
		// ldr X1, [X26 + C*8]
		cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 1, regX26, uint16(c)*8))
	} else {
		cb.emit(jitarm64.EmitMovXdImm64(nil, 1, cb.proto.Consts[c-256]))
	}
	// cmp X0, X1
	cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 1))
	if !needNaN && !needZero {
		// Fast two-branch form: raw bit equality is exact.
		// Branch to succExec when condition matches A.
		//   A=0: match when NOT(B==C) -> CondNE (0x1)
		//   A=1: match when B==C      -> CondEQ (0x0)
		var cond uint8
		if a == 0 {
			cond = jitarm64.CondNE
		} else {
			cond = jitarm64.CondEQ
		}
		patchOff := cb.pos()
		cb.emit(jitarm64.EmitBCond(nil, cond, 0))
		cb.addFixupKind(patchOff, cb.pos(), succExec, fixupKindArm64Cond)
		emitJMPArm64Fixup(cb, succSkip)
		return true
	}
	// IEEE-aware form. condTrue/condFalse successors by A.
	condTrue, condFalse := succExec, succSkip
	if a == 0 {
		condTrue, condFalse = succSkip, succExec
	}
	if needNaN {
		// b.ne differ (local forward, patched below)
		differPatch := cb.pos()
		cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondNE, 0))
		// Equal bits — condition false anyway if the value is canonNaN:
		// mov X4, canonNaN; cmp X0, X4; b.eq condFalse
		cb.emit(jitarm64.EmitMovXdImm64(nil, 4, value.CanonNaN()))
		cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 4))
		po := cb.pos()
		cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0))
		cb.addFixupKind(po, cb.pos(), condFalse, fixupKindArm64Cond)
		// Bits equal, not NaN -> condition true.
		emitJMPArm64Fixup(cb, condTrue)
		// differ:
		patchBCondArm64(cb, differPatch, cb.pos())
	} else {
		// b.eq condTrue (equal bits are exact when NaN is ruled out)
		po := cb.pos()
		cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0))
		cb.addFixupKind(po, cb.pos(), condTrue, fixupKindArm64Cond)
	}
	if needZero {
		// Differing bits — still equal iff both are +/-0 (OR of the
		// raw operands shifted left by one is zero: at most the sign
		// bit set). orr X4, X0, X1; lsl X4, X4, #1; cbz X4 -> condTrue.
		cb.emit(jitarm64.EmitOrrXdXnXm(nil, 4, 0, 1))
		cb.emit(jitarm64.EmitLslXdImm6(nil, 4, 4, 1))
		po := cb.pos()
		cb.emit(jitarm64.EmitCbzX(nil, 4, 0))
		cb.addFixupKind(po, cb.pos(), condTrue, fixupKindArm64Cond)
	}
	if b < 256 && c < 256 {
		emitEqMetamethodCheckArm64(cb, pc, a, b, c, succExec, succSkip, condFalse)
		return true
	}
	emitJMPArm64Fixup(cb, condFalse)
	return true
}

// emitEqMetamethodCheckArm64 finishes the differing-bits path of a
// register-register EQ (mirror of amd64's emitEqMetamethodCheck). X0
// and X1 hold R(B) and R(C), known not to be raw-equal. It branches to
// condFalse unless both are tables, or both userdata, and each has a
// metatable; in that case it emits the HelperCompareSlow exit tail,
// whose host.Compare looks __eq up and calls it.
//
//	mov  x4, TagTable<<48
//	cmp  x0, x4
//	b.lo condFalse            ; number, nil, boolean, light userdata, string
//	lsr  x4, x0, #48
//	lsr  x10, x1, #48
//	cmp  x4, x10
//	b.ne condFalse            ; the two tags differ
//	movz w10, #1
//	and  x10, x4, x10
//	cbnz w10, condFalse       ; function or thread (odd tags)
//	mov  x10, payloadMask
//	and  x0, x0, x10
//	ldr  x10, [x27 + arenaBaseOff]
//	add  x0, x0, x10          ; x0 = address of R(B)'s object
//	ldr  w4, [x0]
//	movz w10, objectHasMetaHeaderBit
//	and  x4, x4, x10
//	cbz  x4, condFalse        ; no metatable, so no __eq
//	mov  x10, payloadMask
//	and  x1, x1, x10
//	ldr  x10, [x27 + arenaBaseOff]
//	add  x1, x1, x10          ; x1 = address of R(C)'s object
//	ldr  w4, [x1]
//	movz w10, objectHasMetaHeaderBit
//	and  x4, x4, x10
//	cbz  x4, condFalse        ; no second metatable to hold the same __eq
//	<exit tail>
func emitEqMetamethodCheckArm64(cb *codeBuf, pc int32, a uint8, b, c int, succExec, succSkip, condFalse int) {
	toCondFalse := func(insn []byte) {
		po := cb.pos()
		cb.emit(insn)
		cb.addFixupKind(po, cb.pos(), condFalse, fixupKindArm64Cond)
	}
	cb.emit(jitarm64.EmitMovXdImm64(nil, 4, uint64(value.TagTable)<<48))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 4))
	toCondFalse(jitarm64.EmitBCond(nil, jitarm64.CondLO, 0))
	cb.emit(jitarm64.EmitLsrXdImm6(nil, 4, 0, 48))
	cb.emit(jitarm64.EmitLsrXdImm6(nil, 10, 1, 48))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 4, 10))
	toCondFalse(jitarm64.EmitBCond(nil, jitarm64.CondNE, 0))
	cb.emit(jitarm64.EmitMovzWdImm16(nil, 10, 1))
	cb.emit(jitarm64.EmitAndXdXnXm(nil, 10, 4, 10))
	toCondFalse(jitarm64.EmitCbnzW(nil, 10, 0))
	cb.emit(jitarm64.EmitMovXdImm64(nil, 10, arm64PayloadMask))
	cb.emit(jitarm64.EmitAndXdXnXm(nil, 0, 0, 10))
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 10, regX27,
		uint16(jit.JITContextArenaBaseOffset)))
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 0, 0, 10))
	cb.emit(jitarm64.EmitLdrWtFromXnDisp(nil, 4, 0, 0))
	cb.emit(jitarm64.EmitMovzWdImm16(nil, 10, objectHasMetaHeaderBit))
	cb.emit(jitarm64.EmitAndXdXnXm(nil, 4, 4, 10))
	toCondFalse(jitarm64.EmitCbzX(nil, 4, 0))
	cb.emit(jitarm64.EmitMovXdImm64(nil, 10, arm64PayloadMask))
	cb.emit(jitarm64.EmitAndXdXnXm(nil, 1, 1, 10))
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 10, regX27,
		uint16(jit.JITContextArenaBaseOffset)))
	cb.emit(jitarm64.EmitAddXdXnXm(nil, 1, 1, 10))
	cb.emit(jitarm64.EmitLdrWtFromXnDisp(nil, 4, 1, 0))
	cb.emit(jitarm64.EmitMovzWdImm16(nil, 10, objectHasMetaHeaderBit))
	cb.emit(jitarm64.EmitAndXdXnXm(nil, 4, 4, 10))
	toCondFalse(jitarm64.EmitCbzX(nil, 4, 0))
	emitCompareExitTailArm64(cb, bytecode.EQ, pc, a, b, c, succExec, succSkip)
}

// emitCompareExitTailArm64 emits the HelperCompareSlow exit-reason and
// the branch on its result (mirror of amd64's emitCompareExitTail). The
// dispatcher runs host.Compare and stores packed&1 into exitArg0; the
// resume block (bound immediately — the branch decision must happen
// in-segment, not at the next op like linear exit-reason ops) reads it
// back and branches: result == A -> succExec, else succSkip.
func emitCompareExitTailArm64(cb *codeBuf, op bytecode.OpCode, pc int32, a uint8, b, c int, succExec, succSkip int) {
	// Seg2seg callee deopt: a compare guard miss while running as a
	// segment-to-segment callee unwinds the call chain instead of
	// exiting to host.Compare mid-segment (issue #50 Spike 5).
	emitSegCallDeoptGuardArm64(cb)
	emitExitReasonArm64(cb, jit.HelperCompareSlow, pc, int32(a), int32(b), int32(c))
	// Bind the resume entry right here (the only pending fixup is
	// ours: any prior op's was bound by this terminator's prelude).
	emitResumePreludeIfPendingArm64(cb)
	// ldr X0, [X27 + exitArg0Off]; cmp X0, #A
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX27,
		uint16(jit.JITContextExitArg0Offset)))
	cb.emit(jitarm64.EmitCmpXnImm12(nil, 0, uint16(a)))
	eqOff := cb.pos()
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0))
	cb.addFixupKind(eqOff, cb.pos(), succExec, fixupKindArm64Cond)
	emitJMPArm64Fixup(cb, succSkip)
}

// emitTESTArm64Inline emits `if Truthy(R(A)) != C then pc++` inline.
//
// Sequence:
//
//	ldr X0, [X26 + A*8]        ; R(A)
//	mov X4, #Nil               ; imm64
//	cmp X0, X4
//	b.eq notTruthy
//	mov X4, #False             ; imm64
//	cmp X0, X4
//	b.eq notTruthy
//	; truthy: pick succ based on C
//	b <succExec if C != 0 else succSkip>
//	; notTruthy:
//	b <succSkip if C != 0 else succExec>
func emitTESTArm64Inline(cb *codeBuf, a, c uint8, succExec, succSkip int) {
	nilBits := uint64(value.Nil)
	falseBits := uint64(value.False)

	// ldr X0, [X26+A*8]
	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(a)*8))
	// mov X4, Nil
	cb.emit(jitarm64.EmitMovXdImm64(nil, 4, nilBits))
	// cmp X0, X4
	cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 4))
	// b.eq notTruthy (patch later)
	beq1Off := int32(len(cb.bytes))
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0))
	// mov X4, False
	cb.emit(jitarm64.EmitMovXdImm64(nil, 4, falseBits))
	// cmp X0, X4
	cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 4))
	// b.eq notTruthy
	beq2Off := int32(len(cb.bytes))
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0))

	// truthy: pick succ based on C
	var truthySucc, notTruthySucc int
	if c != 0 {
		truthySucc = succExec
		notTruthySucc = succSkip
	} else {
		truthySucc = succSkip
		notTruthySucc = succExec
	}
	// b truthySucc (via fixup)
	emitJMPArm64Fixup(cb, truthySucc)

	// notTruthy label:
	notTruthyOff := int32(len(cb.bytes))
	emitJMPArm64Fixup(cb, notTruthySucc)

	// Patch beq1/beq2 to notTruthyOff.
	patchBCondArm64(cb, beq1Off, notTruthyOff)
	patchBCondArm64(cb, beq2Off, notTruthyOff)
}

// patchBCondArm64 patches an already-emitted B.cond (or CBNZ) at
// bufOff to branch to targetOff, computing rel19 = (target - patchPC) / 4.
func patchBCondArm64(cb *codeBuf, bufOff, targetOff int32) {
	wordDisp := (targetOff - bufOff) / 4
	insn := uint32(cb.bytes[bufOff]) | uint32(cb.bytes[bufOff+1])<<8 |
		uint32(cb.bytes[bufOff+2])<<16 | uint32(cb.bytes[bufOff+3])<<24
	insn &= 0xFF00001F
	insn |= (uint32(wordDisp) & 0x7FFFF) << 5
	cb.bytes[bufOff] = byte(insn)
	cb.bytes[bufOff+1] = byte(insn >> 8)
	cb.bytes[bufOff+2] = byte(insn >> 16)
	cb.bytes[bufOff+3] = byte(insn >> 24)
}

// emitTESTSETArm64Inline emits `if Truthy(R(B)) != C then pc++ else R(A) := R(B)`.
// The store belongs to the branch that goes on to the next instruction
// (succExec): the truthy one for C != 0 (`or`), the other one for C == 0
// (`and`).
//
// Sequence:
//
//	ldr X0, [X26 + B*8]        ; R(B)
//	mov X4, #Nil
//	cmp X0, X4
//	b.eq notTruthy
//	mov X4, #False
//	cmp X0, X4
//	b.eq notTruthy
//	; truthy:
//	;   C != 0: str X0, [X26 + A*8]; b succExec
//	;   C == 0: b succSkip
//	; notTruthy:
//	;   C != 0: b succSkip
//	;   C == 0: str X0, [X26 + A*8]; b succExec
func emitTESTSETArm64Inline(cb *codeBuf, a, b, c uint8, succExec, succSkip int) {
	nilBits := uint64(value.Nil)
	falseBits := uint64(value.False)

	cb.emit(jitarm64.EmitLdrXtFromXnDisp(nil, 0, regX26, uint16(b)*8))
	cb.emit(jitarm64.EmitMovXdImm64(nil, 4, nilBits))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 4))
	beq1Off := int32(len(cb.bytes))
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0))
	cb.emit(jitarm64.EmitMovXdImm64(nil, 4, falseBits))
	cb.emit(jitarm64.EmitCmpXnXm(nil, 0, 4))
	beq2Off := int32(len(cb.bytes))
	cb.emit(jitarm64.EmitBCond(nil, jitarm64.CondEQ, 0))

	storeAndGoOn := func() {
		cb.emit(jitarm64.EmitStrXtToXnDisp(nil, 0, regX26, uint16(a)*8))
		emitJMPArm64Fixup(cb, succExec)
	}

	// truthy branch
	if c != 0 {
		storeAndGoOn()
	} else {
		emitJMPArm64Fixup(cb, succSkip)
	}

	// notTruthy branch
	notTruthyOff := int32(len(cb.bytes))
	if c != 0 {
		emitJMPArm64Fixup(cb, succSkip)
	} else {
		storeAndGoOn()
	}

	patchBCondArm64(cb, beq1Off, notTruthyOff)
	patchBCondArm64(cb, beq2Off, notTruthyOff)
}
