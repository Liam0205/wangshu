// Package gc implements the stop-the-world mark-sweep collector, shadow stack,
// safepoint discipline, string intern, and write-barrier interface for the arena
// GC objects defined in package object. See docs/design/p1-interpreter/06-memory-gc.md.
//
// Scope (P1):
//   - STW full GC, no write barrier (the write-barrier interface is a placeholder,
//     filled only by P3+ incremental GC — 06 §9.4).
//   - Two-white flipping retained (06 §4.3: isomorphic with future incremental GC).
//   - Explicit gray stack (06 §5.3) for iterative marking.
//   - shadow stack: host explicitly push/defer pop; Lua execution uses "stack as root"
//     with zero registration (06 §6).
//   - string intern (JSHash + weakly-reachable index, 06 §9.3): rawequal on strings
//     degenerates to GCRef comparison.
//   - weak tables (06 §8.4 / 07 §13): __mode is read from the metatable at mark time,
//     dead entries are removed before the sweep, strings are never removed.
package gc

import (
	"math"

	"github.com/Liam0205/wangshu/internal/arena"
	"github.com/Liam0205/wangshu/internal/object"
	"github.com/Liam0205/wangshu/internal/value"
)

// Color encoding is shared with the object package (to avoid a circular
// dependency we reuse the object.ColorXXX constants here).

// Collector is the mark-sweep collector (single instance, hung off State).
type Collector struct {
	a *arena.Arena

	// The full sweep chain of all header objects (linkSweep is called on the Alloc path).
	sweepHead arena.GCRef

	// Two-white: flipped at the end of each GC round (06 §4.3).
	currentWhite uint8 // 0 or 1; the color assigned to sweep survivors

	// mark work set (explicit gray stack; 06 §5.3).
	gray []arena.GCRef

	// shadow stack (host explicitly registers; 06 §6).
	shadow []value.Value

	// root set (R1..R9; 06 §5.1): injected by State.
	roots Roots

	// pacing (06 §8.3).
	threshold           uint64 // allocation-byte threshold that triggers the next GC
	gcPauseRatio        int    // GCPAUSE, default 200 (2.0x); set by this package's Options.GCPause and by collectgarbage("setpause")
	gcStepMul           int    // GCMUL, default 200: kept for collectgarbage("setstepmul") to return, not used (the collector is not incremental)
	bytesAllocSince     uint64 // cumulative allocation since last GC (including bytes already swept)
	liveBytesAfterSweep uint64 // live bytes at the end of this round's sweep (accumulated by sweep)
	stressMode          bool   // high-frequency stress mode: force Collect at every safepoint (12 §5)
	stopped             bool   // collectgarbage("stop"): no automatic GC until "restart" or the end of the next collection (Collect)
	collecting          bool   // true during Collect (re-entry guard: a finalizer calling back into the public API reaches HostSafepoint)
	hostTrigger         bool   // public API calls collect on the way out once the threshold is crossed (HostSafepoint; issue #9 direction 1, opt-in, default off)

	// gcPending flag (P3 PW9): reflects "whether MaybeCollect will actually Collect",
	// mirrored into a fixed word of the arena (linear memory) so gibbous FORLOOP
	// back-edges can inline an i32.load check — only crossing the layer via h_safepoint
	// when GC is actually due (otherwise a hot loop crosses the layer unconditionally
	// every iteration, swallowing the gains of eliminating dispatch, 05 §3 / 08 §5.1.2).
	// **Conservatively correct**: a true flag covers "stressMode or
	// bytesAllocSince≥threshold"; when GC should fire the flag must be 1 (only a missed
	// set-to-1 is dangerous; an extra set-to-1 is merely one harmless extra layer cross).
	// When gcPendingRef=0 everything is a no-op (non-p3 build).
	gcPendingRef  arena.GCRef // GCRef (byte offset) of the flag word in the arena; 0 = not installed (gibbous does not read)
	gcPendingLast bool        // last value written to the flag word (transition-only write, avoids repeating the store every alloc)

	// Weak tables seen this round, each with the mode it had when it was marked
	// (06 §8.4 / 07 §13).
	weakList []weakTable

	// DEAD nodes of this round's weak tables whose string key was not marked when
	// clearWeakTable passed them; clearDeadStringKeys settles them once every weak
	// table has been walked. Empty between collections; the backing array is given back
	// when it is larger than minKeptUnsettledKeys and unsettledKeysIdleRounds collections
	// in a row have had no use for a quarter of it, and kept otherwise.
	// unsettledKeysIdle counts those collections. A collection has use for the nodes it
	// records and for the entries under a string key it clears (clearedStringKeyed): those
	// leave the DEAD nodes the next collection may record.
	unsettledKeys      []deadNode
	unsettledKeysIdle  int
	clearedStringKeyed int

	// The interned "__mode" string for this round (null when there is none). What
	// markMetatable finds in a metatable it writes into that metatable's header flags
	// (object.TableFlagModeKnown, TableFlagWeakKey, TableFlagWeakVal), which the sweep
	// clears.
	modeKey arena.GCRef

	// Strong tables seen this round with a DEAD node whose key is collectable
	// and was not marked (clearDeadKeys).
	deadKeyList []arena.GCRef

	// finalizer queue (06 §10).
	finalizeList    []arena.GCRef // userdata with a registered __gc (creation order)
	hasFinalizer    map[arena.GCRef]bool
	toRunFinalizers []arena.GCRef     // __gc to run this round (reversed while traversing in reverse creation order)
	runFinalizer    func(arena.GCRef) // __gc dispatch callback (injected by State, M11+)

	// host closure reclamation callback (injected by State): when sweep reclaims a
	// host closure, notify the registry to release the slot reference (hostFn slot
	// reuse, prevents unbounded growth of the long-lived State registry). cl is the
	// closure being freed, for whatever remembers it by address.
	releaseHostFn func(cl arena.GCRef, hostFnID uint32)

	// string intern table (06 §9.1).
	strBuckets [][]arena.GCRef
	strMask    uint32
	strCount   uint32
}

