package crescent

import (
	"testing"

	"github.com/Liam0205/wangshu/internal/arena"
)

// checkProtoCache reads the field cache the way it is laid out to be read,
// through the base mirror word, and compares the word of every proto with the
// proto.
func checkProtoCache(t *testing.T, st *State) {
	t.Helper()
	n := uint32(len(st.protos))
	if st.protoCacheLen != n {
		t.Fatalf("protoCacheLen = %d with %d protos", st.protoCacheLen, n)
	}
	if st.protoCacheCap < n || st.protoCacheCap&(st.protoCacheCap-1) != 0 {
		t.Fatalf("protoCacheCap = %d with %d protos, want a power of two that holds them", st.protoCacheCap, n)
	}
	base := uint32(st.arena.WordAt(st.protoCacheBaseRef))
	if base != uint32(st.protoCacheRef) {
		t.Fatalf("base mirror word = %#x, segment at %#x", base, uint32(st.protoCacheRef))
	}
	for pid, p := range st.protos {
		want := uint64(p.MaxStack) | uint64(p.NumParams)<<16
		if p.IsVararg {
			want |= 1 << 24
		}
		if p.NeedsArg {
			want |= 1 << 25
		}
		if got := st.arena.WordAt(arena.GCRef(base + uint32(pid)*8)); got != want {
			t.Fatalf("with %d protos, cache word of proto %d = %#x, want %#x", n, pid, got, want)
		}
	}
}

// TestProtoCache_WordsFollowTheProtosAcrossLoads loads chunks one after another
// and checks the whole field cache after each: the words LoadProgram appends in
// place and the ones it writes again when the segment moves both have to match
// their protos. The chunk has protos that differ in every cached field.
func TestProtoCache_WordsFollowTheProtosAcrossLoads(t *testing.T) {
	prog := mustCompile(t, []byte(`
local function none() return 1 end
local function three(a, b, c) local x, y, z, w = a, b, c, 4 return x + y + z + w end
local function dots(...) return select('#', ...) end
local function old(...) return arg.n end
return none, three, dots, old`))
	if len(prog.protos) != 5 {
		t.Fatalf("the chunk has %d protos, want 5", len(prog.protos))
	}
	st := New()
	moves, last := 0, st.protoCacheRef
	for i := 0; i < 120; i++ {
		st.LoadProgram(prog.mainID, prog.protos)
		checkProtoCache(t, st)
		if st.protoCacheRef != last {
			moves++
			last = st.protoCacheRef
		}
	}
	// 600 protos: room for 16, 32, ..., 1024. A segment sized to the exact
	// count moves on every one of the 120 loads.
	if moves != 7 {
		t.Errorf("the segment moved %d times in 120 loads, want 7", moves)
	}
}

// TestProtoCache_ArenaStaysProportionalToTheLoads is issue #420: a State that
// loads chunk after chunk must not take arena that grows with the square of
// their number. 6000 loads of a one-proto chunk took 137 MiB of it when every
// load replaced the cache segment by one that was a word longer, and the
// arena's capacity, which doubles, went up by 256 MiB.
func TestProtoCache_ArenaStaysProportionalToTheLoads(t *testing.T) {
	prog := mustCompile(t, []byte(`return 0`))
	st := New()
	before := st.arena.Cap()
	for i := 0; i < 6000; i++ {
		st.LoadProgram(prog.mainID, prog.protos)
	}
	const limit = 8 << 20
	if grown := st.arena.Cap() - before; grown > limit {
		t.Errorf("6000 loads grew the arena by %d bytes, want at most %d", grown, limit)
	}
	checkProtoCache(t, st)
}

