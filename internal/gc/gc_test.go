package gc

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/Liam0205/wangshu/internal/arena"
	"github.com/Liam0205/wangshu/internal/object"
	"github.com/Liam0205/wangshu/internal/value"
)

// newTestVM builds a minimal setup: arena + collector + an empty table as globals.
func newTestVM(t *testing.T) (*arena.Arena, *Collector) {
	t.Helper()
	a := arena.New(arena.Options{InitialBytes: 4096})
	c := New(a, Options{})
	g := object.AllocTable(a, 0, 0)
	c.LinkSweep(g)
	c.SetRoots(Roots{Globals: g})
	return a, c
}

func TestHashStringDeterministic(t *testing.T) {
	// JSHash is a deterministic function (no seed, 06 §9.3 closing note: keep 5.1's
	// seedless hash, prioritizing diff consistency).
	a, b := HashString([]byte("hello")), HashString([]byte("hello"))
	if a != b {
		t.Fatalf("hash not deterministic: %x vs %x", a, b)
	}
	// Different strings → different hashes (high probability; this case does not
	// rely on specific values, only guaranteeing non-triviality).
	if HashString([]byte("hello")) == HashString([]byte("world")) {
		t.Fatalf("hash collision on trivial inputs")
	}
}

func TestInternBasics(t *testing.T) {
	_, c := newTestVM(t)
	r1 := c.Intern([]byte("abc"))
	r2 := c.Intern([]byte("abc"))
	if r1 != r2 {
		t.Errorf("intern same content gave different refs: %d vs %d", r1, r2)
	}
	r3 := c.Intern([]byte("abd"))
	if r3 == r1 {
		t.Errorf("intern different content shared ref")
	}
	if c.StringTableSize() != 2 {
		t.Errorf("size after 2 distinct interns = %d, want 2", c.StringTableSize())
	}
}

func TestInternRehash(t *testing.T) {
	_, c := newTestVM(t)
	for i := 0; i < 200; i++ {
		c.Intern([]byte(strings.Repeat("x", i+1))) // 200 strings of distinct lengths
	}
	if c.StringTableSize() != 200 {
		t.Errorf("size = %d, want 200", c.StringTableSize())
	}
	// All still hit (refs stay valid after rehash — arena offset addressing).
	for i := 0; i < 200; i++ {
		if c.Intern([]byte(strings.Repeat("x", i+1))) == 0 {
			t.Errorf("intern miss after rehash")
		}
	}
}

func TestSweepReclaimsUnreachable(t *testing.T) {
	a, c := newTestVM(t)
	g := c.roots.Globals

	// Hang the "alive" string on the globals array segment (ensures root reachability).
	tbl := object.AllocTable(a, 4, 0)
	c.LinkSweep(tbl)
	// globals is an empty table; placing tbl directly into its metadata node is
	// inconvenient, so instead hang tbl off the Registry field.
	c.SetRoots(Roots{Globals: g, Registry: tbl})
	aliveStr := c.Intern([]byte("alive"))
	object.SetTableArrayAt(a, tbl, 0, value.MakeGC(value.TagString, aliveStr))

	// Create an unreachable string.
	deadStr := c.Intern([]byte("dead"))
	if deadStr == 0 || aliveStr == 0 {
		t.Fatal("intern returned null")
	}

	// One GC round: deadStr should be removed from the string table; aliveStr stays.
	c.Collect()
	if !c.internContains([]byte("alive")) {
		t.Errorf("alive string lost after GC")
	}
	if c.internContains([]byte("dead")) {
		t.Errorf("dead string still in intern table after GC")
	}
}

func TestShadowStackProtects(t *testing.T) {
	_, c := newTestVM(t)
	tmp := c.Intern([]byte("temp"))
	if tmp == 0 {
		t.Fatal("intern returned null")
	}
	// With no Lua stack reference, register it on the shadow stack: GC should keep it.
	h := c.Push(value.MakeGC(value.TagString, tmp))
	defer c.Pop(h)

	c.Collect()
	if !c.internContains([]byte("temp")) {
		t.Errorf("shadow-stack-protected string lost after GC")
	}
}

func TestShadowStackPopAfterGCDropsString(t *testing.T) {
	_, c := newTestVM(t)
	tmp := c.Intern([]byte("temp2"))
	h := c.Push(value.MakeGC(value.TagString, tmp))
	c.Pop(h)
	c.Collect()
	if c.internContains([]byte("temp2")) {
		t.Errorf("string survived after pop+GC (no other root)")
	}
}

func TestPacingFlipsWhite(t *testing.T) {
	_, c := newTestVM(t)
	white0 := c.currentWhite
	c.Collect()
	if c.currentWhite == white0 {
		t.Errorf("currentWhite did not flip")
	}
}

func TestThresholdAdjustsAfterCollect(t *testing.T) {
	_, c := newTestVM(t)
	beforeT := c.threshold
	c.bytesAllocSince = uint64(c.threshold) + 100
	c.Collect()
	if c.bytesAllocSince != 0 {
		t.Errorf("bytesAllocSince not reset, = %d", c.bytesAllocSince)
	}
	if c.threshold == 0 {
		t.Errorf("threshold = 0 after Collect (clamp failed)")
	}
	_ = beforeT
}