// weakTable is a weakList entry: a table and the sides its metatable's __mode made weak
// when the table was marked. clearWeakTables goes by this mode, as 5.1's cleartable goes
// by the bits traversetable stored.
type weakTable struct {
	t                arena.GCRef
	weakKey, weakVal bool
}

// deadNode identifies a table node until the end of the weak table walk.
// The Go scratch list can grow, but no table is rehashed before the revisit.
type deadNode struct {
	t arena.GCRef
	i uint32
}

// minKeptUnsettledKeys is the capacity of unsettledKeys that is kept between collections
// whatever they use.
const minKeptUnsettledKeys = 1 << 10

// unsettledKeysIdleRounds is how many collections in a row have to leave three quarters of
// a larger unsettledKeys unused before its array is given back. Collections that record
// many nodes alternate with ones that record none (the collection after one that cleared
// many weak entries records their nodes, the ones after it nothing until entries are
// cleared again), so a few idle ones do not say the array is no longer needed. The
// collection that clears the entries records none of them, and is not an idle one: the
// next has their nodes to record.
const unsettledKeysIdleRounds = 8

// Roots is the runtime root set, supplied by the State / VM at GC time (06 §5.1).
//
// Field names follow the R numbering (R5 = running thread, covered automatically via
// its valueStack/CallInfo, so stack slots need not be listed explicitly — registering
// RunningThread is enough, since the mark phase scans down to the stack following the
// Thread header).
type Roots struct {
	Globals           arena.GCRef                   // R1
	Registry          arena.GCRef                   // R2
	MainThread        arena.GCRef                   // R3
	RunningThread     arena.GCRef                   // R4 / R5 (following its valueStack/CallInfo scans all live registers)
	Threads           []arena.GCRef                 // R4: other live Threads (coroutine chain)
	ProgramStringRefs func(visit func(arena.GCRef)) // R6: string GCRefs of all programStringRefs in State (per 01 §5.7 / 06 §5.1 R6 revision)
	TypeMetatables    [9]arena.GCRef                // R9: per-type metatables (07 §1.2)

	// ExtraValues exposes live Values held on the Go side (used when M9/M10 thread
	// value stacks live in a Go slice; after M13 switches to an arena view, taken over
	// by RunningThread stack scanning). Any transient Value on the Go heap (values
	// stashed by callInfo during table get/set, CONCAT intermediates, etc.) also goes
	// through this root.
	ExtraValues func(visit func(value.Value))

	// ExtraRefs exposes live GCRefs held on the Go side (for objects held directly as a
	// GCRef, such as open upvalues on a thread).
	ExtraRefs func(visit func(arena.GCRef))

	// ScanThread marks what the runtime keeps outside the arena for a thread object it is
	// reached through (a coroutine's stack, main function and transfer values live in its
	// Go-side record), so that state is kept exactly as long as the thread is reachable.
	ScanThread func(th arena.GCRef, visit func(value.Value), visitRef func(arena.GCRef))

	// OpenUpvalue returns the current value of an open upvalue, which lives in its owner
	// thread's stack. Marking an open upvalue marks that value, as lgc.c's reallymarkobject
	// does, because the owner may be a coroutine nothing else reaches.
	OpenUpvalue func(uv arena.GCRef) value.Value

	// ReleaseThreads runs when the mark phase is over, before weak tables are cleared and
	// objects swept. Threads have their final color by then, and that is all the callback
	// may ask about. Two kinds of object do not: a registered userdata that went unreached
	// is turned black right afterwards (separateFinalizers), and clearing the weak tables
	// still marks the strings on their weak sides (deadOnWeakSide). isDead tells whether a
	// thread object went unreached; the runtime closes and frees what it keeps for those,
	// as luaE_freethread closes the thread's upvalues before freeing it. It returns the
	// bytes it still keeps for the reached ones (their stacks), which the thread objects'
	// own sizes leave out, so pacing counts them as live.
	ReleaseThreads func(isDead func(arena.GCRef) bool) (liveBytes uint64)

	// R7 shadow stack is held by the Collector itself; R8 temporary roots fall under
	// R5/R7 and need no separate field.
}

