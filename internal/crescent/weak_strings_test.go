package crescent

import (
	"testing"

	"github.com/Liam0205/wangshu/internal/arena"
	"github.com/Liam0205/wangshu/internal/object"
	"github.com/Liam0205/wangshu/internal/value"
)

// The tests in this file pin that a weak table never loses a string (5.1's iscleared marks a
// string it finds on the weak side and keeps the entry), and what follows from the order in
// which the collector marks those strings and removes entries.

// weakTableWithArray is weakTable with an array part of asize slots.
func weakTableWithArray(st *State, th *thread, mode string, asize uint32) arena.GCRef {
	weak := st.allocTable(asize, 8)
	object.SetTableLastFree(st.arena, weak, 8)
	meta := st.allocTable(0, 8)
	_ = st.tableSet(meta, st.makeStringValue("__mode"), st.makeStringValue(mode))
	st.SetMeta(weak, meta)
	th.push(value.MakeGC(value.TagTable, weak))
	return weak
}

// Strings that only the weak side of a weak table refers to stay, with their entries: as a
// value in the array part, as a value in the hash part and as a key. Objects on the same side
// go as before.
func TestWeak_StringsAreNotCleared(t *testing.T) {
	for _, mode := range []string{"k", "v", "kv"} {
		st, th := gcTestState(t)
		weak := weakTableWithArray(st, th, mode, 2)
		st.gc.Collect()
		strings0 := st.gc.StringTableSize()
		arrayVal := st.makeStringValue("string value in the array part, " + mode)
		hashVal := st.makeStringValue("string value in the hash part, " + mode)
		strKey := st.makeStringValue("string key, " + mode)
		_ = st.rawSet(weak, value.NumberValue(1), arrayVal)
		_ = st.rawSet(weak, value.NumberValue(2), value.MakeGC(value.TagTable, st.allocTable(0, 0)))
		_ = st.rawSet(weak, value.NumberValue(1.5), hashVal)
		_ = st.rawSet(weak, value.NumberValue(2.5), value.MakeGC(value.TagTable, st.allocTable(0, 0)))
		_ = st.rawSet(weak, strKey, value.NumberValue(7))
		_ = st.rawSet(weak, value.MakeGC(value.TagTable, st.allocTable(0, 0)), value.NumberValue(8))

		st.gc.Collect()
		st.gc.Collect()

		if v := st.rawGet(weak, value.NumberValue(1)); v != arrayVal {
			t.Errorf("mode %q: the string in the array part reads %x, want the string", mode, uint64(v))
		}
		if v := st.rawGet(weak, value.NumberValue(1.5)); v != hashVal {
			t.Errorf("mode %q: the string value in the hash part reads %x, want the string", mode, uint64(v))
		}
		if v := st.rawGet(weak, strKey); v != value.NumberValue(7) {
			t.Errorf("mode %q: the entry with the string key reads %x, want 7", mode, uint64(v))
		}
		for _, s := range []struct {
			v    value.Value
			want string
		}{
			{arrayVal, "string value in the array part, " + mode},
			{hashVal, "string value in the hash part, " + mode},
			{strKey, "string key, " + mode},
		} {
			if got := string(object.StringBytes(st.arena, value.GCRefOf(s.v))); got != s.want {
				t.Errorf("mode %q: the string reads %q, want %q", mode, got, s.want)
			}
		}
		// The entries staying does not show that the strings did: a freed string keeps its
		// bytes, and interning it again returns the block just freed.
		if got := st.gc.StringTableSize(); got != strings0+3 {
			t.Errorf("mode %q: %d strings are interned after the collections, want the %d from before and these three", mode, got, strings0)
		}
		weakVal, weakKey := mode != "k", mode != "v"
		if v := st.rawGet(weak, value.NumberValue(2)); (v == value.Nil) != weakVal {
			t.Errorf("mode %q: the table in the array part reads %x", mode, uint64(v))
		}
		if v := st.rawGet(weak, value.NumberValue(2.5)); (v == value.Nil) != weakVal {
			t.Errorf("mode %q: the table value in the hash part reads %x", mode, uint64(v))
		}
		// Three entries hold strings and stay; the two table values and the table key go
		// with the side that is weak.
		want := 3
		if !weakVal {
			want += 2
		}
		if !weakKey {
			want++
		}
		if got := liveEntries(st, weak); got != want {
			t.Errorf("mode %q: %d entries left, want %d", mode, got, want)
		}
	}
}

