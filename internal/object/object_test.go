package object

import (
	"testing"

	"github.com/Liam0205/wangshu/internal/arena"
	"github.com/Liam0205/wangshu/internal/value"
)

func TestHeaderRoundTrip(t *testing.T) {
	h := MakeHeader(OBJ_TABLE, ColorGray, true, 0xA, arena.GCRef(0x1234567890))
	if OTypeOf(h) != OBJ_TABLE {
		t.Errorf("otype: %d", OTypeOf(h))
	}
	if ColorOf(h) != ColorGray {
		t.Errorf("color: %d", ColorOf(h))
	}
	if !IsFixed(h) {
		t.Errorf("fixed lost")
	}
	if !HasGCNext(h) {
		t.Errorf("hasGCNext lost")
	}
	if FlagsOf(h) != 0xA {
		t.Errorf("flags: %#x", FlagsOf(h))
	}
	if GCNextOf(h) != arena.GCRef(0x1234567890) {
		t.Errorf("gcnext: %#x", uint64(GCNextOf(h)))
	}
	// Field updates.
	h2 := SetColor(h, ColorBlack)
	if ColorOf(h2) != ColorBlack || OTypeOf(h2) != OBJ_TABLE || GCNextOf(h2) != GCNextOf(h) {
		t.Errorf("SetColor mutated other fields")
	}
	h3 := SetGCNext(h, 0)
	if HasGCNext(h3) || GCNextOf(h3) != 0 {
		t.Errorf("SetGCNext(0) failed: hasNext=%v next=%#x", HasGCNext(h3), uint64(GCNextOf(h3)))
	}
}

func TestStringLayout(t *testing.T) {
	a := arena.New(arena.Options{})
	hello := []byte("hello, world")
	ref := AllocString(a, hello, 0xCAFEBABE)
	if OTypeOf(HeaderOf(a, ref)) != OBJ_STRING {
		t.Fatalf("otype")
	}
	if StringHash(a, ref) != 0xCAFEBABE {
		t.Errorf("hash: %#x", StringHash(a, ref))
	}
	if StringLen(a, ref) != uint32(len(hello)) {
		t.Errorf("len: %d", StringLen(a, ref))
	}
	if string(StringBytes(a, ref)) != string(hello) {
		t.Errorf("content: %q", StringBytes(a, ref))
	}
	// Word-count formula (06 §1.3).
	wantWords := stringWords(uint32(len(hello)))
	if wantWords != 2+(uint32(len(hello))+1+7)/8 {
		t.Errorf("formula mismatch: %d", wantWords)
	}
	// NUL terminator (for C interop, not counted in len).
	off := uint32(ref) + strDataIdx*8 + uint32(len(hello))
	if a.Bytes()[off] != 0 {
		t.Errorf("missing NUL terminator at off %d", off)
	}

	// Compare two strings with identical content (distinct GCRefs, the pre-intern state).
	r2 := AllocString(a, hello, 0xCAFEBABE)
	if r2 == ref {
		t.Fatalf("two allocations should produce distinct refs (intern is M5's job)")
	}
	if !StringEqual(a, ref, r2) {
		t.Errorf("StringEqual on identical content failed")
	}
	r3 := AllocString(a, []byte("hellz"), 0)
	if StringEqual(a, ref, r3) {
		t.Errorf("StringEqual mismatched on different content")
	}
}