// Options configures the collector.
type Options struct {
	GCPause int // default 200; 0 = use default. 06 §8.3 LUAI_GCPAUSE.
}

// New constructs a Collector around the given arena.
func New(a *arena.Arena, opts Options) *Collector {
	pause := opts.GCPause
	if pause == 0 {
		pause = 200
	}
	c := &Collector{
		a:            a,
		gcPauseRatio: pause,
		gcStepMul:    200,
		threshold:    uint64(a.Cap()) / 4, // first time: trigger at 1/4 capacity (avoids both very-early GC and too-late GC)
		hasFinalizer: make(map[arena.GCRef]bool),
		strBuckets:   make([][]arena.GCRef, 16), // start with 16 buckets, rehash when load factor exceeds 1
		strMask:      15,
	}
	return c
}

// SetPause sets the pause ratio in percent and returns the previous one (lua_gc's
// LUA_GCSETPAUSE). It takes effect when the next collection computes its threshold, as in 5.1,
// where setthreshold runs at the end of a cycle.
func (c *Collector) SetPause(percent int) int {
	old := c.gcPauseRatio
	c.gcPauseRatio = percent
	return old
}

// SetStepMul stores the step multiplier and returns the previous one (LUA_GCSETSTEPMUL). The
// value has no effect: every collection is a full one.
func (c *Collector) SetStepMul(mul int) int {
	old := c.gcStepMul
	c.gcStepMul = mul
	return old
}

