//go:build wangshu_p4

package peroptranslator

import (
	"testing"
	"unsafe"

	"github.com/Liam0205/wangshu/internal/arena"
	"github.com/Liam0205/wangshu/internal/object"
	"github.com/Liam0205/wangshu/internal/value"
)

// TestCallICLayout guards the byte offsets the segment-to-segment
// dispatch emit bakes as disp8 constants (issue #50 Spike 5). A struct
// reorder that moved Flags or CalleeSegAddr would silently corrupt the
// emitted `test byte [icSlot+6]` / `mov rax, [icSlot+16]` — this test
// catches it at build time instead of at SIGSEGV time.
func TestCallICLayout(t *testing.T) {
	var ic CallIC
	if got := unsafe.Offsetof(ic.Flags); got != callICFlagsByteOffset {
		t.Errorf("CallIC.Flags offset = %d, emit assumes %d", got, callICFlagsByteOffset)
	}
	if got := unsafe.Offsetof(ic.CalleeSegAddr); got != callICSegAddrByteOffset {
		t.Errorf("CallIC.CalleeSegAddr offset = %d, emit assumes %d", got, callICSegAddrByteOffset)
	}
	// ProtoID must be at offset 0 — the guard emits `cmp eax, [rdx+0]`.
	if got := unsafe.Offsetof(ic.CalleeProtoID); got != 0 {
		t.Errorf("CallIC.CalleeProtoID offset = %d, want 0", got)
	}
	// Intrinsic fields (issue #77): the segment reads IntrinsicID at
	// [icSlot+7] and IntrinsicCalleeVal at [icSlot+24].
	if got := unsafe.Offsetof(ic.IntrinsicID); got != callICIntrinsicIDByteOffset {
		t.Errorf("CallIC.IntrinsicID offset = %d, emit assumes %d", got, callICIntrinsicIDByteOffset)
	}
	if got := unsafe.Offsetof(ic.IntrinsicCalleeVal); got != callICIntrinsicValByteOffset {
		t.Errorf("CallIC.IntrinsicCalleeVal offset = %d, emit assumes %d", got, callICIntrinsicValByteOffset)
	}
}

// TestClosureHostHeaderBit checks closureHostHeaderBit against package
// object: the CALL guard tests that bit in the low 32 bits of a closure's
// header to tell a host closure, whose word1 holds a host function id, from a
// Lua closure, whose word1 holds a proto id (issue #380).
func TestClosureHostHeaderBit(t *testing.T) {
	a := arena.New(arena.Options{})
	const id = 7
	lua := object.AllocLuaClosure(a, id, 0)
	host := object.AllocHostClosure(a, id, 0)
	if object.ClosureProtoID(a, lua) != object.ClosureProtoID(a, host) {
		t.Fatalf("a Lua closure and a host closure made with id %d do not hold it in the same field", id)
	}
	for _, c := range []struct {
		name string
		ref  arena.GCRef
	}{{"Lua closure", lua}, {"host closure", host}} {
		want := object.IsHostClosure(a, c.ref)
		if got := uint32(object.HeaderOf(a, c.ref))&closureHostHeaderBit != 0; got != want {
			t.Errorf("%s: header & closureHostHeaderBit != 0 is %v, object.IsHostClosure says %v", c.name, got, want)
		}
	}
	if object.IsHostClosure(a, lua) || !object.IsHostClosure(a, host) {
		t.Errorf("object.IsHostClosure: Lua closure %v, host closure %v", object.IsHostClosure(a, lua), object.IsHostClosure(a, host))
	}
}

// TestObjectHasMetaHeaderBit ties objectHasMetaHeaderBit to package object: the
// bit is set in the header of a table and of a userdata exactly while the object
// has a metatable. The inline EQ reads it to decide whether an __eq may apply.
func TestObjectHasMetaHeaderBit(t *testing.T) {
	a := arena.New(arena.Options{})
	meta := object.AllocTable(a, 0, 0)
	table := object.AllocTable(a, 0, 0)
	ud := object.AllocUserdata(a, 8)
	bit := func(ref arena.GCRef) bool { return uint32(object.HeaderOf(a, ref))&objectHasMetaHeaderBit != 0 }
	if bit(table) || bit(ud) {
		t.Fatalf("header bit set without a metatable: table %v, userdata %v", bit(table), bit(ud))
	}
	object.SetTableMeta(a, table, meta)
	object.SetUserdataMeta(a, ud, meta)
	if !bit(table) || !bit(ud) {
		t.Errorf("header bit after setting a metatable: table %v, userdata %v, want both set", bit(table), bit(ud))
	}
	if !object.TableHasMeta(a, table) {
		t.Errorf("object.TableHasMeta is false for a table with a metatable")
	}
	object.SetTableMeta(a, table, 0)
	object.SetUserdataMeta(a, ud, 0)
	if bit(table) || bit(ud) {
		t.Errorf("header bit after clearing the metatable: table %v, userdata %v, want both clear", bit(table), bit(ud))
	}
}

