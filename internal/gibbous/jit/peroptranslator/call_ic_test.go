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

// TestCallIC_ForgetIntrinsicCallee covers the slot states a collected host
// closure can meet (issue #372). Only a slot that caches exactly that closure
// changes: it goes Stuck, which is the state the segment's intrinsic guard
// rejects, and a later observation of any callee leaves it Stuck.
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
		// A closure allocated in the freed block is observed next, as an
		// intrinsic or as a Lua function. Neither may bring the slot back.
		ic.PopulateHostIntrinsic(1, callee)
		if onFastPath(&ic) {
			t.Errorf("observing an intrinsic at the same address put the slot back on the fast path: flags %#x", ic.Flags)
		}
		ic.Populate(5, 1, 4, 0)
		if _, ok := ic.CalleeProtoIDValue(); ok {
			t.Errorf("observing a Lua callee populated a slot that had gone Stuck")
		}
		if ic.ForgetIntrinsicCallee(callee) {
			t.Errorf("a second ForgetIntrinsicCallee reported that the slot held the closure")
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