// pausedBytes is live * pause / 100, the allocation that may happen before the next collection.
// The ratio comes from a script, so the arithmetic saturates instead of wrapping. A negative
// ratio means "practically never": 5.1 computes (estimate/100) * gcpause in an unsigned type,
// where a negative gcpause becomes a huge factor.
func (c *Collector) pausedBytes(live uint64) uint64 {
	if c.gcPauseRatio < 0 {
		return math.MaxUint64
	}
	ratio := uint64(c.gcPauseRatio)
	if ratio != 0 && live > math.MaxUint64/ratio {
		return math.MaxUint64
	}
	return live * ratio / 100
}

// SetRoots installs / refreshes the root set provider (called by State during init
// and whenever RunningThread changes).
func (c *Collector) SetRoots(r Roots) { c.roots = r }

// SetFinalizerRunner injects the __gc dispatch callback (06 §10; State injects it at init).
func (c *Collector) SetFinalizerRunner(fn func(arena.GCRef)) { c.runFinalizer = fn }

// SetHostFnReleaser injects the host closure slot release callback (State injects it at init).
func (c *Collector) SetHostFnReleaser(fn func(cl arena.GCRef, hostFnID uint32)) {
	c.releaseHostFn = fn
}

// RegisterFinalizer registers a userdata with a __gc (called when setmetatable includes __gc).
func (c *Collector) RegisterFinalizer(ud arena.GCRef) {
	if c.hasFinalizer[ud] {
		return
	}
	c.hasFinalizer[ud] = true
	c.finalizeList = append(c.finalizeList, ud)
}

// LinkSweep links a newly allocated object at the head of the full sweep chain (06 §2.1).
//
// Must be called immediately "after writing the GCHeader" — this is the collector's only
// channel for seeing new objects.
// Allocator path: after object.allocateRaw(M3), the caller (State's Alloc helper) calls LinkSweep.
//
// Color semantics: **new objects are set to deadWhite** (next-round reclaim candidate color,
// matching Lua 5.1 `luaC_link`).
// The first mark round paints reachable objects black; sweep reclaims those still deadWhite
// (= unreachable).
// This avoids the degeneration "LinkSweep sets currentWhite ⇒ first round deadWhite mismatch ⇒
// nothing reclaimed even after one round".
func (c *Collector) LinkSweep(ref arena.GCRef) {
	h := object.HeaderOf(c.a, ref)
	h = object.SetColor(h, c.deadWhite())
	h = object.SetGCNext(h, c.sweepHead)
	object.SetHeader(c.a, ref, h)
	c.sweepHead = ref
}

// AllocCharge notifies the collector of the byte count of one allocation (used for pacing).
//
// State's Alloc helper calls this after every arena.AllocBytes to accumulate. It never
// collects: most allocation helpers link the new object on the sweep chain before charging
// it and root it only afterwards, so a collection here could sweep the object being built.
// Collections run at the safepoints (MaybeCollect) and, with the opt-in switch, at the end of
// public API calls (HostSafepoint).
func (c *Collector) AllocCharge(nbytes uint32) {
	c.bytesAllocSince += uint64(nbytes)
	c.updateGCPending()
}

// Account adds nbytes to the allocation count without ever collecting, for memory allocated
// where a collection must not run (a thread's stack growing in the middle of building a frame);
// the next safepoint collects if the threshold was crossed.
func (c *Collector) Account(nbytes uint32) {
	c.bytesAllocSince += uint64(nbytes)
	c.updateGCPending()
}