// TestCallIC_ForgetIntrinsicCallee covers the slot states a collected host
// closure can meet (issue #372). Only a slot that caches exactly that closure
// changes: it becomes an empty slot again, which the segment's intrinsic guard
// rejects, and the callee the site sees next is recorded as its first. A slot
// that was Stuck already stays Stuck.
func TestCallIC_ForgetIntrinsicCallee(t *testing.T) {
	callee := uint64(value.TagFunction)<<48 | 0x1230
	other := uint64(value.TagFunction)<<48 | 0x4560
	// onFastPath is the segment's flags gate: (Flags & (IsIntrinsic|Stuck)) == IsIntrinsic.
	onFastPath := func(ic *CallIC) bool {
		return ic.Flags&(CallICFlagIsIntrinsic|CallICFlagStuck) == CallICFlagIsIntrinsic
	}

	t.Run("the cached closure", func(t *testing.T) {
		var ic CallIC
		ic.PopulateHostIntrinsic(1, callee)
		if !onFastPath(&ic) || ic.IntrinsicCalleeVal != callee {
			t.Fatalf("after the first observation: flags %#x, callee %#x", ic.Flags, ic.IntrinsicCalleeVal)
		}
		if !ic.ForgetIntrinsicCallee(callee) {
			t.Errorf("ForgetIntrinsicCallee reported that the slot did not hold the closure")
		}
		if onFastPath(&ic) {
			t.Errorf("the slot is still on the intrinsic fast path: flags %#x", ic.Flags)
		}
		if ic.IntrinsicCalleeVal == callee {
			t.Errorf("the slot still holds the closure's value")
		}
		if ic != (CallIC{}) {
			t.Errorf("the slot is not empty: %+v", ic)
		}
		if ic.ForgetIntrinsicCallee(callee) {
			t.Errorf("a second ForgetIntrinsicCallee reported that the slot held the closure")
		}
	})

	t.Run("a Lua function is seen next", func(t *testing.T) {
		// The script replaced the math function with a Lua function: the site
		// records it as a first observation and can call it directly.
		var ic CallIC
		ic.PopulateHostIntrinsic(1, callee)
		ic.ForgetIntrinsicCallee(callee)
		ic.Populate(5, 1, 4, 0)
		if id, ok := ic.CalleeProtoIDValue(); !ok || id != 5 || ic.Flags != 0 {
			t.Errorf("the slot did not take the Lua callee: proto %d (recorded %v), flags %#x", id, ok, ic.Flags)
		}
	})

	t.Run("an intrinsic is seen next", func(t *testing.T) {
		// Another closure of a math function, which may sit at the address the
		// collected one had, is alive when the site sees it: a first observation
		// as well.
		var ic CallIC
		ic.PopulateHostIntrinsic(1, callee)
		ic.ForgetIntrinsicCallee(callee)
		ic.PopulateHostIntrinsic(2, callee)
		if !onFastPath(&ic) || ic.IntrinsicID != 2 || ic.IntrinsicCalleeVal != callee {
			t.Errorf("the slot did not take the intrinsic: flags %#x, kind %d, callee %#x", ic.Flags, ic.IntrinsicID, ic.IntrinsicCalleeVal)
		}
	})

	t.Run("a slot that is Stuck", func(t *testing.T) {
		// A second math function turned up at the site before the first was
		// collected. The site stays off both fast paths for good.
		var ic CallIC
		ic.PopulateHostIntrinsic(1, callee)
		ic.PopulateHostIntrinsic(2, other)
		if ic.Flags&CallICFlagStuck == 0 {
			t.Fatalf("two intrinsics at one site did not make the slot Stuck: flags %#x", ic.Flags)
		}
		if !ic.ForgetIntrinsicCallee(callee) {
			t.Errorf("ForgetIntrinsicCallee reported that the slot did not hold the closure")
		}
		if ic.Flags&CallICFlagStuck == 0 || ic.IntrinsicCalleeVal == callee {
			t.Errorf("after the collection: flags %#x, callee %#x, want Stuck and no callee", ic.Flags, ic.IntrinsicCalleeVal)
		}
		ic.Populate(5, 1, 4, 0)
		if _, ok := ic.CalleeProtoIDValue(); ok {
			t.Errorf("observing a Lua callee populated a slot that was Stuck")
		}
	})

	t.Run("another closure", func(t *testing.T) {
		var ic CallIC
		ic.PopulateHostIntrinsic(1, other)
		if ic.ForgetIntrinsicCallee(callee) {
			t.Errorf("ForgetIntrinsicCallee reported a slot that caches another closure")
		}
		if !onFastPath(&ic) || ic.IntrinsicCalleeVal != other {
			t.Errorf("the slot changed: flags %#x, callee %#x", ic.Flags, ic.IntrinsicCalleeVal)
		}
	})

	t.Run("an empty slot", func(t *testing.T) {
		// IntrinsicCalleeVal is 0 in a slot that never saw an intrinsic; the
		// value 0 is not a function, and the flag decides anyway.
		var ic CallIC
		if ic.ForgetIntrinsicCallee(0) || ic.ForgetIntrinsicCallee(callee) {
			t.Errorf("ForgetIntrinsicCallee reported an empty slot")
		}
		if ic != (CallIC{}) {
			t.Errorf("the empty slot changed: %+v", ic)
		}
	})

	t.Run("a Lua callee", func(t *testing.T) {
		var ic CallIC
		ic.Populate(5, 1, 4, 0)
		before := ic
		if ic.ForgetIntrinsicCallee(callee) {
			t.Errorf("ForgetIntrinsicCallee reported a slot that caches a Lua callee")
		}
		if ic != before {
			t.Errorf("the slot changed: %+v, was %+v", ic, before)
		}
	})
}