func TestTableLayout(t *testing.T) {
	a := arena.New(arena.Options{})
	tbl := AllocTable(a, 4, 8)
	if OTypeOf(HeaderOf(a, tbl)) != OBJ_TABLE {
		t.Fatalf("otype")
	}
	if TableASize(a, tbl) != 4 {
		t.Errorf("asize: %d", TableASize(a, tbl))
	}
	if TableHMask(a, tbl) != 7 {
		t.Errorf("hmask: %d", TableHMask(a, tbl))
	}
	// Array part is initialized to all Nil.
	for i := uint32(0); i < 4; i++ {
		if TableArrayAt(a, tbl, i) != value.Nil {
			t.Errorf("array[%d] not Nil", i)
		}
	}
	SetTableArrayAt(a, tbl, 0, value.NumberValue(42))
	if v := TableArrayAt(a, tbl, 0); !value.IsNumber(v) || value.AsNumber(v) != 42 {
		t.Errorf("array round trip")
	}
	// Hash node initial values.
	for i := uint32(0); i < 8; i++ {
		if NodeKey(a, tbl, i) != value.Nil || NodeVal(a, tbl, i) != value.Nil {
			t.Errorf("node[%d] not Nil", i)
		}
		if NodeNext(a, tbl, i) != -1 {
			t.Errorf("node[%d] next %d", i, NodeNext(a, tbl, i))
		}
	}
	SetNode(a, tbl, 3, value.NumberValue(7), value.True, 5)
	if k := NodeKey(a, tbl, 3); !value.IsNumber(k) || value.AsNumber(k) != 7 {
		t.Errorf("node key")
	}
	if NodeNext(a, tbl, 3) != 5 {
		t.Errorf("node next")
	}
	// The collector's mark: set by ClearNodeValue together with the value going, kept by
	// SetNodeNext, reset by SetNode.
	if NodeClearedByCollector(a, tbl, 3) {
		t.Errorf("a node written by SetNode is marked as cleared by the collector")
	}
	ClearNodeValue(a, tbl, 3)
	if k := NodeKey(a, tbl, 3); !value.IsNumber(k) || value.AsNumber(k) != 7 {
		t.Errorf("ClearNodeValue changed the key")
	}
	if NodeVal(a, tbl, 3) != value.Nil || NodeNext(a, tbl, 3) != 5 || !NodeClearedByCollector(a, tbl, 3) {
		t.Errorf("after ClearNodeValue: val %x, next %d, marked %v", uint64(NodeVal(a, tbl, 3)), NodeNext(a, tbl, 3),
			NodeClearedByCollector(a, tbl, 3))
	}
	SetNodeNext(a, tbl, 3, -1)
	if NodeNext(a, tbl, 3) != -1 || !NodeClearedByCollector(a, tbl, 3) {
		t.Errorf("after SetNodeNext(-1): next %d, marked %v", NodeNext(a, tbl, 3), NodeClearedByCollector(a, tbl, 3))
	}
	SetNodeNext(a, tbl, 3, 6)
	if NodeNext(a, tbl, 3) != 6 || !NodeClearedByCollector(a, tbl, 3) || NodeVal(a, tbl, 3) != value.Nil {
		t.Errorf("after SetNodeNext(6): next %d, marked %v", NodeNext(a, tbl, 3), NodeClearedByCollector(a, tbl, 3))
	}
	SetNode(a, tbl, 3, value.NumberValue(7), value.True, 5)
	if NodeClearedByCollector(a, tbl, 3) || NodeNext(a, tbl, 3) != 5 {
		t.Errorf("SetNode left the mark or a wrong link: marked %v, next %d", NodeClearedByCollector(a, tbl, 3), NodeNext(a, tbl, 3))
	}
	// gen and metatable.
	if TableGen(a, tbl) != 0 {
		t.Errorf("initial gen != 0")
	}
	mt := AllocTable(a, 0, 0)
	SetTableMeta(a, tbl, mt)
	if TableMetaRef(a, tbl) != mt {
		t.Errorf("metaRef")
	}
	if !TableHasMeta(a, tbl) {
		t.Errorf("hasMeta flag")
	}
	if TableGen(a, tbl) != 1 {
		t.Errorf("setMeta should bump gen, got %d", TableGen(a, tbl))
	}
	BumpGen(a, tbl)
	if TableGen(a, tbl) != 2 {
		t.Errorf("BumpGen failed")
	}
}

func TestClosureLayout(t *testing.T) {
	a := arena.New(arena.Options{})
	lc := AllocLuaClosure(a, 17, 3)
	if IsHostClosure(a, lc) {
		t.Errorf("Lua closure misclassified as host")
	}
	if ClosureProtoID(a, lc) != 17 {
		t.Errorf("protoID: %d", ClosureProtoID(a, lc))
	}
	if ClosureNUpvals(a, lc) != 3 {
		t.Errorf("nupvals: %d", ClosureNUpvals(a, lc))
	}
	uv := AllocClosedUpvalue(a, value.NumberValue(99))
	SetClosureUpvalRef(a, lc, 1, uv)
	if ClosureUpvalRef(a, lc, 1) != uv {
		t.Errorf("upvalRef")
	}

	hc := AllocHostClosure(a, 5, 2)
	if !IsHostClosure(a, hc) {
		t.Errorf("Host closure misclassified")
	}
	SetHostClosureUpval(a, hc, 0, value.True)
	if HostClosureUpval(a, hc, 0) != value.True {
		t.Errorf("host upval")
	}
}

