// Table object layout (01 §5.2, incl. backfill: word5 high 32 bits = gen generation):
//
//	word0: GCHeader (otype=TABLE; flags bit0 = has metatable)
//	word1: [31:0] asize (array slot count) | [63:32] hmask (hash slot count-1, power of two)
//	word2: arrayRef  (GCRef→ Value[asize])
//	word3: nodeRef   (GCRef→ Node[hmask+1])
//	word4: metaRef   (GCRef→ metatable Table, or 0)
//	word5: [31:0] lastfree (hash free-slot search cursor) | [63:32] gen (IC generation)
//
// Node (hash slot, 3 words = 24 bytes):
//
//	word0: key   (Value)
//	word1: val   (Value)
//	word2: [31:0] next (int32, links into collision chain; -1=none) | [32] cleared by
//	       the collector | [63:33] reserved
//
// A node is FREE (key Nil, val Nil, next -1), LIVE (key and val non-Nil) or DEAD
// (key non-Nil, val Nil: the key was deleted and stays in place so that
// next(t, key) still finds it; crescent's growArray leaves the same kind of node
// behind for a key whose value it moved into the array part). The key of a DEAD
// node is the key that was deleted or moved, or DeadKey once the collector has
// found the key's object dead. crescent's rawtable.go owns the transitions. Bit
// 32 of word2 tells the two sources of a
// DEAD node apart while its key is still an object: it is set on a node whose
// value the collector cleared (an entry of a weak table) and clear on one a
// store of nil made. A node whose key the collector replaced with DeadKey has
// the bit clear; nothing reads it there.
//
// Key point: the Table head is a 6-word head object; the array/node segments are
// attached blocks without a GCHeader.
package object

import (
	"github.com/Liam0205/wangshu/internal/arena"
	"github.com/Liam0205/wangshu/internal/value"
)

const (
	tableSizesIdx    = 1 // word1: asize | hmask
	tableArrayIdx    = 2
	tableNodeIdx     = 3
	tableMetaIdx     = 4
	tableLastFreeGen = 5 // word5: lastfree | gen
	tableHeadWords   = 6
	nodeWords        = 3
)

// DeadKey is the key the collector leaves in a DEAD node whose key object it is
// about to free (the role of 5.1's LUA_TDEADKEY). The node stays DEAD -- a
// collection must not turn it into a node that any later insertion may use --
// but refers to no object. The value is the canonical NaN: never a table key
// ("table index is NaN"), not collectable, and unequal to every key under
// crescent's keyEqual, itself included, so no lookup matches it.
const DeadKey value.Value = 0x7FF8_0000_0000_0000

// Flag bits (GCHeader.flags, 4 bits; 01 §5.2 bit0 = hasMeta)
const (
	tableFlagHasMeta uint8 = 1 << 0
)

// The collector's scratch flags (FlagScratchMask) say, on a table, what it makes
// of the tables that have it as their metatable: TableFlagModeKnown that its
// __mode was read in this collection, the other two what it said (06 §8.4). The
// sweep clears them, so they are zero whenever a script runs, as long as every
// collection reached its sweep (FlagScratchMask).
const (
	TableFlagModeKnown uint8 = 1 << 1
	TableFlagWeakKey   uint8 = 1 << 2
	TableFlagWeakVal   uint8 = 1 << 3
)

// The mode bits lie within the scratch flags; anything else fails to compile.
var _ = [1]struct{}{}[(TableFlagModeKnown|TableFlagWeakKey|TableFlagWeakVal)&^FlagScratchMask]