// In a table with weak keys and weak values, an entry that goes because its value died has its
// string key marked first (5.1 tests the key before the value). The string therefore outlives
// that collection and the node keeps it, so a traversal standing on the entry continues; from
// the next collection on the node no longer keeps it (TestWeak_ClearedEntryDoesNotKeepItsStringKey).
func TestWeak_StringKeyOfAnEntryClearedForItsValue(t *testing.T) {
	st, th := gcTestState(t)
	weak := weakTable(st, th, "kv")
	key := st.makeStringValue("string key of an entry whose value dies")
	_ = st.rawSet(weak, key, value.MakeGC(value.TagTable, st.allocTable(0, 0)))
	idx := nodeOf(t, st, weak, key)

	st.gc.Collect()
	if v := object.NodeVal(st.arena, weak, idx); v != value.Nil {
		t.Fatalf("the dead value was not cleared: %x", uint64(v))
	}
	if k := object.NodeKey(st.arena, weak, idx); k != key {
		t.Fatalf("node %d holds %x right after its entry was cleared, want the string key", idx, uint64(k))
	}
	if !object.NodeClearedByCollector(st.arena, weak, idx) {
		t.Fatalf("node %d is not marked as cleared by the collector", idx)
	}
	if _, _, _, e := st.rawNext(weak, key); e != nil {
		t.Fatalf("next from the key of the entry cleared in this collection: %v", e.Msg)
	}

	st.gc.Collect()
	if k := object.NodeKey(st.arena, weak, idx); k != object.DeadKey {
		t.Errorf("node %d holds %x one collection later, want DeadKey", idx, uint64(k))
	}
}

// The other way round the value is not looked at: an entry that goes because its key died does
// not keep a string value alive (5.1's `iscleared(key) || iscleared(value)` stops at the key).
func TestWeak_StringValueOfAnEntryClearedForItsKey(t *testing.T) {
	st, th := gcTestState(t)
	weak := weakTable(st, th, "kv")
	st.gc.Collect()
	strings0 := st.gc.StringTableSize()
	val := st.makeStringValue("string value of an entry whose key dies")
	key := value.MakeGC(value.TagTable, st.allocTable(0, 0))
	_ = st.rawSet(weak, key, val)
	idx := nodeOf(t, st, weak, key)

	st.gc.Collect()

	if k := object.NodeKey(st.arena, weak, idx); k != object.DeadKey {
		t.Errorf("node %d holds %x after its key died, want DeadKey", idx, uint64(k))
	}
	if v := object.NodeVal(st.arena, weak, idx); v != value.Nil {
		t.Errorf("node %d has value %x, want nil", idx, uint64(v))
	}
	if got := st.gc.StringTableSize(); got != strings0 {
		t.Errorf("%d strings are interned, want %d: the value of the removed entry was kept", got, strings0)
	}
}

// A string that a weak table keeps is alive for every other table as well, whichever of them
// the collector comes to first: the node of an entry the collector cleared earlier holds the
// string as its key and does not keep it alive itself, and it must not lose the key in a
// collection in which a weak-valued table keeps the string.
func TestWeak_KeptStringStaysTheKeyOfAClearedNode(t *testing.T) {
	for _, cacheFirst := range []bool{false, true} {
		st, th := gcTestState(t)
		var cleared, cache arena.GCRef
		if cacheFirst {
			cache = weakTable(st, th, "v")
			cleared = weakTable(st, th, "v")
		} else {
			cleared = weakTable(st, th, "v")
			cache = weakTable(st, th, "v")
		}
		str := st.makeStringValue("held by a weak-valued table only")
		_ = st.rawSet(cleared, str, value.MakeGC(value.TagTable, st.allocTable(0, 0)))
		idx := nodeOf(t, st, cleared, str)
		_ = st.rawSet(cache, value.NumberValue(1.5), str)

		for round := 1; round <= 3; round++ {
			st.gc.Collect()
			if v := object.NodeVal(st.arena, cleared, idx); v != value.Nil {
				t.Fatalf("cache first %v: the dead value was not cleared: %x", cacheFirst, uint64(v))
			}
			if k := object.NodeKey(st.arena, cleared, idx); k != str {
				t.Fatalf("cache first %v, collection %d: node %d holds %x, want the string the other table keeps",
					cacheFirst, round, idx, uint64(k))
			}
			if v := st.rawGet(cache, value.NumberValue(1.5)); v != str {
				t.Fatalf("cache first %v, collection %d: the weak-valued table reads %x, want the string", cacheFirst, round, uint64(v))
			}
		}
		if _, _, _, e := st.rawNext(cleared, str); e != nil {
			t.Errorf("cache first %v: next from the key of the cleared entry: %v", cacheFirst, e.Msg)
		}
	}
}

// The same for a table that was weak when the collector cleared the entry and is strong now:
// its cleared node goes through the strong-table pass, which runs after the strings of the
// weak tables are marked.
func TestWeak_KeptStringStaysTheKeyOfAClearedNodeInAStrongTable(t *testing.T) {
	st, th := gcTestState(t)
	cleared := weakTable(st, th, "v")
	cache := weakTable(st, th, "v")
	str := st.makeStringValue("held by a weak-valued table only, key of a strong one")
	_ = st.rawSet(cleared, str, value.MakeGC(value.TagTable, st.allocTable(0, 0)))
	idx := nodeOf(t, st, cleared, str)
	_ = st.rawSet(cache, value.NumberValue(1.5), str)
	st.gc.Collect()
	st.SetMeta(cleared, arena.GCRef(0))

	st.gc.Collect()
	st.gc.Collect()

	if k := object.NodeKey(st.arena, cleared, idx); k != str {
		t.Errorf("node %d holds %x, want the string the weak-valued table keeps", idx, uint64(k))
	}
}