func TestUpvalueOpenChain(t *testing.T) {
	a := arena.New(arena.Options{})
	th := arena.GCRef(0x1000) // fake threadRef, no real thread needed
	tail := AllocOpenUpvalue(a, th, 5, 0)
	mid := AllocOpenUpvalue(a, th, 7, tail)
	head := AllocOpenUpvalue(a, th, 9, mid) // descending chain: 9 -> 7 -> 5
	if UpvalIsClosed(a, head) || UpvalIsClosed(a, mid) || UpvalIsClosed(a, tail) {
		t.Fatalf("open upvals reported closed")
	}
	if UpvalStackIdx(a, head) != 9 || UpvalStackIdx(a, mid) != 7 || UpvalStackIdx(a, tail) != 5 {
		t.Errorf("stackIdx")
	}
	if UpvalNextOpen(a, head) != mid || UpvalNextOpen(a, mid) != tail || UpvalNextOpen(a, tail) != 0 {
		t.Errorf("nextOpen chain broken")
	}
	// Close mid: copy the current stack value in, flip the flag.
	CloseUpvalue(a, mid, value.NumberValue(123))
	if !UpvalIsClosed(a, mid) {
		t.Fatalf("mid should be closed")
	}
	if v := UpvalClosedValue(a, mid); !value.IsNumber(v) || value.AsNumber(v) != 123 {
		t.Errorf("closed value lost")
	}
	// head remains open; the nextOpen chain has not yet been adjusted by the caller (this test only verifies unit behavior).
	if UpvalIsClosed(a, head) {
		t.Errorf("head should remain open")
	}
}

func TestThreadLayout(t *testing.T) {
	a := arena.New(arena.Options{})
	th := AllocThread(a, 16, 8)
	if OTypeOf(HeaderOf(a, th)) != OBJ_THREAD {
		t.Fatalf("otype")
	}
	if ThreadStatusOf(a, th) != StatusSuspended {
		t.Errorf("initial status")
	}
	if ThreadStackCap(a, th) != 16 {
		t.Errorf("stackCap: %d", ThreadStackCap(a, th))
	}
	if ThreadCICap(a, th) != 8 {
		t.Errorf("ciCap: %d", ThreadCICap(a, th))
	}
	if ThreadTop(a, th) != 0 {
		t.Errorf("initial top")
	}
	SetThreadTop(a, th, 5)
	if ThreadTop(a, th) != 5 || ThreadStackCap(a, th) != 16 {
		t.Errorf("SetThreadTop corrupted cap")
	}
	SetThreadStatus(a, th, StatusRunning)
	if ThreadStatusOf(a, th) != StatusRunning {
		t.Errorf("status update")
	}
	SetThreadValueStackAt(a, th, 3, value.NumberValue(42))
	if v := ThreadValueStackAt(a, th, 3); !value.IsNumber(v) || value.AsNumber(v) != 42 {
		t.Errorf("stack slot")
	}
}

func TestUserdataLayout(t *testing.T) {
	a := arena.New(arena.Options{})
	ud := AllocUserdata(a, 13)
	if OTypeOf(HeaderOf(a, ud)) != OBJ_USERDATA {
		t.Fatalf("otype")
	}
	if UserdataLen(a, ud) != 13 {
		t.Errorf("len: %d", UserdataLen(a, ud))
	}
	payload := UserdataPayload(a, ud)
	for i := range payload {
		payload[i] = byte(i + 1)
	}
	got := UserdataPayload(a, ud)
	for i, b := range got {
		if b != byte(i+1) {
			t.Errorf("payload[%d] = %d", i, b)
		}
	}
	mt := AllocTable(a, 0, 0)
	SetUserdataMeta(a, ud, mt)
	if UserdataMetaRef(a, ud) != mt {
		t.Errorf("metaRef")
	}
	if FlagsOf(HeaderOf(a, ud))&udFlagHasMeta == 0 {
		t.Errorf("hasMeta flag")
	}
}

// TestObjectSizeFormulas: cross-checks the word-count formulas in 06 §1.3 (the most critical engineering contract).
func TestObjectSizeFormulas(t *testing.T) {
	cases := []struct {
		name string
		got  uint32
		want uint32
	}{
		{"String len=0", stringWords(0), 2 + 1}, // 2 + ceil((0+1)/8) = 3
		{"String len=7", stringWords(7), 2 + 1}, // 2 + ceil(8/8) = 3
		{"String len=8", stringWords(8), 2 + 2}, // 2 + ceil(9/8) = 4
		{"String len=15", stringWords(15), 2 + 2},
		{"String len=16", stringWords(16), 2 + 3},
		{"Userdata len=0", userdataWords(0), 4},
		{"Userdata len=7", userdataWords(7), 5},
		{"Userdata len=8", userdataWords(8), 5},
		{"Userdata len=9", userdataWords(9), 6},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, c.got, c.want)
		}
	}
}