// AllocTable allocates a Table head with the given pre-allocated array/hash sizes.
// When asize/hsize is 0 the corresponding attached block is not allocated
// (arrayRef/nodeRef left as 0); hsize must be a power of two or 0.
func AllocTable(a *arena.Arena, asize, hsize uint32) arena.GCRef {
	if hsize != 0 && (hsize&(hsize-1)) != 0 {
		panic("object: hsize must be a power of two")
	}
	headRef := allocateRaw(a, OBJ_TABLE, tableHeadWords, 0)
	var arrayRef, nodeRef arena.GCRef
	if asize > 0 {
		arrayRef = a.AllocWords(asize) // attached block, no GCHeader
		initArraySlots(a, arrayRef, asize)
	}
	if hsize > 0 {
		nodeRef = a.AllocWords(nodeWords * hsize)
		initNodeSlots(a, nodeRef, hsize)
	}
	hmask := uint32(0)
	if hsize > 0 {
		hmask = hsize - 1
	}
	setWordAt(a, headRef, tableSizesIdx, uint64(asize)|uint64(hmask)<<32)
	setWordAt(a, headRef, tableArrayIdx, uint64(arrayRef))
	setWordAt(a, headRef, tableNodeIdx, uint64(nodeRef))
	setWordAt(a, headRef, tableMetaIdx, 0)
	setWordAt(a, headRef, tableLastFreeGen, 0)
	return headRef
}

// TableASize / THMask / TableArrayRef / TableNodeRef / TableMetaRef field accessors.
func TableASize(a *arena.Arena, t arena.GCRef) uint32 {
	return uint32(wordAt(a, t, tableSizesIdx))
}

func TableHMask(a *arena.Arena, t arena.GCRef) uint32 {
	return uint32(wordAt(a, t, tableSizesIdx) >> 32)
}

// TableHSize returns the hash part slot count (hmask + 1, or 0 when no hash part).
func TableHSize(a *arena.Arena, t arena.GCRef) uint32 {
	w := wordAt(a, t, tableSizesIdx) >> 32
	if w == 0 && wordAt(a, t, tableNodeIdx) == 0 {
		return 0
	}
	return uint32(w) + 1
}

func TableArrayRef(a *arena.Arena, t arena.GCRef) arena.GCRef {
	return arena.GCRef(wordAt(a, t, tableArrayIdx))
}

func TableNodeRef(a *arena.Arena, t arena.GCRef) arena.GCRef {
	return arena.GCRef(wordAt(a, t, tableNodeIdx))
}

func TableMetaRef(a *arena.Arena, t arena.GCRef) arena.GCRef {
	return arena.GCRef(wordAt(a, t, tableMetaIdx))
}

// SetTableMeta sets the metatable, syncing the hasMeta flag bit + bumping gen (05 §6.5).
func SetTableMeta(a *arena.Arena, t arena.GCRef, meta arena.GCRef) {
	setWordAt(a, t, tableMetaIdx, uint64(meta))
	h := HeaderOf(a, t)
	flags := FlagsOf(h)
	if meta == 0 {
		flags &^= tableFlagHasMeta
	} else {
		flags |= tableFlagHasMeta
	}
	SetHeader(a, t, SetFlags(h, flags))
	BumpGen(a, t) // metatable changed → IC generation invalidated
}

// TableHasMeta: fast check of flags bit0.
func TableHasMeta(a *arena.Arena, t arena.GCRef) bool {
	return FlagsOf(HeaderOf(a, t))&tableFlagHasMeta != 0
}

// TableGen / BumpGen: IC generation (05 §6 / 01 §5.2 backfill).
func TableGen(a *arena.Arena, t arena.GCRef) uint32 {
	return uint32(wordAt(a, t, tableLastFreeGen) >> 32)
}

func BumpGen(a *arena.Arena, t arena.GCRef) {
	w := wordAt(a, t, tableLastFreeGen)
	gen := uint32(w>>32) + 1
	setWordAt(a, t, tableLastFreeGen, uint64(uint32(w))|uint64(gen)<<32)
}

// TableLastFree / SetTableLastFree: hash free-slot search cursor (P1 simplification:
// stores the slot index, to be revised during implementation).
func TableLastFree(a *arena.Arena, t arena.GCRef) uint32 {
	return uint32(wordAt(a, t, tableLastFreeGen))
}