// High-frequency GC mode stress (06 §11 / 12 §10 item 11): force a Collect on every
// 16 bytes allocated, verifying ① no crash ② output stays readable (string intern
// table correctness / sweep chain undamaged).
func TestStressHighFrequencyGC(t *testing.T) {
	a, c := newTestVM(t)
	g := c.roots.Globals
	// Use a table to hold all "registered" strings as strong references.
	keep := object.AllocTable(a, 64, 0)
	c.LinkSweep(keep)
	c.SetRoots(Roots{Globals: g, Registry: keep})

	for i := 0; i < 64; i++ {
		s := c.Intern([]byte{byte('a' + i%26), byte('0' + i/26)})
		object.SetTableArrayAt(a, keep, uint32(i), value.MakeGC(value.TagString, s))
		// Force a GC after allocating a few strings.
		c.Collect()
	}
	// All 64 strings should still be reachable.
	if c.StringTableSize() != 64 {
		t.Errorf("after stress: intern size = %d, want 64", c.StringTableSize())
	}
}

// internContains is a test helper that scans the string intern table.
func (c *Collector) internContains(b []byte) bool {
	h := HashString(b)
	for _, ref := range c.strBuckets[h&c.strMask] {
		if c.stringMatches(ref, h, b) {
			return true
		}
	}
	return false
}

// --- Group B (Collector internals): host-trigger state machine + stopped/stress compat ---

// TestHostTriggeredCollect_DefaultOff verifies SetHostTriggeredCollect is off by default:
// AllocCharge only accumulates and HostSafepoint does not collect past the threshold
// (collection is left to MaybeCollect at the VM safepoints).
func TestHostTriggeredCollect_DefaultOff(t *testing.T) {
	_, c := newTestVM(t)
	c.threshold = 64 // very low threshold for easy testing
	whiteBefore := c.currentWhite
	c.AllocCharge(1000)
	c.AllocCharge(1000)
	c.AllocCharge(1000)
	c.HostSafepoint()
	if c.currentWhite != whiteBefore {
		t.Errorf("default-off HostSafepoint collected: white flipped %d → %d", whiteBefore, c.currentWhite)
	}
	if c.bytesAllocSince < 3000 {
		t.Errorf("bytesAllocSince not accumulated: got %d", c.bytesAllocSince)
	}
}

// TestHostTriggeredCollect_OnFiresAtHostSafepoint verifies that when on, AllocCharge still
// never collects (the object being built may be on the sweep chain without a root), and
// HostSafepoint collects once the threshold was crossed.
func TestHostTriggeredCollect_OnFiresAtHostSafepoint(t *testing.T) {
	_, c := newTestVM(t)
	c.SetHostTriggeredCollect(true)
	c.threshold = 100
	whiteBefore := c.currentWhite
	c.AllocCharge(200) // over the threshold, but AllocCharge does not collect
	if c.currentWhite != whiteBefore {
		t.Fatalf("AllocCharge collected under hostTrigger: white flipped %d → %d", whiteBefore, c.currentWhite)
	}
	c.HostSafepoint()
	if c.currentWhite == whiteBefore {
		t.Errorf("HostSafepoint did not collect past the threshold: white %d", c.currentWhite)
	}
	if c.bytesAllocSince != 0 {
		t.Errorf("after Collect, bytesAllocSince should be reset to 0, got %d", c.bytesAllocSince)
	}
	// Below the threshold it is a no-op.
	whiteBefore = c.currentWhite
	c.AllocCharge(10)
	c.HostSafepoint()
	if c.currentWhite != whiteBefore {
		t.Errorf("HostSafepoint below the threshold collected")
	}
}

// TestHostTriggeredCollect_StoppedRespected verifies that in the stopped state, even
// with hostTrigger=true, no collect is triggered (SetStopped takes priority over
// hostTrigger).
func TestHostTriggeredCollect_StoppedRespected(t *testing.T) {
	_, c := newTestVM(t)
	c.SetHostTriggeredCollect(true)
	c.SetStopped(true)
	c.threshold = 50
	whiteBefore := c.currentWhite
	c.AllocCharge(200)
	c.HostSafepoint()
	if c.currentWhite != whiteBefore {
		t.Errorf("stopped state allowed host-trigger Collect: white flipped %d → %d", whiteBefore, c.currentWhite)
	}
	// bytesAllocSince still accumulates
	if c.bytesAllocSince < 200 {
		t.Errorf("stopped state lost bytesAllocSince accumulation: got %d", c.bytesAllocSince)
	}
}