// HostSafepoint is the check point at the end of a public API call (issue #9 direction 1):
// with SetHostTriggeredCollect on, it collects when the allocation count has crossed the
// threshold. This avoids the starvation of "accounting rises but sweep never fires" under
// boundary-dominated workloads (the host repeatedly builds tables between short scripts, so
// the VM's own safepoints are seldom reached).
//
// The caller runs it once everything the call produced is reachable from a root: returned
// tables and functions are pinned, keys and values are stored in their table. Nothing is
// held only in Go locals at that point, so the collection cannot sweep a half-built object.
// Off by default; stopped and an ongoing collection (a finalizer calling back into the public
// API) are respected.
func (c *Collector) HostSafepoint() {
	if c.hostTrigger && !c.stopped && !c.collecting && c.bytesAllocSince >= c.threshold {
		c.Collect()
	}
}

// SetHostTriggeredCollect toggles whether public API calls collect on their way out once the
// allocation count has crossed the threshold (HostSafepoint; issue #9 direction 1). Off by
// default; the VM's own safepoints collect either way. Recommended alternative when the host
// wants a fixed cadence: call st.Collect() / st.MaybeCollectNow() at pool-return or batch
// points (issue #9 direction 2).
func (c *Collector) SetHostTriggeredCollect(on bool) { c.hostTrigger = on }

// SetGCPendingRef installs the arena GCRef of the gcPending flag word (P3 PW9; in the
// wangshu_p3 build, State allocates an arena word at init and passes it in). Once installed,
// the collector mirrors the flag into that word at state-transition points (threshold
// crossing / Collect / stressMode toggle), and gibbous reads it inline.
func (c *Collector) SetGCPendingRef(ref arena.GCRef) {
	c.gcPendingRef = ref
	c.gcPendingLast = false
	c.updateGCPending()
}

// gcPendingNow reports whether "MaybeCollect will actually Collect" right now (always false when stopped).
func (c *Collector) gcPendingNow() bool {
	if c.stopped {
		return false
	}
	return c.stressMode || c.bytesAllocSince >= c.threshold
}

// updateGCPending mirrors gcPendingNow() into the arena flag word — writing only when the
// value changes (transition-only, avoids a store on every AllocCharge). No-op when
// gcPendingRef=0 (non-p3 build).
func (c *Collector) updateGCPending() {
	if c.gcPendingRef == 0 {
		return
	}
	now := c.gcPendingNow()
	if now == c.gcPendingLast {
		return
	}
	c.gcPendingLast = now
	v := uint64(0)
	if now {
		v = 1
	}
	c.a.SetWordAt(c.gcPendingRef, v)
}

// MaybeCollect checks the threshold at an allocation point and, if necessary, starts one
// STW full GC (06 §7.1).
//
// Caller contract: before calling, all live Values must be reachable from a root (on the
// Lua stack, or already pushed onto the shadow stack); otherwise they get wrongly reclaimed.
// This is the implementation side of the 06 §6.3 host-function discipline.
func (c *Collector) MaybeCollect() {
	if c.stopped {
		return
	}
	if c.stressMode || c.bytesAllocSince >= c.threshold {
		c.Collect()
	}
}

// SetStopped switches automatic collection off or on (collectgarbage("stop"/"restart")).
// While it is off, MaybeCollect and HostSafepoint do nothing and allocation is still
// counted. The end of a collection switches it back on (Collect).
//
// updateGCPending: same as SetStressMode / Collect — stopped is an input to gcPendingNow
// (always returns false when stopped), so the flag word must be synced after a state
// transition; otherwise after restart (bytesAllocSince≥threshold accumulated during the
// stop) the flag lingers at 0 → gibbous back-edges miss the layer cross (though self-heals
// on the next AllocCharge, symmetric handling eliminates the lag window).
func (c *Collector) SetStopped(on bool) { c.stopped = on; c.updateGCPending() }

// SetStressMode toggles high-frequency GC stress mode (06 §11 / 12 §5): force a full
// Collect at every safepoint, except while the collector is stopped (SetStopped), when
// MaybeCollect does nothing. Used by GC-transparency fuzzing — under stress mode the
// output must be byte-equal to normal mode, otherwise it means a missed root / early reclaim.
func (c *Collector) SetStressMode(on bool) { c.stressMode = on; c.updateGCPending() }