func SetTableLastFree(a *arena.Arena, t arena.GCRef, lf uint32) {
	w := wordAt(a, t, tableLastFreeGen)
	setWordAt(a, t, tableLastFreeGen, uint64(lf)|(w&0xFFFFFFFF00000000))
}

// SetTableArray replaces the array segment (used by rehash): arrayRef 0 = no array segment.
func SetTableArray(a *arena.Arena, t arena.GCRef, arrayRef arena.GCRef, asize uint32) {
	w := wordAt(a, t, tableSizesIdx)
	setWordAt(a, t, tableSizesIdx, uint64(asize)|(w&0xFFFFFFFF00000000))
	setWordAt(a, t, tableArrayIdx, uint64(arrayRef))
}

// SetTableNode replaces the hash segment (used by rehash): nodeRef 0 = no hash segment
// (hmask cleared to 0 at the same time).
func SetTableNode(a *arena.Arena, t arena.GCRef, nodeRef arena.GCRef, hsize uint32) {
	hmask := uint32(0)
	if hsize > 0 {
		hmask = hsize - 1
	}
	w := wordAt(a, t, tableSizesIdx)
	setWordAt(a, t, tableSizesIdx, (w&0xFFFFFFFF)|uint64(hmask)<<32)
	setWordAt(a, t, tableNodeIdx, uint64(nodeRef))
}

// initArraySlots bulk-initializes the array segment to Nil: a raw 0 would be read
// as the number +0.0 (a valid Value), so the zero value cannot be relied upon. It
// slices the word view directly and writes in a tight loop, avoiding the per-slot
// alignment/bounds checks of SetWordAt (NEWTABLE is an allocation hot path).
func initArraySlots(a *arena.Arena, ref arena.GCRef, asize uint32) {
	w := a.Words()[ref>>3 : (ref>>3)+arena.GCRef(asize)]
	for i := range w {
		w[i] = uint64(value.Nil)
	}
}

// initNodeSlots bulk-initializes the hash segment (key/val=Nil, next=-1).
func initNodeSlots(a *arena.Arena, ref arena.GCRef, hsize uint32) {
	w := a.Words()[ref>>3 : (ref>>3)+arena.GCRef(hsize*nodeWords)]
	for i := uint32(0); i < hsize; i++ {
		base := i * nodeWords
		w[base] = uint64(value.Nil)
		w[base+1] = uint64(value.Nil)
		w[base+2] = uint64(uint32(0xFFFFFFFF))
	}
}

// AllocTableArray allocates an asize-slot array attached block (all-Nil initialized).
func AllocTableArray(a *arena.Arena, asize uint32) arena.GCRef {
	ref := a.AllocWords(asize)
	initArraySlots(a, ref, asize)
	return ref
}

// AllocTableNode allocates an hsize-slot hash attached block (key/val=Nil, next=-1).
// hsize must be a power of two.
func AllocTableNode(a *arena.Arena, hsize uint32) arena.GCRef {
	ref := a.AllocWords(nodeWords * hsize)
	initNodeSlots(a, ref, hsize)
	return ref
}

// Array segment accessors.
func TableArrayAt(a *arena.Arena, t arena.GCRef, i uint32) value.Value {
	arr := TableArrayRef(a, t)
	return value.Value(a.WordAt(arr + arena.GCRef(i*8)))
}

func SetTableArrayAt(a *arena.Arena, t arena.GCRef, i uint32, v value.Value) {
	arr := TableArrayRef(a, t)
	a.SetWordAt(arr+arena.GCRef(i*8), uint64(v))
}

// Hash node accessors (idx 0..hmask).
func NodeKey(a *arena.Arena, t arena.GCRef, idx uint32) value.Value {
	node := TableNodeRef(a, t)
	return value.Value(a.WordAt(node + arena.GCRef(idx*nodeWords*8)))
}

