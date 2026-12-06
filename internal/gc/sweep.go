package gc

import (
	"github.com/Liam0205/wangshu/internal/arena"
	"github.com/Liam0205/wangshu/internal/object"
	"github.com/Liam0205/wangshu/internal/value"
)

// sweep walks the gcnext sweep chain, reclaiming dead-white objects (06 §8.1).
//
// Reclaim = unlink from the sweep chain + return the bytes to the arena
// freelist (06 §2: fixed-size size-class buckets / first-fit for LARGE). Once
// returned, the block's contents are treated as dirty memory and zeroed by
// AllocBytes on reuse.
//
// Note: this function still accumulates liveBytesAfterSweep to drive pacing (06 §8.3).
func (c *Collector) sweep() {
	c.liveBytesAfterSweep = 0
	dead := c.deadWhite()
	current := c.currentWhite

	var prev arena.GCRef
	ref := c.sweepHead
	for !ref.IsNull() {
		h := object.HeaderOf(c.a, ref)
		next := object.GCNextOf(h)
		if object.ColorOf(h) == dead && !object.IsFixed(h) {
			// Dead object: unlink from the chain + return to the freelist.
			c.unlinkSweep(prev, ref, next)
			c.freeObject(ref, object.OTypeOf(h))
		} else {
			// Live object: flip to currentWhite, pending the next round's decision,
			// and drop what this round wrote into its scratch flags (markMetatable).
			h = object.ClearScratchFlags(object.SetColor(h, current))
			object.SetHeader(c.a, ref, h)
			c.liveBytesAfterSweep += uint64(c.objectBytes(ref, object.OTypeOf(h)))
			prev = ref
		}
		ref = next
	}
}

// unlinkSweep removes ref from the sweep chain.
func (c *Collector) unlinkSweep(prev, ref, next arena.GCRef) {
	if prev.IsNull() {
		c.sweepHead = next
		return
	}
	hp := object.HeaderOf(c.a, prev)
	object.SetHeader(c.a, prev, object.SetGCNext(hp, next))
}

// freeObject reclaims a single dead object: type-specific index cleanup + returning
// the bytes to the arena freelist.
//
// Sizes always go through object.SizeOf / the attachment-block Bytes helpers (single
// source of truth) — if the freed size is off by even one word, the freelist puts the
// block in the wrong size-class bucket and adjacent objects overlap in memory on reuse.
//
//   - String: first unlink from the intern table (the hash must be read before Free
//     overwrites word0/word1).
//   - Table: the attached array/node blocks are returned along with it (attachment blocks
//     are owned exclusively by the header object; when rehash swaps segments the old segment
//     has already been explicitly returned by rawtable, so only the current segment remains
//     here, with no double free).
//   - Closure: a host closure notifies the registry to release its slot reference.
//   - Userdata: clear the hasFinalizer entry (prevents a stale record from blocking the __gc
//     registration of a new userdata after block reuse).
//   - Thread: header + value-stack/CallInfo attachment blocks. A coroutine's thread object has
//     neither (its stacks are the runtime's own segments, freed through ReleaseThreads), so
//     only the head is freed.
func (c *Collector) freeObject(ref arena.GCRef, ot object.OBJType) {
	switch ot {
	case object.OBJ_STRING:
		c.removeFromStringTable(ref)
	case object.OBJ_TABLE:
		if arr := object.TableArrayRef(c.a, ref); !arr.IsNull() {
			c.a.Free(arr, object.TableArrayBytes(object.TableASize(c.a, ref)))
		}
		if node := object.TableNodeRef(c.a, ref); !node.IsNull() {
			c.a.Free(node, object.TableNodeBytes(object.TableHSize(c.a, ref)))
		}
	case object.OBJ_CLOSURE:
		if c.releaseHostFn != nil && object.IsHostClosure(c.a, ref) {
			c.releaseHostFn(object.ClosureProtoID(c.a, ref))
		}
	case object.OBJ_USERDATA:
		delete(c.hasFinalizer, ref)
	case object.OBJ_THREAD:
		if stk := object.ThreadValueStackRef(c.a, ref); !stk.IsNull() {
			c.a.Free(stk, object.ThreadStackBytes(object.ThreadStackCap(c.a, ref)))
		}
		if cis := object.ThreadCallInfoRef(c.a, ref); !cis.IsNull() {
			c.a.Free(cis, object.ThreadCIBytes(object.ThreadCICap(c.a, ref)))
		}
	}
	// The header object itself. SizeOf reads header fields, so the cleanup above must
	// complete before Free overwrites word0.
	c.a.Free(ref, object.SizeOf(c.a, ref, ot))
	// Userdata's __gc has already been split out in separateFinalizers (06 §10); nothing to do here.
}