// TestHostTriggeredCollect_StressModeCompat verifies hostTrigger + stressMode coexist
// (stressMode makes MaybeCollect collect every time; hostTrigger makes HostSafepoint
// collect on threshold crossing — the two work independently).
func TestHostTriggeredCollect_StressModeCompat(t *testing.T) {
	_, c := newTestVM(t)
	c.SetHostTriggeredCollect(true)
	c.SetStressMode(true)
	c.threshold = 1 << 30 // very high threshold: keep hostTrigger from firing on threshold
	whiteBefore := c.currentWhite
	c.MaybeCollect() // triggered by stressMode
	if c.currentWhite == whiteBefore {
		t.Errorf("stressMode + hostTrigger MaybeCollect did not flip white")
	}
	// Below the threshold (threshold very high) HostSafepoint should not collect
	whiteBefore = c.currentWhite
	c.AllocCharge(100)
	c.HostSafepoint()
	if c.currentWhite != whiteBefore {
		t.Errorf("HostSafepoint below threshold should not collect under hostTrigger: white flipped")
	}
}

// TestHostTriggeredCollect_NoRecursionInFinalizer verifies that a finalizer calling back
// into the public API (which ends in HostSafepoint) does not start a nested Collect (the
// collecting guard).
func TestHostTriggeredCollect_NoRecursionInFinalizer(t *testing.T) {
	_, c := newTestVM(t)
	c.SetHostTriggeredCollect(true)
	c.threshold = 100
	nested := false
	c.runFinalizer = func(_ arena.GCRef) {
		c.AllocCharge(10000)
		c.HostSafepoint()
		// A nested Collect would reset bytesAllocSince to 0.
		if c.bytesAllocSince == 0 {
			nested = true
		}
	}
	// Register one userdata with a finalizer and drop it, so Collect runs the finalizer.
	ud := object.AllocUserdata(c.a, 8)
	c.LinkSweep(ud)
	c.RegisterFinalizer(ud)
	c.Collect()
	if nested {
		t.Error("HostSafepoint inside a finalizer started a nested Collect")
	}
	if c.collecting {
		t.Error("collecting flag not reset after Collect returns")
	}
}

// TestCollect_CompactKeepsWatermarkHeadroom covers #296's Compact policy: after a collection the
// slab is sized for live + next threshold (GCPAUSE 200 ⇒ 3 × live) with a quarter of headroom, and
// it is only replaced when it is more than twice that. Shrinking to the bytes in use made the next
// burst of allocation grow (and copy) the slab again on every cycle.
func TestCollect_CompactKeepsWatermarkHeadroom(t *testing.T) {
	a := arena.New(arena.Options{InitialBytes: 64 * 1024})
	c := New(a, Options{})
	g := object.AllocTable(a, 0, 0)
	c.LinkSweep(g)
	c.SetRoots(Roots{Globals: g})
	// A live 64 KiB table rooted on the shadow stack, and a dead 8 MiB one.
	keep := object.AllocTable(a, 8*1024, 0)
	c.LinkSweep(keep)
	c.Push(value.MakeGC(value.TagTable, keep))
	dead := object.AllocTable(a, 1<<20, 0)
	c.LinkSweep(dead)
	if a.Cap() < 8<<20 {
		t.Fatalf("setup: cap %d did not grow past 8 MiB", a.Cap())
	}
	c.Collect()
	live := c.liveBytesAfterSweep
	want := (live*3*5/4 + 7) &^ 7
	if uint64(a.Cap()) != want {
		t.Fatalf("cap after Collect = %d, want (live %d × 3) × 1.25 = %d", a.Cap(), live, want)
	}
	// A second collection with the same live set must not touch the slab.
	before := a.Cap()
	c.Collect()
	if a.Cap() != before {
		t.Fatalf("steady-state Collect replaced the slab: %d → %d", before, a.Cap())
	}
}

// TestCollect_CompactFollowsThePauseRatio: the size Compact keeps is live + the next threshold
// with a quarter of headroom, so it follows the pause ratio. With the slab sized for a ratio of 200
// only, a larger ratio would have every cycle grow the slab back.
func TestCollect_CompactFollowsThePauseRatio(t *testing.T) {
	for _, tc := range []struct {
		pause int
		times uint64 // live + live*pause/100, in units of live
	}{{100, 2}, {200, 3}, {400, 5}} {
		a := arena.New(arena.Options{InitialBytes: 64 * 1024})
		c := New(a, Options{})
		g := object.AllocTable(a, 0, 0)
		c.LinkSweep(g)
		c.SetRoots(Roots{Globals: g})
		// A live 64 KiB table rooted on the shadow stack, and a dead 8 MiB one.
		keep := object.AllocTable(a, 8*1024, 0)
		c.LinkSweep(keep)
		c.Push(value.MakeGC(value.TagTable, keep))
		dead := object.AllocTable(a, 1<<20, 0)
		c.LinkSweep(dead)
		c.SetPause(tc.pause)
		c.Collect()
		live := c.liveBytesAfterSweep
		if want := (live*tc.times*5/4 + 7) &^ 7; uint64(a.Cap()) != want {
			t.Errorf("pause %d: cap after Collect = %d, want (live %d × %d) × 1.25 = %d",
				tc.pause, a.Cap(), live, tc.times, want)
		}
	}
}