// TestProtoCache_OneLoadThatNeedsTheRoomDoubledTwice: a chunk can bring more
// protos than twice the room there is, and the first chunk a State loads can
// have more than the sixteen the first segment holds.
func TestProtoCache_OneLoadThatNeedsTheRoomDoubledTwice(t *testing.T) {
	chunk := func(functions int) compiled {
		src := "local fs = {}\n"
		for i := 0; i < functions; i++ {
			src += "fs[#fs + 1] = function(a, b) return a end\n"
		}
		prog := mustCompile(t, []byte(src+"return fs"))
		if len(prog.protos) != functions+1 {
			t.Fatalf("the chunk of %d functions has %d protos", functions, len(prog.protos))
		}
		return prog
	}
	st := New()
	// 41 protos into an empty cache: 16 is doubled to 32 and to 64.
	small := chunk(40)
	st.LoadProgram(small.mainID, small.protos)
	checkProtoCache(t, st)
	if st.protoCacheCap != 64 {
		t.Errorf("room for %d protos after loading 41, want 64", st.protoCacheCap)
	}
	// 501 more make 542: 128 and 256 and 512 are too small.
	large := chunk(500)
	st.LoadProgram(large.mainID, large.protos)
	checkProtoCache(t, st)
	if st.protoCacheCap != 1024 {
		t.Errorf("room for %d protos after loading 542, want 1024", st.protoCacheCap)
	}
}

// TestProtoCache_AllocationFailsWhenTheSegmentMoves: the arena can be at its
// limit when the cache needs a larger segment, and a State is used again after
// such a failure. The State must not be left recording a segment it has freed:
// the next load would free it a second time, and the allocator would hand the
// same block out twice.
func TestProtoCache_AllocationFailsWhenTheSegmentMoves(t *testing.T) {
	prog := mustCompile(t, []byte(`return 0`))
	st := NewWithOptions(arena.Options{MaxBytes: 64 << 10})
	for i := 0; i < int(protoCacheMinCap); i++ {
		st.LoadProgram(prog.mainID, prog.protos)
	}
	checkProtoCache(t, st)
	// Set three two-word blocks aside, fill the arena, and give the three back:
	// each load below gets the main closure of its chunk and fails at the 32
	// words the next segment needs.
	var aside [3]arena.GCRef
	for i := range aside {
		aside[i] = st.arena.AllocWords(2)
	}
	for _, words := range []uint32{32, 2} {
		func() {
			defer func() { _ = recover() }()
			for {
				st.arena.AllocWords(words)
			}
		}()
	}
	for _, ref := range aside {
		st.arena.Free(ref, 16)
	}
	seg, room, free := st.protoCacheRef, st.protoCacheCap, st.arena.FreeBytes()
	for attempt := 1; attempt <= 3; attempt++ {
		closures := len(st.loadedCls)
		failed := func() (failed bool) {
			defer func() { failed = recover() != nil }()
			st.LoadProgram(prog.mainID, prog.protos)
			return false
		}()
		if !failed {
			t.Fatalf("load %d after the arena filled up succeeded; the test did not fill the arena", attempt)
		}
		// The chunk's main closure is allocated before the cache is extended.
		if len(st.loadedCls) != closures+1 {
			t.Fatalf("load %d failed before it got to the cache", attempt)
		}
		if st.protoCacheRef != seg || st.protoCacheCap != room {
			t.Fatalf("after failed load %d the cache is at %#x with room for %d, want %#x and %d",
				attempt, uint32(st.protoCacheRef), st.protoCacheCap, uint32(seg), room)
		}
		// Only the main closures have come off the free lists.
		if got, want := st.arena.FreeBytes(), free-16*uint64(attempt); got != want {
			t.Fatalf("after failed load %d the free lists hold %d bytes, want %d: the segment in use was freed", attempt, got, want)
		}
		if base := uint32(st.arena.WordAt(st.protoCacheBaseRef)); base != uint32(seg) {
			t.Fatalf("after failed load %d the base mirror word is %#x, segment at %#x", attempt, base, uint32(seg))
		}
	}
	// The words of the sixteen protos that were cached are still theirs.
	for pid := uint32(0); pid < protoCacheMinCap; pid++ {
		p := st.protos[pid]
		want := uint64(p.MaxStack) | uint64(p.NumParams)<<16
		if p.IsVararg {
			want |= 1 << 24
		}
		if got := st.arena.WordAt(arena.GCRef(uint32(seg) + pid*8)); got != want {
			t.Fatalf("cache word of proto %d = %#x after the failed loads, want %#x", pid, got, want)
		}
	}
}
