package crescent

import (
	"testing"

	"github.com/Liam0205/wangshu/internal/arena"
	"github.com/Liam0205/wangshu/internal/object"
	"github.com/Liam0205/wangshu/internal/value"
)

// The tests in this file pin when a table is weak: the collector reads __mode from the
// metatable each time it marks the table (5.1's traversetable), so the field as it is at the
// collection decides, not as it was when the metatable was set.

// tableWithMeta returns a rooted table with a hash part and its (rooted) empty metatable.
func tableWithMeta(st *State, th *thread) (tbl, meta arena.GCRef) {
	tbl = newHashTable(st, 8)
	meta = st.allocTable(0, 8)
	st.SetMeta(tbl, meta)
	th.push(value.MakeGC(value.TagTable, tbl))
	return tbl, meta
}

func setMode(st *State, meta arena.GCRef, mode value.Value) {
	_ = st.tableSet(meta, st.makeStringValue("__mode"), mode)
}

// putDeadKey and putDeadValue add an entry whose key (value) is a table nothing else refers to.
func putDeadKey(st *State, tbl arena.GCRef, val float64) {
	_ = st.rawSet(tbl, value.MakeGC(value.TagTable, st.allocTable(0, 0)), value.NumberValue(val))
}

func putDeadValue(st *State, tbl arena.GCRef, key float64) {
	_ = st.rawSet(tbl, value.NumberValue(key), value.MakeGC(value.TagTable, st.allocTable(0, 0)))
}

// liveEntries counts the entries of tbl that have a value.
func liveEntries(st *State, tbl arena.GCRef) int {
	n := 0
	for i := uint32(0); i < object.TableASize(st.arena, tbl); i++ {
		if object.TableArrayAt(st.arena, tbl, i) != value.Nil {
			n++
		}
	}
	for i := uint32(0); i < object.TableHSize(st.arena, tbl); i++ {
		if object.NodeVal(st.arena, tbl, i) != value.Nil {
			n++
		}
	}
	return n
}

func TestWeakMode_SetAfterTheMetatable(t *testing.T) {
	st, th := gcTestState(t)
	tbl, meta := tableWithMeta(st, th)
	putDeadValue(st, tbl, 1.5)
	putDeadKey(st, tbl, 1)

	st.gc.Collect()
	if got := liveEntries(st, tbl); got != 2 {
		t.Fatalf("%d entries left in a table whose metatable has no __mode, want 2", got)
	}

	setMode(st, meta, st.makeStringValue("v"))
	st.gc.Collect()
	if v := st.rawGet(tbl, value.NumberValue(1.5)); v != value.Nil {
		t.Errorf("__mode = \"v\" was set after setmetatable and the dead value is still there: %x", uint64(v))
	}
	if got := liveEntries(st, tbl); got != 1 {
		t.Errorf("%d entries left, want the one with the dead key (keys are strong)", got)
	}

	setMode(st, meta, st.makeStringValue("k"))
	putDeadValue(st, tbl, 2.5)
	st.gc.Collect()
	if v := st.rawGet(tbl, value.NumberValue(2.5)); v == value.Nil {
		t.Errorf("__mode was changed to \"k\" and a value was cleared")
	}
	if got := liveEntries(st, tbl); got != 1 {
		t.Errorf("%d entries left after __mode was changed to \"k\", want the one added since", got)
	}
}

func TestWeakMode_RemovedAfterTheMetatable(t *testing.T) {
	for _, mode := range []string{"k", "v", "kv"} {
		st, th := gcTestState(t)
		weak := weakTable(st, th, mode)
		putDeadValue(st, weak, 1.5)
		putDeadKey(st, weak, 1)
		setMode(st, object.TableMetaRef(st.arena, weak), value.Nil)

		st.gc.Collect()

		if got := liveEntries(st, weak); got != 2 {
			t.Errorf("mode %q removed before the collection: %d entries left, want 2", mode, got)
		}
	}
}

// One metatable makes every table that uses it weak, also when the field is set after all of
// them got the metatable.
func TestWeakMode_SharedMetatable(t *testing.T) {
	st, th := gcTestState(t)
	first, meta := tableWithMeta(st, th)
	second := newHashTable(st, 8)
	st.SetMeta(second, meta)
	th.push(value.MakeGC(value.TagTable, second))
	putDeadValue(st, first, 1.5)
	putDeadValue(st, second, 1.5)
	setMode(st, meta, st.makeStringValue("v"))

	st.gc.Collect()

	for i, tbl := range []arena.GCRef{first, second} {
		if got := liveEntries(st, tbl); got != 0 {
			t.Errorf("table %d: %d entries left, want 0", i+1, got)
		}
	}
}

