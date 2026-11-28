package gc

import (
	"github.com/Liam0205/wangshu/internal/arena"
	"github.com/Liam0205/wangshu/internal/object"
	"github.com/Liam0205/wangshu/internal/value"
)

// markRoots seeds the gray stack from the R1..R9 root set (06 §5.1).
func (c *Collector) markRoots() {
	c.gray = c.gray[:0]
	c.modeKey = c.findInterned(modeName)
	c.modeCacheMeta = [modeCacheSize]arena.GCRef{}
	c.markRef(c.roots.Globals)
	c.markRef(c.roots.Registry)
	c.markRef(c.roots.MainThread)
	c.markRef(c.roots.RunningThread)
	for _, th := range c.roots.Threads {
		c.markRef(th)
	}
	if c.roots.ProgramStringRefs != nil {
		c.roots.ProgramStringRefs(func(ref arena.GCRef) { c.markRef(ref) })
	}
	for _, mt := range c.roots.TypeMetatables {
		c.markRef(mt)
	}
	if c.roots.ExtraValues != nil {
		c.roots.ExtraValues(func(v value.Value) { c.markValue(v) })
	}
	if c.roots.ExtraRefs != nil {
		c.roots.ExtraRefs(func(ref arena.GCRef) { c.markRef(ref) })
	}
	// shadow stack (R7).
	for _, v := range c.shadow {
		c.markValue(v)
	}
}

// markValue grays and pushes a collectable Value (if it is currently dead-white).
func (c *Collector) markValue(v value.Value) {
	if !value.IsCollectable(v) {
		return
	}
	c.markRef(value.GCRefOf(v))
}

// markRef grays and pushes the object pointed to by ref (if it is currently dead-white).
func (c *Collector) markRef(ref arena.GCRef) {
	if ref.IsNull() {
		return
	}
	h := object.HeaderOf(c.a, ref)
	if object.IsFixed(h) {
		return
	}
	color := object.ColorOf(h)
	if color != c.deadWhite() {
		return // already gray/black/or current-white (processed or newly born), skip
	}
	object.SetHeader(c.a, ref, object.SetColor(h, object.ColorGray))
	c.gray = append(c.gray, ref)
}

// markAll drains the gray stack until empty.
func (c *Collector) markAll() {
	for len(c.gray) > 0 {
		n := len(c.gray) - 1
		ref := c.gray[n]
		c.gray = c.gray[:n]
		// blacken on pop (a string is a leaf but takes the same path; scanObject is a no-op).
		h := object.HeaderOf(c.a, ref)
		object.SetHeader(c.a, ref, object.SetColor(h, object.ColorBlack))
		c.scanObject(ref, object.OTypeOf(h))
	}
}

// scanObject traverses the GCRef-bearing fields of a head object (06 §5.2).
func (c *Collector) scanObject(ref arena.GCRef, ot object.OBJType) {
	switch ot {
	case object.OBJ_STRING:
		// leaf, no child references.
	case object.OBJ_TABLE:
		c.scanTable(ref)
	case object.OBJ_CLOSURE:
		c.scanClosure(ref)
	case object.OBJ_USERDATA:
		c.markRef(object.UserdataMetaRef(c.a, ref))
		c.markRef(object.UserdataEnvRef(c.a, ref))
	case object.OBJ_THREAD:
		c.scanThread(ref)
	case object.OBJ_UPVAL:
		// closed: scan the self-held value; open: its value lives in the owner thread's
		// stack slot, which the owner's scan reaches only while the owner itself is reached.
		if object.UpvalIsClosed(c.a, ref) {
			c.markValue(object.UpvalClosedValue(c.a, ref))
		} else if c.roots.OpenUpvalue != nil {
			c.markValue(c.roots.OpenUpvalue(ref))
		}
	}
}

// modeName is the metatable field that makes a table weak.
var modeName = []byte("__mode")

// weakMode reads __mode from t's metatable: the weak side is decided anew each time a
// table is marked, as traversetable does in 5.1, so a script that changes the field of a
// metatable changes every table that uses it from the next collection on (07 §13.2). The
// field counts when it is a string; 'k' in it makes the keys weak and 'v' the values. The
// whole string is searched, where 5.1 stops at the first NUL byte (#355).
//
// The object graph does not change while marking, so what a metatable says is looked up
// once per collection and remembered: a heap of objects with metatables has few distinct
// ones.
func (c *Collector) weakMode(t arena.GCRef) (weakKey, weakVal bool) {
	mt := object.TableMetaRef(c.a, t)
	if mt.IsNull() || c.modeKey.IsNull() {
		// No metatable, or no string "__mode" exists at all, so no table has that field.
		return false, false
	}
	slot := modeSlot(mt)
	if c.modeCacheMeta[slot] != mt {
		var bits uint8
		mode := object.TableGetStr(c.a, mt, c.modeKey)
		if value.Tag(mode) == value.TagString {
			for _, b := range object.StringBytes(c.a, value.GCRefOf(mode)) {
				switch b {
				case 'k':
					bits |= modeWeakKey
				case 'v':
					bits |= modeWeakVal
				}
			}
		}
		c.modeCacheMeta[slot], c.modeCacheBits[slot] = mt, bits
	}
	bits := c.modeCacheBits[slot]
	return bits&modeWeakKey != 0, bits&modeWeakVal != 0
}

