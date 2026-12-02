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
// their number. 6000 loads of a one-proto chunk took 144 MB of it when every
// load replaced the cache segment by one that was a word longer, and the
// arena's capacity, which doubles, went up by 256 MB.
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