// Collect performs one STW full GC (06 §8.2 main flow).
//
// It ends a collectgarbage("stop"). 5.1 has no stopped state: "stop" raises the threshold
// out of reach, and the end of every cycle computes the threshold anew, so a script's
// collectgarbage("collect") or ("step") and the host's lua_gc(L, LUA_GCCOLLECT, 0) all
// leave automatic collection on. No automatic collection starts while the collector is
// stopped, so the collections that get here then are those, plus one case: a finalizer
// that calls collectgarbage("stop") during the collection that runs it, which has no
// lasting effect in 5.1 either.
func (c *Collector) Collect() {
	if c.collecting {
		return // guard against recursion (a finalizer reaching HostSafepoint or MaybeCollect inside Collect)
	}
	c.collecting = true
	defer func() { c.collecting = false }()
	c.markRoots()
	c.markAll()
	var threadBytes uint64
	if c.roots.ReleaseThreads != nil {
		dead := c.deadWhite()
		threadBytes = c.roots.ReleaseThreads(func(th arena.GCRef) bool {
			return object.ColorOf(object.HeaderOf(c.a, th)) == dead
		})
	}
	c.separateFinalizers()
	c.clearWeakTables()
	c.clearDeadKeys()
	c.sweep()
	// Finalizer allocations must have the same color as sweep survivors
	// so the next mark phase traces their outgoing references.
	c.currentWhite ^= 1
	c.liveBytesAfterSweep += threadBytes
	// Run finalizers (06 §10): separateFinalizers has already resurrected this round's
	// dead-white userdata and moved them into toRunFinalizers; here we dispatch each via
	// the callback (injected by State, calls the __gc metamethod). Executed in reverse
	// creation order (5.1 semantics).
	if len(c.toRunFinalizers) > 0 && c.runFinalizer != nil {
		for i := len(c.toRunFinalizers) - 1; i >= 0; i-- {
			c.runFinalizer(c.toRunFinalizers[i])
		}
	}
	c.toRunFinalizers = c.toRunFinalizers[:0]
	// issue #11 direction 1: after sweep, try to shrink the backing slab back to the Go heap.
	// The heap is expected to grow to live + next threshold before the next collection, so
	// that (plus a quarter of headroom) is the size Compact keeps; it only swaps the slab when
	// cap is more than twice that (issue #296: shrinking to the bytes in use made grow and
	// Compact copy the whole slab back and forth every cycle). Under P3 InPlaceBacking it is
	// a no-op. Typical benefit: after a transient peak triggers grow doubling, the bulk of the
	// arena dies → Compact shrinks cap and the Go runtime reclaims the old large slab (latched
	// high-water released, alleviating the pineapple#105-class long-lived pool fat state).
	live := c.liveBytesAfterSweep
	next := c.pausedBytes(live)
	// An arena never exceeds 4 GiB, so the size to keep is capped there before the quarter of
	// headroom is added: Compact rounds its argument up and must not be handed a value that wraps.
	keep := live + next
	if keep < live || keep > math.MaxUint32 {
		keep = math.MaxUint32
	}
	c.a.Compact(keep * 5 / 4)
	// pacing: this round's live bytes were accumulated during sweep in c.liveBytesAfterSweep.
	c.threshold = next
	if c.threshold < uint64(c.a.Cap())/16 {
		c.threshold = uint64(c.a.Cap()) / 16 // lower bound, prevents threshold degenerating to 0 on a tiny heap
	}
	c.bytesAllocSince = 0
	c.stopped = false
	// After Collect, bytesAllocSince resets to 0 and stopped is off → gcPending drops to 0 (unless stressMode keeps it at 1).
	c.updateGCPending()
}

// liveBytesAfterSweep field is defined on the struct (assigned by sweep() at the end of each round, read by Collect()).