// modeSlot spreads a metatable's address over the mode cache (Fibonacci hashing; the top
// eight bits index modeCacheSize = 256 slots).
func modeSlot(mt arena.GCRef) uint8 {
	return uint8(uint64(mt) * 0x9E3779B97F4A7C15 >> 56)
}

// scanTable: all array-segment slots + hash node key/val + metaRef.
//
// Weak-table exception (06 §8.4): the weak side of a weak table is not marked, and the
// table is registered in weakList together with the mode read here. clearWeakTables
// then marks the strings on that side (a string is never removed from a weak table) and
// removes the entries whose object died.
func (c *Collector) scanTable(t arena.GCRef) {
	weakKey, weakVal := c.weakMode(t)
	// Array segment: keys are numbers, so weak keys have no effect; values are governed by weakVal.
	asize := object.TableASize(c.a, t)
	for i := uint32(0); i < asize; i++ {
		v := object.TableArrayAt(c.a, t, i)
		if !weakVal {
			c.markValue(v)
		}
	}
	// Hash segment.
	hsize := object.TableHSize(c.a, t)
	deadKeys := false
	for i := uint32(0); i < hsize; i++ {
		k := object.NodeKey(c.a, t, i)
		v := object.NodeVal(c.a, t, i)
		if v == value.Nil {
			// FREE or DEAD node. The key of a DEAD node is kept only so that
			// next(t, key) finds it, and whoever can still pass that key holds
			// it: the node does not keep the key's object alive (5.1
			// traversetable / removeentry). If nothing else does,
			// clearWeakTables or clearDeadKeys replaces the key before the
			// sweep frees the object.
			//
			// A string that a store of nil left behind is the exception and is
			// marked: an equal string can be created again after this one is
			// gone, and a collection would then decide whether the new one
			// finds this node or is inserted as a new key. The cost is memory:
			// such a string lives until the node is taken over or the table is
			// rehashed, so a table that is cleared in place and then left alone
			// keeps all the string keys it held (06 §8.4).
			//
			// The exception does not extend to a node the collector made by
			// clearing the entry of a weak table. When that happens depends on
			// the collector to begin with, and keeping those strings would have
			// a cache with string keys and weak values hold every key it ever
			// had.
			if value.Tag(k) == value.TagString && !object.NodeClearedByCollector(c.a, t, i) {
				c.markValue(k)
			} else if value.IsCollectable(k) {
				deadKeys = true
			}
			continue
		}
		if !weakKey {
			c.markValue(k)
		}
		if !weakVal {
			c.markValue(v)
		}
	}
	c.markRef(object.TableMetaRef(c.a, t))
	if weakKey || weakVal {
		c.weakList = append(c.weakList, weakTable{t: t, weakKey: weakKey, weakVal: weakVal})
	} else if deadKeys {
		c.deadKeyList = append(c.deadKeyList, t)
	}
}

// scanClosure: a Lua closure scans upvalRef[]; a host closure scans its direct Value upvalues.
func (c *Collector) scanClosure(cl arena.GCRef) {
	n := uint32(object.ClosureNUpvals(c.a, cl))
	if object.IsHostClosure(c.a, cl) {
		for i := uint32(0); i < n; i++ {
			c.markValue(object.HostClosureUpval(c.a, cl, uint16(i)))
		}
	} else {
		for i := uint32(0); i < n; i++ {
			c.markRef(object.ClosureUpvalRef(c.a, cl, uint16(i)))
		}
	}
}

// scanThread: value stack [0,top) + open upvalue chain + resumeFrom. The closure/Value
// fields of CallInfo frames are determined by the CallInfo layout fixed in 05; once M9
// wires up the interpreter the scan details are expanded, for now only the value stack and
// openUpvalues are scanned.
func (c *Collector) scanThread(th arena.GCRef) {
	top := object.ThreadTop(c.a, th)
	for i := uint32(0); i < top; i++ {
		c.markValue(object.ThreadValueStackAt(c.a, th, i))
	}
	// Open upvalue chain (descending order)
	uv := object.ThreadOpenUpvalHead(c.a, th)
	for !uv.IsNull() {
		c.markRef(uv)
		uv = object.UpvalNextOpen(c.a, uv)
	}
	c.markRef(object.ThreadResumeFrom(c.a, th))
	if c.roots.ScanThread != nil {
		c.roots.ScanThread(th, c.markValue, c.markRef)
	}
}

// deadWhite returns this cycle's collection color (= last cycle's currentWhite).
func (c *Collector) deadWhite() uint8 { return c.currentWhite ^ 1 }