// TestCollect_CompactKeepsTheSlabWhenThePauseRatioHasNoBound: a negative ratio means no automatic
// collection and a huge one puts the next threshold beyond any arena, so Compact leaves the slab
// alone. For a negative ratio that is the doing of the 4 GiB cap on the size to keep: without it
// live plus the threshold wraps to less than live, and the slab is shrunk to fit the live bytes.
func TestCollect_CompactKeepsTheSlabWhenThePauseRatioHasNoBound(t *testing.T) {
	for _, pause := range []int{-1, math.MinInt32, math.MaxInt32} {
		a := arena.New(arena.Options{InitialBytes: 64 * 1024})
		c := New(a, Options{})
		g := object.AllocTable(a, 0, 0)
		c.LinkSweep(g)
		c.SetRoots(Roots{Globals: g})
		// A live 64 KiB table rooted on the shadow stack, and a dead 8 MiB one.
		keep := object.AllocTable(a, 8*1024, 0)
		c.LinkSweep(keep)
		c.Push(value.MakeGC(value.TagTable, keep))
		dead := object.AllocTable(a, 1<<20, 0)
		c.LinkSweep(dead)
		before := a.Cap()
		c.SetPause(pause)
		c.Collect()
		if a.Cap() != before {
			t.Errorf("pause %d: Collect replaced the slab: %d → %d", pause, before, a.Cap())
		}
	}
}

// TestSetPauseDrivesTheThreshold: the pause ratio set through SetPause is what the next collection
// uses for its threshold, SetPause and SetStepMul return the previous value, and a ratio a script
// can pass (negative, huge) neither wraps the threshold nor makes it zero.
func TestSetPauseDrivesTheThreshold(t *testing.T) {
	a := arena.New(arena.Options{InitialBytes: 1 << 20})
	c := New(a, Options{})
	g := object.AllocTable(a, 0, 0)
	c.LinkSweep(g)
	c.SetRoots(Roots{Globals: g})
	// Enough live data for live * ratio / 100 to clear the lower bound of cap/16.
	big := object.AllocTable(a, 1<<14, 0)
	c.LinkSweep(big)
	h := c.Push(value.MakeGC(value.TagTable, big))
	defer c.Pop(h)

	if old := c.SetPause(200); old != 200 {
		t.Fatalf("the default pause ratio is %d, want 200", old)
	}
	c.Collect()
	live := c.liveBytesAfterSweep
	if live < 1<<17 {
		t.Fatalf("setup: only %d live bytes", live)
	}
	if c.threshold != live*2 {
		t.Fatalf("pause 200: threshold %d, want %d (twice the %d live bytes)", c.threshold, live*2, live)
	}
	if old := c.SetPause(400); old != 200 {
		t.Fatalf("SetPause returned %d, want the previous ratio 200", old)
	}
	if c.threshold != live*2 {
		t.Fatalf("SetPause changed the threshold before the next collection")
	}
	c.Collect()
	if c.threshold != live*4 {
		t.Fatalf("pause 400: threshold %d, want %d", c.threshold, live*4)
	}
	if old := c.SetPause(-1); old != 400 {
		t.Fatalf("SetPause returned %d, want 400", old)
	}
	c.Collect()
	if c.threshold != math.MaxUint64 {
		t.Fatalf("a negative pause ratio gave threshold %d, want the maximum (no automatic collection)", c.threshold)
	}
	c.SetPause(math.MaxInt32)
	c.Collect()
	if want := live * uint64(math.MaxInt32) / 100; c.threshold != want {
		t.Fatalf("pause MaxInt32: threshold %d, want %d", c.threshold, want)
	}
	c.SetPause(0)
	c.Collect()
	if want := uint64(a.Cap()) / 16; c.threshold != want {
		t.Fatalf("pause 0: threshold %d, want the lower bound %d", c.threshold, want)
	}
	if a.Cap() < 1<<17 {
		t.Fatalf("the arena shrank to %d bytes below its live data", a.Cap())
	}

	if old := c.SetStepMul(300); old != 200 {
		t.Fatalf("the default step multiplier is %d, want 200", old)
	}
	if old := c.SetStepMul(-7); old != 300 {
		t.Fatalf("SetStepMul returned %d, want 300", old)
	}
}

// TestCollect_EndsAStop: after SetStopped(true) nothing collects on its own, and the end of a
// collection that was asked for switches automatic collection back on (5.1 has no stopped
// state: "stop" raises the threshold out of reach and the end of a cycle computes it anew).
func TestCollect_EndsAStop(t *testing.T) {
	_, c := newTestVM(t)
	c.SetStopped(true)
	c.threshold = 50
	c.AllocCharge(200)
	white := c.currentWhite
	c.MaybeCollect()
	if c.currentWhite != white {
		t.Fatal("a stopped collector collected at a safepoint")
	}

	c.Collect()
	if c.stopped {
		t.Fatal("the collector is still stopped after a collection")
	}
	c.threshold = 50
	c.AllocCharge(200)
	white = c.currentWhite
	c.MaybeCollect()
	if c.currentWhite == white {
		t.Error("no collection at a safepoint past the threshold, after the collection that ended the stop")
	}
}