// TestNodeIfInside: the accessor for an index that was not taken from the
// table's current state answers only for the table's own nodes.
func TestNodeIfInside(t *testing.T) {
	a := arena.New(arena.Options{})
	tbl := AllocTable(a, 0, 4)
	// A second table follows tbl in the arena, its head and then its nodes,
	// so an index far enough past tbl's block finds a key there if nothing
	// stops it.
	next := AllocTable(a, 0, 4)
	key := value.NumberValue(7)
	for i := uint32(0); i < 4; i++ {
		SetNode(a, tbl, i, key, value.NumberValue(float64(i)), -1)
		SetNode(a, next, i, key, value.NumberValue(100), -1)
	}
	for i := uint32(0); i < 4; i++ {
		k, v, ok := NodeIfInside(a, tbl, i)
		if !ok || k != key || v != value.NumberValue(float64(i)) {
			t.Errorf("node %d: got (%x, %x, %v)", i, uint64(k), uint64(v), ok)
		}
	}
	for _, i := range []uint32{4, 5, 7, 1 << 20} {
		if k, v, ok := NodeIfInside(a, tbl, i); ok || k != value.Nil || v != value.Nil {
			t.Errorf("index %d is outside a table of 4 nodes: got (%x, %x, %v)", i, uint64(k), uint64(v), ok)
		}
	}
	// A table without a hash part records hmask 0, like one with a single node.
	plain := AllocTable(a, 2, 0)
	if TableHMask(a, plain) != 0 || TableNodeRef(a, plain) != 0 {
		t.Fatalf("a table without a hash part: hmask %d, nodeRef %d", TableHMask(a, plain), TableNodeRef(a, plain))
	}
	if _, _, ok := NodeIfInside(a, plain, 0); ok {
		t.Errorf("index 0 of a table without a hash part was accepted")
	}
	one := AllocTable(a, 0, 1)
	if _, _, ok := NodeIfInside(a, one, 0); !ok {
		t.Errorf("index 0 of a table with one node was refused")
	}
	if _, _, ok := NodeIfInside(a, one, 1); ok {
		t.Errorf("index 1 of a table with one node was accepted")
	}
}

// TestTableGetStr: the raw string-key lookup the collector uses follows the collision
// chain from the key's main position, answers Nil for a key that is absent or whose
// entry was removed, and works on a table without a hash part.
func TestTableGetStr(t *testing.T) {
	a := arena.New(arena.Options{})
	// Three strings with the same main position in a table of four nodes.
	const hash = 6
	str := func(s string) arena.GCRef { return AllocString(a, []byte(s), hash) }
	first, second, removed, absent := str("first"), str("second"), str("removed"), str("absent")
	key := func(ref arena.GCRef) value.Value { return value.MakeGC(value.TagString, ref) }

	tbl := AllocTable(a, 0, 4)
	main := uint32(hash & 3)
	SetNode(a, tbl, main, key(first), value.NumberValue(1), 0)
	SetNode(a, tbl, 0, key(removed), value.Nil, 3)
	SetNode(a, tbl, 3, key(second), value.NumberValue(2), -1)

	if v := TableGetStr(a, tbl, first); v != value.NumberValue(1) {
		t.Errorf("the key at its main position reads %x, want 1", uint64(v))
	}
	if v := TableGetStr(a, tbl, second); v != value.NumberValue(2) {
		t.Errorf("the key at the end of the chain reads %x, want 2", uint64(v))
	}
	if v := TableGetStr(a, tbl, removed); v != value.Nil {
		t.Errorf("a removed key reads %x, want nil", uint64(v))
	}
	if v := TableGetStr(a, tbl, absent); v != value.Nil {
		t.Errorf("an absent key reads %x, want nil", uint64(v))
	}
	// A number with the bits of nothing in the table, and DeadKey, match no string.
	SetNode(a, tbl, 1, DeadKey, value.Nil, -1)
	other := AllocString(a, []byte("other"), 1)
	if v := TableGetStr(a, tbl, other); v != value.Nil {
		t.Errorf("a key whose main position holds DeadKey reads %x, want nil", uint64(v))
	}
	if v := TableGetStr(a, AllocTable(a, 4, 0), first); v != value.Nil {
		t.Errorf("a table without a hash part reads %x, want nil", uint64(v))
	}
	one := AllocTable(a, 0, 1)
	SetNode(a, one, 0, key(second), value.True, -1)
	if v := TableGetStr(a, one, second); v != value.True {
		t.Errorf("a table of one node reads %x, want true", uint64(v))
	}
}