// TestCallIC_SettledForIntrinsic: the dispatcher skips PopulateHostIntrinsic
// exactly where it would leave the slot's callee alone.
func TestCallIC_SettledForIntrinsic(t *testing.T) {
	callee := uint64(value.TagFunction)<<48 | 0x1230
	other := uint64(value.TagFunction)<<48 | 0x4560
	for _, c := range []struct {
		name    string
		prepare func(ic *CallIC)
		want    bool
	}{
		{"an empty slot", func(*CallIC) {}, false},
		{"the same closure and kind", func(ic *CallIC) { ic.PopulateHostIntrinsic(1, callee) }, true},
		{"another closure", func(ic *CallIC) { ic.PopulateHostIntrinsic(1, other) }, false},
		{"the same closure as another kind", func(ic *CallIC) { ic.PopulateHostIntrinsic(2, callee) }, false},
		{"a Lua slot", func(ic *CallIC) { ic.Populate(5, 1, 4, 0) }, false},
		{"a slot the closure was forgotten from", func(ic *CallIC) {
			ic.PopulateHostIntrinsic(1, callee)
			ic.ForgetIntrinsicCallee(callee)
		}, false},
		{"a slot stuck on two intrinsics", func(ic *CallIC) {
			ic.PopulateHostIntrinsic(1, callee)
			ic.PopulateHostIntrinsic(1, other)
		}, true},
		{"a slot stuck on a host function", func(ic *CallIC) { ic.Populate(0, 0, 0, CallICFlagIsHost) }, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var ic CallIC
			c.prepare(&ic)
			before := ic
			if got := ic.SettledForIntrinsic(1, callee); got != c.want {
				t.Errorf("SettledForIntrinsic = %v, want %v (slot %+v)", got, c.want, ic)
			}
			if ic != before {
				t.Errorf("SettledForIntrinsic changed the slot: %+v, was %+v", ic, before)
			}
			if !c.want {
				return
			}
			misses := ic.Misses
			ic.PopulateHostIntrinsic(1, callee)
			ic.Misses = misses
			if ic != before {
				t.Errorf("PopulateHostIntrinsic changed a settled slot: %+v, was %+v", ic, before)
			}
		})
	}
}