// Only a string makes a table weak, and only its 'k' and 'v'.
func TestWeakMode_Values(t *testing.T) {
	st, th := gcTestState(t)
	for _, c := range []struct {
		name             string
		mode             value.Value
		weakKey, weakVal bool
	}{
		{"k", st.makeStringValue("k"), true, false},
		{"v", st.makeStringValue("v"), false, true},
		{"kv", st.makeStringValue("kv"), true, true},
		{"vk", st.makeStringValue("vk"), true, true},
		{"xkx", st.makeStringValue("xkx"), true, false},
		{"x", st.makeStringValue("x"), false, false},
		{"K", st.makeStringValue("K"), false, false},
		{"empty", st.makeStringValue(""), false, false},
		{"number", value.NumberValue('k'), false, false},
		{"true", value.True, false, false},
		{"table", value.MakeGC(value.TagTable, st.allocTable(0, 0)), false, false},
	} {
		tbl, meta := tableWithMeta(st, th)
		setMode(st, meta, c.mode)
		putDeadValue(st, tbl, 1.5)
		putDeadKey(st, tbl, 1)

		st.gc.Collect()

		want := 2
		if c.weakKey {
			want--
		}
		if c.weakVal {
			want--
		}
		if got := liveEntries(st, tbl); got != want {
			t.Errorf("__mode %s: %d entries left, want %d", c.name, got, want)
		}
		if v := st.rawGet(tbl, value.NumberValue(1.5)); (v == value.Nil) != c.weakVal {
			t.Errorf("__mode %s: the entry with the dead value reads %x", c.name, uint64(v))
		}
	}
}

// While a collection runs, the collector notes what a metatable's __mode says in three flag
// bits of the metatable's header. Nothing of that is left afterwards, and the flag that says a
// table has a metatable is. The metatable here has a weak metatable of its own, so during the
// collection its header carries its own flag and the collector's bits together.
func TestWeakMode_NothingLeftInTheHeaders(t *testing.T) {
	st, th := gcTestState(t)
	tbl, meta := tableWithMeta(st, th)
	setMode(st, meta, st.makeStringValue("kv"))
	metameta := st.allocTable(0, 8)
	st.SetMeta(meta, metameta)
	setMode(st, metameta, st.makeStringValue("k"))
	putDeadValue(st, tbl, 1.5)

	for round := 1; round <= 2; round++ {
		st.gc.Collect()
		for _, c := range []struct {
			name    string
			ref     arena.GCRef
			hasMeta bool
		}{{"the table", tbl, true}, {"its metatable", meta, true}, {"the metatable's metatable", metameta, false}} {
			flags := object.FlagsOf(object.HeaderOf(st.arena, c.ref))
			if flags&object.FlagScratchMask != 0 {
				t.Errorf("collection %d: %s has flags %#x left in its header", round, c.name, flags)
			}
			if got := object.TableHasMeta(st.arena, c.ref); got != c.hasMeta {
				t.Errorf("collection %d: %s: TableHasMeta = %v, want %v", round, c.name, got, c.hasMeta)
			}
		}
	}
	if got := liveEntries(st, tbl); got != 0 {
		t.Errorf("%d entries left in the weak table, want 0", got)
	}
}

// Each table goes by its own metatable, however many metatables there are: what a metatable
// says is kept in the metatable, not in a table of bounded size.
func TestWeakMode_ManyMetatables(t *testing.T) {
	st, th := gcTestState(t)
	const n = 3000
	holder := st.allocTable(n, 0)
	th.push(value.MakeGC(value.TagTable, holder))
	modes := []string{"", "k", "v", "kv"}
	tables := make([]arena.GCRef, n)
	for i := range tables {
		tbl := newHashTable(st, 4)
		meta := st.allocTable(0, 1)
		st.SetMeta(tbl, meta)
		_ = st.rawSet(holder, value.NumberValue(float64(i+1)), value.MakeGC(value.TagTable, tbl))
		if mode := modes[i%4]; mode != "" {
			setMode(st, meta, st.makeStringValue(mode))
		}
		putDeadValue(st, tbl, 1.5)
		putDeadKey(st, tbl, 1)
		tables[i] = tbl
	}

	st.gc.Collect()

	bad := 0
	for i, tbl := range tables {
		weakKey, weakVal := i%4 == 1 || i%4 == 3, i%4 >= 2
		want := 2
		if weakKey {
			want--
		}
		if weakVal {
			want--
		}
		if liveEntries(st, tbl) != want || (st.rawGet(tbl, value.NumberValue(1.5)) == value.Nil) != weakVal {
			bad++
		}
	}
	if bad != 0 {
		t.Errorf("%d of %d tables were not cleared according to their own metatable", bad, n)
	}
}
