//go:build wangshu_p4

package peroptranslator

import (
	"testing"
	"unsafe"

	"github.com/Liam0205/wangshu/internal/arena"
	"github.com/Liam0205/wangshu/internal/object"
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