// objectBytes returns the live byte count of the header object (for pacing stats),
// **including the attachment blocks of Table/Thread**: the allocation side (AllocCharge)
// counts the full size, so counting only the header on the stats side would make
// liveBytesAfterSweep underestimate resident large tables by orders of magnitude →
// threshold = live×pause too small → GC frequency far exceeding the design intent
// (the main drag in the binary-trees pattern).
// The header object itself goes through object.SizeOf (single source of truth); attachment
// blocks are added per their layout.
func (c *Collector) objectBytes(ref arena.GCRef, ot object.OBJType) uint32 {
	n := object.SizeOf(c.a, ref, ot)
	switch ot {
	case object.OBJ_TABLE:
		if !object.TableArrayRef(c.a, ref).IsNull() {
			n += object.TableArrayBytes(object.TableASize(c.a, ref))
		}
		if !object.TableNodeRef(c.a, ref).IsNull() {
			n += object.TableNodeBytes(object.TableHSize(c.a, ref))
		}
	case object.OBJ_THREAD:
		if !object.ThreadValueStackRef(c.a, ref).IsNull() {
			n += object.ThreadStackBytes(object.ThreadStackCap(c.a, ref))
		}
		if !object.ThreadCallInfoRef(c.a, ref).IsNull() {
			n += object.ThreadCIBytes(object.ThreadCICap(c.a, ref))
		}
	}
	return n
}

// separateFinalizers (06 §10): splits out the dead-white userdata in finalizeList this round,
// marks their reachable graphs resurrected, and moves them into the toRunFinalizers queue.
//
// M5 stage: userdata `__gc` registration is wired in once M11 metatables land; in P1 this
// function is a placeholder — per entry it keeps the still-live ones and moves out the
// dead-white ones (the actual resurrection logic will be filled in after metatables land).
func (c *Collector) separateFinalizers() {
	if len(c.finalizeList) == 0 {
		return
	}
	dead := c.deadWhite()
	keep := c.finalizeList[:0]
	for _, ud := range c.finalizeList {
		if ud.IsNull() {
			continue
		}
		h := object.HeaderOf(c.a, ud)
		if object.ColorOf(h) == dead {
			// "Resurrect": mark black, and (after M11) recursively mark its __gc function
			// and reachable objects.
			object.SetHeader(c.a, ud, object.SetColor(h, object.ColorBlack))
			c.toRunFinalizers = append(c.toRunFinalizers, ud)
		} else {
			keep = append(keep, ud)
		}
	}
	c.finalizeList = keep
}

// clearWeakTables (06 §8.4 + 07 §13) walks weakList, with the mode each table had when it
// was marked, and removes the entries whose weak side refers to an object that was not
// reached.
//
// A string is never removed: 5.1's iscleared marks a string it finds on the weak side and
// keeps the entry ("strings are `values', so are never weak"). clearWeakTable marks them
// as it goes, so whether a string is alive is only settled once every weak table has been
// through it. One decision needs that final color: a DEAD node whose key is a string, left
// by an entry the collector cleared in an earlier round. clearWeakTable records each such
// node whose string is not marked so far, and clearDeadStringKeys goes back to the recorded
// nodes afterwards, so that the outcome does not depend on the order of the tables. Only
// those nodes are read again, not their tables: a large cache in which a few entries died
// last round costs a few nodes.
//
// A round without weak tables still goes through clearDeadStringKeys: it records nothing,
// which is what lets that function give back an array a large earlier round left behind.
func (c *Collector) clearWeakTables() {
	dead := c.deadWhite()
	for _, w := range c.weakList {
		c.clearWeakTable(w, dead)
	}
	c.clearDeadStringKeys(dead)
	c.weakList = c.weakList[:0]
}

// clearWeakTable handles one weak table, following 5.1's cleartable, which tests
// `iscleared(key) || iscleared(value)` for every entry that has a value: a key that is a
// string is marked, and the value is looked at, and marked if it is a string, only when
// the key did not die. A DEAD node whose key is a string that is not marked yet goes to
// unsettledKeys.
func (c *Collector) clearWeakTable(w weakTable, dead uint8) {
	t := w.t
	// Array segment.
	if w.weakVal {
		asize := object.TableASize(c.a, t)
		for i := uint32(0); i < asize; i++ {
			if c.deadOnWeakSide(object.TableArrayAt(c.a, t, i), dead) {
				object.SetTableArrayAt(c.a, t, i, value.Nil)
			}
		}
	}
	// Hash segment.
	// A cleared entry becomes a DEAD node, as on the rawSet delete path and in 5.1's
	// cleartable: the value goes, the chain link stays (the node may sit in the middle
	// of a collision chain whose later entries must remain reachable), and the key
	// stays too, so a traversal standing on the entry can continue from it. Only a key
	// whose object is dead is replaced by DeadKey. A node that was DEAD already loses
	// such a key the same way (clearDeadKeys does this for strong tables).
	hsize := object.TableHSize(c.a, t)
	cleared := false
	for i := uint32(0); i < hsize; i++ {
		k := object.NodeKey(c.a, t, i)
		v := object.NodeVal(c.a, t, i)
		if v == value.Nil {
			// FREE or DEAD node.
			if !c.refIsDead(k, dead) {
				continue
			}
			if value.Tag(k) == value.TagString {
				// An entry of a table still to come may mark this string.
				c.unsettledKeys = append(c.unsettledKeys, deadNode{t: t, i: i})
				continue
			}
			object.SetNode(c.a, t, i, object.DeadKey, value.Nil, object.NodeNext(c.a, t, i))
			cleared = true
			continue
		}
		// The strong side was marked by scanTable, so only the weak side is read.
		keyDead := w.weakKey && c.deadOnWeakSide(k, dead)
		valDead := !keyDead && w.weakVal && c.deadOnWeakSide(v, dead)
		if !keyDead && !valDead {
			continue
		}
		if keyDead {
			object.SetNode(c.a, t, i, object.DeadKey, value.Nil, object.NodeNext(c.a, t, i))
		} else {
			// Only the value was dead. The node is marked, so that from the
			// next collection on it does not keep a string key alive
			// (scanTable).
			object.ClearNodeValue(c.a, t, i)
			if value.Tag(k) == value.TagString {
				c.clearedStringKeyed++
			}
		}
		cleared = true
	}
	if cleared {
		// A LIVE node lost its value or a node changed its key: gen-only IC
		// consumers must be invalidated (the gen contract in crescent's
		// rawtable.go). One bump per table is enough; consumers only compare
		// gen for equality.
		object.BumpGen(c.a, t)
	}
}