func NodeVal(a *arena.Arena, t arena.GCRef, idx uint32) value.Value {
	node := TableNodeRef(a, t)
	return value.Value(a.WordAt(node + arena.GCRef(idx*nodeWords*8+8)))
}

// NodeIfInside returns the key and the value of node idx when idx addresses a
// node of t: idx <= hmask and t has a node block (a table without a hash part
// records hmask 0 as well). For a caller that holds an index it did not take
// from t's current state, such as an inline cache.
func NodeIfInside(a *arena.Arena, t arena.GCRef, idx uint32) (key, val value.Value, ok bool) {
	node := TableNodeRef(a, t)
	if node == 0 || idx > TableHMask(a, t) {
		return value.Nil, value.Nil, false
	}
	base := node + arena.GCRef(idx*nodeWords*8)
	return value.Value(a.WordAt(base)), value.Value(a.WordAt(base + 8)), true
}

func NodeNext(a *arena.Arena, t arena.GCRef, idx uint32) int32 {
	node := TableNodeRef(a, t)
	return int32(a.WordAt(node + arena.GCRef(idx*nodeWords*8+16)))
}

// SetNode writes a node. The upper half of word2 becomes zero, so the node is no
// longer marked as cleared by the collector.
func SetNode(a *arena.Arena, t arena.GCRef, idx uint32, key, val value.Value, next int32) {
	node := TableNodeRef(a, t)
	base := node + arena.GCRef(idx*nodeWords*8)
	a.SetWordAt(base, uint64(key))
	a.SetWordAt(base+8, uint64(val))
	a.SetWordAt(base+16, uint64(uint32(next)))
}

// SetNodeNext changes a node's chain link and nothing else: the key, the value
// and the collector's mark stay.
func SetNodeNext(a *arena.Arena, t arena.GCRef, idx uint32, next int32) {
	node := TableNodeRef(a, t)
	ref := node + arena.GCRef(idx*nodeWords*8+16)
	a.SetWordAt(ref, a.WordAt(ref)&^0xFFFF_FFFF|uint64(uint32(next)))
}

const nodeClearedByCollector = uint64(1) << 32

// NodeClearedByCollector reports whether the node is a DEAD node the collector
// made by clearing the entry of a weak table, as opposed to one a store of nil
// made. Any later write of the node through SetNode resets it; SetNodeNext
// does not.
func NodeClearedByCollector(a *arena.Arena, t arena.GCRef, idx uint32) bool {
	node := TableNodeRef(a, t)
	return a.WordAt(node+arena.GCRef(idx*nodeWords*8+16))&nodeClearedByCollector != 0
}

// ClearNodeValue is the collector removing an entry: the value becomes Nil, the
// key and the chain link stay, and the node is marked as cleared by the collector.
func ClearNodeValue(a *arena.Arena, t arena.GCRef, idx uint32) {
	node := TableNodeRef(a, t)
	base := node + arena.GCRef(idx*nodeWords*8)
	a.SetWordAt(base+8, uint64(value.Nil))
	a.SetWordAt(base+16, a.WordAt(base+16)|nodeClearedByCollector)
}

// TableGetStr returns the value t holds under the string key (a raw get; Nil
// when the key is absent or its entry was removed). It allocates nothing and
// needs no State, so the collector can use it while marking.
func TableGetStr(a *arena.Arena, t, key arena.GCRef) value.Value {
	node := TableNodeRef(a, t)
	if node == 0 {
		return value.Nil
	}
	want := uint64(value.MakeGC(value.TagString, key))
	i := int32(StringHash(a, key) & TableHMask(a, t))
	for i >= 0 {
		base := node + arena.GCRef(uint32(i)*nodeWords*8)
		if a.WordAt(base) == want {
			return value.Value(a.WordAt(base + 8))
		}
		i = int32(a.WordAt(base + 16))
	}
	return value.Nil
}