// TestCollect_EndsAStopInTheGCPendingWord: compiled loops read the gcPending word instead of
// calling MaybeCollect, so the word has to follow the switch as well.
func TestCollect_EndsAStopInTheGCPendingWord(t *testing.T) {
	a, c := newTestVM(t)
	word := a.AllocWords(1)
	c.SetGCPendingRef(word)
	c.SetStressMode(true)
	if a.WordAt(word) != 1 {
		t.Fatalf("gcPending = %d in stress mode, want 1", a.WordAt(word))
	}
	c.SetStopped(true)
	if a.WordAt(word) != 0 {
		t.Fatalf("gcPending = %d while stopped, want 0", a.WordAt(word))
	}
	c.Collect()
	if a.WordAt(word) != 1 {
		t.Errorf("gcPending = %d after the collection that ended the stop, want 1", a.WordAt(word))
	}
}

// TestFindInterned: the lookup that does not allocate finds exactly the strings Intern made.
func TestFindInterned(t *testing.T) {
	_, c := newTestVM(t)
	if ref := c.findInterned([]byte("__mode")); ref != 0 {
		t.Fatalf("found %x before the string was interned", uint64(ref))
	}
	n := c.StringTableSize()
	want := c.Intern([]byte("__mode"))
	if got := c.findInterned([]byte("__mode")); got != want {
		t.Errorf("found %x, want %x", uint64(got), uint64(want))
	}
	if ref := c.findInterned([]byte("__modf")); ref != 0 {
		t.Errorf("found %x for a string that was never interned", uint64(ref))
	}
	if c.StringTableSize() != n+1 {
		t.Errorf("findInterned changed the string table: %d strings, want %d", c.StringTableSize(), n+1)
	}
}

// TestMarkMetatable_LooksOncePerCollection: what a metatable's __mode says is read once in a
// collection and then taken from the flags in the metatable's header, for every other table
// that uses it. The test stands between the two: with one table marked, it replaces the __mode
// in the metatable by hand, which no script can do while a collection runs, and marks the
// second table. The second table has to get what the first one got; in the next collection
// both get the new value.
func TestMarkMetatable_LooksOncePerCollection(t *testing.T) {
	a, c := newTestVM(t)
	modeKey := value.MakeGC(value.TagString, c.Intern([]byte("__mode")))
	str := func(s string) value.Value { return value.MakeGC(value.TagString, c.Intern([]byte(s))) }
	table := func(asize, hsize uint32) arena.GCRef {
		ref := object.AllocTable(a, asize, hsize)
		c.LinkSweep(ref)
		return ref
	}
	// The metatable has one node, so "__mode" sits at its main position.
	meta := table(0, 1)
	object.SetNode(a, meta, 0, modeKey, str("k"), -1)
	first, second := table(0, 0), table(0, 0)
	object.SetTableMeta(a, first, meta)
	object.SetTableMeta(a, second, meta)
	// The roots: globals[1] = first, globals[2] = second.
	g := table(2, 0)
	object.SetTableArrayAt(a, g, 0, value.MakeGC(value.TagTable, first))
	object.SetTableArrayAt(a, g, 1, value.MakeGC(value.TagTable, second))
	c.SetRoots(Roots{Globals: g})

	c.markRoots()
	if k, v := c.markMetatable(first); !k || v {
		t.Fatalf("the first table: weak keys %v, weak values %v, want weak keys only", k, v)
	}
	if flags := object.FlagsOf(object.HeaderOf(a, meta)); flags&object.TableFlagModeKnown == 0 || flags&object.TableFlagWeakKey == 0 {
		t.Fatalf("the metatable's header has flags %#x after its __mode was read", flags)
	}
	if color := object.ColorOf(object.HeaderOf(a, meta)); color != object.ColorGray {
		t.Fatalf("the metatable has color %d after a table that uses it was marked, want gray", color)
	}
	object.SetNode(a, meta, 0, modeKey, str("v"), -1)
	if k, v := c.markMetatable(second); !k || v {
		t.Errorf("the second table in the same collection: weak keys %v, weak values %v, want what the first one got", k, v)
	}
	// Undo the half collection: the two objects it grayed, the root table and the
	// metatable, go back to the color of an object no collection has looked at. The flags
	// the first lookup wrote stay in place.
	c.gray = c.gray[:0]
	for _, ref := range []arena.GCRef{g, meta} {
		object.SetHeader(a, ref, object.SetColor(object.HeaderOf(a, ref), c.deadWhite()))
	}

	// A whole collection reads the field once more only if the sweep before it cleared the
	// flags, so run two: the first still goes by the flags left above.
	c.Collect()
	if flags := object.FlagsOf(object.HeaderOf(a, meta)); flags&object.FlagScratchMask != 0 {
		t.Fatalf("the metatable's header has flags %#x after a collection", flags)
	}
	c.markRoots()
	for _, tbl := range []arena.GCRef{first, second} {
		if k, v := c.markMetatable(tbl); k || !v {
			t.Errorf("in the next collection: weak keys %v, weak values %v, want weak values only", k, v)
		}
	}
}