// clearDeadStringKeys goes back to the DEAD nodes clearWeakTable left alone, now that every
// weak table has marked the strings it holds, and replaces the keys that are still dead
// with DeadKey. It leaves unsettledKeys empty.
func (c *Collector) clearDeadStringKeys(dead uint8) {
	var bumped arena.GCRef
	for _, n := range c.unsettledKeys {
		if !c.refIsDead(object.NodeKey(c.a, n.t, n.i), dead) {
			continue
		}
		object.SetNode(c.a, n.t, n.i, object.DeadKey, value.Nil, object.NodeNext(c.a, n.t, n.i))
		if n.t != bumped {
			// The node no longer holds its key (gen contract, rawtable.go). The nodes
			// of one table are adjacent in the list, so this is once per table.
			object.BumpGen(c.a, n.t)
			bumped = n.t
		}
	}
	// The backing array is kept for the collections to come, unless it is larger than
	// minKeptUnsettledKeys and this is the unsettledKeysIdleRounds-th collection in a row
	// with no use for a quarter of it: neither nodes recorded nor entries cleared whose
	// nodes the next collection may record.
	used := len(c.unsettledKeys)
	if c.clearedStringKeyed > used {
		used = c.clearedStringKeyed
	}
	c.clearedStringKeyed = 0
	if used < cap(c.unsettledKeys)/4 {
		c.unsettledKeysIdle++
	} else {
		c.unsettledKeysIdle = 0
	}
	if cap(c.unsettledKeys) > minKeptUnsettledKeys && c.unsettledKeysIdle >= unsettledKeysIdleRounds {
		c.unsettledKeys = nil
		c.unsettledKeysIdle = 0
	} else {
		c.unsettledKeys = c.unsettledKeys[:0]
	}
}

// deadOnWeakSide is 5.1's iscleared for the key or the value of a weak table's entry: it
// reports whether v refers to an object that was not reached. A string never counts as
// dead; one that was not reached is blackened here (it has no children, so it needs no
// gray stack), which is what keeps strings in weak tables.
func (c *Collector) deadOnWeakSide(v value.Value, dead uint8) bool {
	if !value.IsCollectable(v) {
		return false
	}
	ref := value.GCRefOf(v)
	h := object.HeaderOf(c.a, ref)
	if object.ColorOf(h) != dead {
		return false
	}
	if value.Tag(v) == value.TagString {
		object.SetHeader(c.a, ref, object.SetColor(h, object.ColorBlack))
		return false
	}
	return true
}

// clearDeadKeys walks the strong tables that scanTable found holding a DEAD node with a
// collectable key, and replaces every such key whose object is dead-white with DeadKey, so
// that no node refers to an object the sweep is about to free. The node stays DEAD and keeps
// its chain link.
func (c *Collector) clearDeadKeys() {
	if len(c.deadKeyList) == 0 {
		return
	}
	dead := c.deadWhite()
	for _, t := range c.deadKeyList {
		hsize := object.TableHSize(c.a, t)
		cleared := false
		for i := uint32(0); i < hsize; i++ {
			if object.NodeVal(c.a, t, i) != value.Nil || !c.refIsDead(object.NodeKey(c.a, t, i), dead) {
				continue
			}
			object.SetNode(c.a, t, i, object.DeadKey, value.Nil, object.NodeNext(c.a, t, i))
			cleared = true
		}
		if cleared {
			// The node no longer holds its key (gen contract, rawtable.go).
			object.BumpGen(c.a, t)
		}
	}
	c.deadKeyList = c.deadKeyList[:0]
}

func (c *Collector) refIsDead(v value.Value, dead uint8) bool {
	if !value.IsCollectable(v) {
		return false
	}
	h := object.HeaderOf(c.a, value.GCRefOf(v))
	return object.ColorOf(h) == dead
}