// TestClearWeakTables_RecordsOnlyTheUnsettledNodes: a DEAD node of a weak table whose string
// key is not marked is settled after all weak tables have been walked, and only such nodes
// are gone back to, not the tables that hold them.
//
// The weak-valued table has a live entry and three DEAD nodes. Only the two keys not yet
// marked need a second look: one dies, the other is marked by a later weak table. The
// third key is already reachable from the globals and must not enter the list. The list of recorded nodes is empty again and keeps its array.
func TestClearWeakTables_RecordsOnlyTheUnsettledNodes(t *testing.T) {
	a, c := newTestVM(t)
	str := func(s string) value.Value { return value.MakeGC(value.TagString, c.Intern([]byte(s))) }
	table := func(asize, hsize uint32) arena.GCRef {
		ref := object.AllocTable(a, asize, hsize)
		c.LinkSweep(ref)
		return ref
	}
	meta := table(0, 1)
	object.SetNode(a, meta, 0, str("__mode"), str("v"), -1)

	live := table(0, 0)
	cache := table(0, 4)
	object.SetTableMeta(a, cache, meta)
	object.SetNode(a, cache, 0, str("kept"), value.MakeGC(value.TagTable, live), -1)
	// These DEAD nodes are made the way the collector leaves them when it clears an
	// entry; a DEAD node left by a store of nil keeps its string key alive instead.
	object.SetNode(a, cache, 1, str("nobody holds this key"), value.True, -1)
	object.ClearNodeValue(a, cache, 1)
	object.SetNode(a, cache, 2, str("a later table holds this key"), value.True, -1)
	object.ClearNodeValue(a, cache, 2)
	rooted := str("a global holds this key")
	object.SetNode(a, cache, 3, rooted, value.True, -1)
	object.ClearNodeValue(a, cache, 3)

	later := table(1, 0)
	object.SetTableMeta(a, later, meta)
	object.SetTableArrayAt(a, later, 0, str("a later table holds this key"))

	// The roots. The gray stack is last in, first out, so the cache is scanned, and listed
	// as a weak table, before the later table.
	g := table(4, 0)
	object.SetTableArrayAt(a, g, 3, rooted)
	object.SetTableArrayAt(a, g, 0, value.MakeGC(value.TagTable, live))
	object.SetTableArrayAt(a, g, 1, value.MakeGC(value.TagTable, later))
	object.SetTableArrayAt(a, g, 2, value.MakeGC(value.TagTable, cache))
	c.SetRoots(Roots{Globals: g})

	// Half a collection by hand, to see what clearWeakTable records.
	c.markRoots()
	c.markAll()
	if len(c.weakList) != 2 || c.weakList[0].t != cache || c.weakList[1].t != later {
		t.Fatalf("the weak list is %v, want the cache and then the later table", c.weakList)
	}
	dead := c.deadWhite()
	if c.refIsDead(rooted, dead) {
		t.Fatal("the global string key was not marked before the weak table walk")
	}
	c.clearWeakTable(c.weakList[0], dead)
	if len(c.unsettledKeys) != 2 || c.unsettledKeys[0] != (deadNode{cache, 1}) || c.unsettledKeys[1] != (deadNode{cache, 2}) {
		t.Fatalf("after the cache was walked the recorded nodes are %v, want its nodes 1 and 2", c.unsettledKeys)
	}
	c.clearWeakTable(c.weakList[1], dead)
	if len(c.unsettledKeys) != 2 {
		t.Fatalf("the later table has no DEAD node, but %d nodes are recorded after it", len(c.unsettledKeys))
	}
	gen := object.TableGen(a, cache)
	c.clearDeadStringKeys(dead)
	if object.TableGen(a, cache) == gen {
		t.Errorf("a node of the cache lost its key and the table's gen is still %d", gen)
	}
	if k := object.NodeKey(a, cache, 1); k != object.DeadKey {
		t.Errorf("the DEAD node whose key nothing holds still has the key %#x", uint64(k))
	}
	if k := object.NodeKey(a, cache, 2); k != str("a later table holds this key") {
		t.Errorf("the DEAD node whose key a later weak table holds has the key %#x, want the string", uint64(k))
	}
	if k := object.NodeKey(a, cache, 3); k != rooted {
		t.Errorf("the DEAD node whose key is rooted has key %#x, want the original string", uint64(k))
	}
	if k, v := object.NodeKey(a, cache, 0), object.NodeVal(a, cache, 0); k != str("kept") || v != value.MakeGC(value.TagTable, live) {
		t.Errorf("the live entry is %#x = %#x after the walk", uint64(k), uint64(v))
	}
	if len(c.unsettledKeys) != 0 || cap(c.unsettledKeys) < 2 {
		t.Errorf("after settling, the list has %d nodes and capacity %d, want it empty with its array kept", len(c.unsettledKeys), cap(c.unsettledKeys))
	}
}

// weakTableWithUnsettledNodes makes the heap of a collection that records n nodes: one
// weak-valued table, the only root besides its metatable, with n DEAD nodes of the kind the
// collector leaves when it clears an entry, each under a string key nothing else holds.
func weakTableWithUnsettledNodes(a *arena.Arena, c *Collector, name string, n uint32) arena.GCRef {
	str := func(s string) value.Value { return value.MakeGC(value.TagString, c.Intern([]byte(s))) }
	hsize := uint32(1)
	for hsize < n {
		hsize <<= 1
	}
	meta := object.AllocTable(a, 0, 1)
	c.LinkSweep(meta)
	object.SetNode(a, meta, 0, str("__mode"), str("v"), -1)
	cache := object.AllocTable(a, 0, hsize)
	c.LinkSweep(cache)
	object.SetTableMeta(a, cache, meta)
	for i := uint32(0); i < n; i++ {
		object.SetNode(a, cache, i, str(fmt.Sprintf("%s key %d that nothing holds", name, i)), value.True, -1)
		object.ClearNodeValue(a, cache, i)
	}
	return cache
}

// A collection that stopped half way (an internal fault, which the public API turns into
// an error) leaves the tables and nodes it had listed. The heap has changed by the next
// collection: a listed node index may lie beyond the table's nodes by then. So a collection
// starts from empty lists.
func TestMarkRoots_DropsWhatAnUnfinishedCollectionListed(t *testing.T) {
	a, c := newTestVM(t)
	left := object.AllocTable(a, 0, 1)
	c.LinkSweep(left)
	c.weakList = append(c.weakList, weakTable{t: left, weakVal: true})
	c.unsettledKeys = append(c.unsettledKeys, deadNode{left, 5})
	c.deadKeyList = append(c.deadKeyList, left)

	c.markRoots()
	if len(c.weakList) != 0 || len(c.unsettledKeys) != 0 || len(c.deadKeyList) != 0 {
		t.Fatalf("after markRoots the lists hold %d weak tables, %d nodes and %d tables with dead keys, want none",
			len(c.weakList), len(c.unsettledKeys), len(c.deadKeyList))
	}
}

// TestClearWeakTables_GivesBackAListThatGotTooLarge: the list of recorded nodes keeps its
// array from one collection to the next, and gives it back when the array holds more than
// 1024 nodes and 8 collections in a row have used less than a quarter of it. idle is how
// many had before the one the case runs. The cases stand on both sides of each of the three
// numbers, and they spell the numbers out: a rule that gave the array back after fewer idle
// collections would have every second collection of a script that clears a cache and then
// collects again grow the array anew. Those that record nothing have no weak table at all,
// which is what follows when a script drops a large cache: the array has to go then as well.
func TestClearWeakTables_GivesBackAListThatGotTooLarge(t *testing.T) {
	for _, tc := range []struct {
		capacity, idle int
		used           uint32
		kept           bool
	}{
		{8192, 7, 0, false},
		{8192, 6, 0, true},
		{1024, 7, 0, true},
		{1025, 7, 0, false},
		{4096, 7, 1024, true},
		{4096, 7, 1023, false},
	} {
		a, c := newTestVM(t)
		if tc.used != 0 {
			g := object.AllocTable(a, 1, 0)
			c.LinkSweep(g)
			cache := weakTableWithUnsettledNodes(a, c, "the", tc.used)
			object.SetTableArrayAt(a, g, 0, value.MakeGC(value.TagTable, cache))
			c.SetRoots(Roots{Globals: g})
		}
		c.unsettledKeys = make([]deadNode, 0, tc.capacity)
		c.unsettledKeysIdle = tc.idle
		c.Collect()
		want := 0
		if tc.kept {
			want = tc.capacity
		}
		if got := cap(c.unsettledKeys); got != want || len(c.unsettledKeys) != 0 {
			t.Errorf("a list of capacity %d, left mostly unused by %d collections and then used for %d nodes, has length %d and capacity %d afterwards, want 0 and %d",
				tc.capacity, tc.idle, tc.used, len(c.unsettledKeys), got, want)
		}
	}
}

// TestClearWeakTables_KeepsTheListWhileCollectionsThatRecordAlternate: the collection after
// a cache was cleared records its nodes, and the ones that follow record none until entries
// are cleared again. The array the first one grew stays through 7 such collections, a
// collection that fills it again starts the count over, and the 8th idle collection in a
// row gives it back.
func TestClearWeakTables_KeepsTheListWhileCollectionsThatRecordAlternate(t *testing.T) {
	a, c := newTestVM(t)
	g := object.AllocTable(a, 2, 0)
	c.LinkSweep(g)
	c.SetRoots(Roots{Globals: g})
	const nodes, idleRounds = 4096, 8
	for round, name := range []string{"the first cache's", "the second cache's"} {
		cache := weakTableWithUnsettledNodes(a, c, name, nodes)
		object.SetTableArrayAt(a, g, uint32(round), value.MakeGC(value.TagTable, cache))
		c.Collect() // records every node of the new cache
		if got := cap(c.unsettledKeys); got < nodes {
			t.Fatalf("round %d: after the collection that recorded %d nodes the list has capacity %d", round, nodes, got)
		}
		for idle := 1; idle < idleRounds; idle++ {
			c.Collect() // records nothing
			if got := cap(c.unsettledKeys); got < nodes {
				t.Fatalf("round %d: after %d idle collections the list has capacity %d, want the %d it was grown to",
					round, idle, got, nodes)
			}
		}
	}
	c.Collect()
	if got := cap(c.unsettledKeys); got != 0 {
		t.Errorf("after %d idle collections in a row the list has capacity %d, want 0", idleRounds, got)
	}
}

// weakTableWithDyingEntries makes a weak-valued table with n entries whose value is a table
// nothing else refers to, so the next collection clears them all. The keys are strings that
// nothing else holds, or the numbers 1.5, 2.5, ... when stringKeys is false.
func weakTableWithDyingEntries(a *arena.Arena, c *Collector, name string, n uint32, stringKeys bool) arena.GCRef {
	str := func(s string) value.Value { return value.MakeGC(value.TagString, c.Intern([]byte(s))) }
	hsize := uint32(1)
	for hsize < n {
		hsize <<= 1
	}
	meta := object.AllocTable(a, 0, 1)
	c.LinkSweep(meta)
	object.SetNode(a, meta, 0, str("__mode"), str("v"), -1)
	cache := object.AllocTable(a, 0, hsize)
	c.LinkSweep(cache)
	object.SetTableMeta(a, cache, meta)
	dying := object.AllocTable(a, 0, 0)
	c.LinkSweep(dying)
	for i := uint32(0); i < n; i++ {
		k := value.NumberValue(float64(i) + 1.5)
		if stringKeys {
			k = str(fmt.Sprintf("%s key %d of an entry about to be cleared", name, i))
		}
		object.SetNode(a, cache, i, k, value.MakeGC(value.TagTable, dying), -1)
	}
	return cache
}

// TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne: the collection that clears
// the entries of a cache records none of their nodes; the next one records them all. A
// script that fills a cache, collects, and then collects a few more times before it fills
// the cache again has 7 idle collections and then the clearing one. The array has to be
// there for the collection after it: the clearing one counts by the entries under a string
// key it cleared. Entries under other keys leave no node to record, and fewer than a
// quarter of the array's capacity is as good as none.
func TestClearWeakTables_ACollectionThatClearsEntriesIsNotAnIdleOne(t *testing.T) {
	for _, tc := range []struct {
		name       string
		entries    uint32
		stringKeys bool
		kept       bool
	}{
		{"a quarter of the capacity under string keys", 1024, true, true},
		{"one entry short of a quarter", 1023, true, false},
		{"a quarter of the capacity under number keys", 1024, false, false},
	} {
		a, c := newTestVM(t)
		g := object.AllocTable(a, 1, 0)
		c.LinkSweep(g)
		cache := weakTableWithDyingEntries(a, c, tc.name, tc.entries, tc.stringKeys)
		object.SetTableArrayAt(a, g, 0, value.MakeGC(value.TagTable, cache))
		c.SetRoots(Roots{Globals: g})
		const capacity = 4096
		c.unsettledKeys = make([]deadNode, 0, capacity)
		c.unsettledKeysIdle = 7
		c.Collect() // clears the entries, records nothing
		want := 0
		if tc.kept {
			want = capacity
		}
		if got := cap(c.unsettledKeys); got != want {
			t.Errorf("%s: after 7 idle collections and one that cleared %d entries the list has capacity %d, want %d",
				tc.name, tc.entries, got, want)
		}
		if !tc.kept {
			continue
		}
		// The clearing collection started the count over: 7 more idle ones after the one
		// that records the nodes still leave the array in place, the 8th gives it back.
		c.Collect() // records the nodes of the cleared entries
		for idle := 1; idle <= 7; idle++ {
			c.Collect()
			if got := cap(c.unsettledKeys); got != capacity {
				t.Fatalf("%s: after %d idle collections the list has capacity %d, want %d", tc.name, idle, got, capacity)
			}
		}
		c.Collect()
		if got := cap(c.unsettledKeys); got != 0 {
			t.Errorf("%s: after 8 idle collections in a row the list has capacity %d, want 0", tc.name, got)
		}
	}
}

// TestClearWeakTables_EveryTableThatLosesAKeyGetsANewGen: the nodes gone back to belong to
// two tables, and each of them gets a new gen, not only the first.
func TestClearWeakTables_EveryTableThatLosesAKeyGetsANewGen(t *testing.T) {
	a, c := newTestVM(t)
	g := object.AllocTable(a, 2, 0)
	c.LinkSweep(g)
	first := weakTableWithUnsettledNodes(a, c, "the first table's", 3)
	second := weakTableWithUnsettledNodes(a, c, "the second table's", 2)
	object.SetTableArrayAt(a, g, 0, value.MakeGC(value.TagTable, first))
	object.SetTableArrayAt(a, g, 1, value.MakeGC(value.TagTable, second))
	c.SetRoots(Roots{Globals: g})
	gen1, gen2 := object.TableGen(a, first), object.TableGen(a, second)

	c.Collect()

	for _, tc := range []struct {
		name  string
		t     arena.GCRef
		nodes uint32
		gen   uint32
	}{{"first", first, 3, gen1}, {"second", second, 2, gen2}} {
		for i := uint32(0); i < tc.nodes; i++ {
			if k := object.NodeKey(a, tc.t, i); k != object.DeadKey {
				t.Errorf("node %d of the %s table still has the key %#x", i, tc.name, uint64(k))
			}
		}
		if got := object.TableGen(a, tc.t); got != tc.gen+1 {
			t.Errorf("the %s table lost keys and has gen %d, want %d", tc.name, got, tc.gen+1)
		}
	}
}
