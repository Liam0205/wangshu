package bridge

import (
	"testing"

	"github.com/Liam0205/wangshu/internal/bytecode"
)

// TestGibbousCodeOfID_AgreesWithTheMap takes protos through the ways one can
// stand with the bridge and asks both lookups at every step: GibbousCodeOfID
// has to answer what GibbousCodeOf answers.
func TestGibbousCodeOfID_AgreesWithTheMap(t *testing.T) {
	b := NewBridge()
	b.SetP3Compiler(dummyCompileP3{})
	protos := make([]*bytecode.Proto, 6)
	for i := range protos {
		protos[i] = makeProtoWithCode(bytecode.ADD)
	}
	check := func(when string) {
		t.Helper()
		for pid, p := range protos {
			want := b.GibbousCodeOf(p)
			if got := b.GibbousCodeOfID(p, uint32(pid)); got != want {
				t.Errorf("%s: proto %d: by id %v, by proto %v", when, pid, got, want)
			}
		}
	}
	promote := func(pid int, byID bool) {
		t.Helper()
		p := protos[pid]
		b.ProfileOf(p).Compilable = CompCompilable
		for i := uint32(0); i < HotEntryThreshold; i++ {
			if byID {
				b.OnEnterID(p, uint32(pid), true)
			} else {
				b.OnEnter(p, true)
			}
		}
		if b.GibbousCodeOf(p) == nil {
			t.Fatalf("proto %d was not promoted", pid)
		}
	}
	check("nothing loaded")
	// The index covers four of the six ids.
	b.GrowProfileIndex(4)
	check("an index without entries")
	promote(0, true)
	check("proto 0 promoted through its id")
	// Promoted without ever being entered through its id: the index has no entry.
	promote(1, false)
	check("proto 1 promoted without its id")
	// Entered through its id, not promoted.
	b.OnEnterID(protos[2], 2, true)
	check("proto 2 entered and not promoted")
	// Past the end of the index, promoted.
	promote(5, true)
	check("proto 5, past the index, promoted")
	// Entered through its id only after the promotion.
	b.OnEnterID(protos[1], 1, true)
	check("proto 1 entered through its id after its promotion")
	// Code that is in the map before the proto's own promotion: the promotion
	// takes it over and compiles nothing.
	b.gibbousCodes[protos[3]] = b.GibbousCodeOf(protos[0])
	promote(3, true)
	check("proto 3 promoted onto code the map already had")
	b.GrowProfileIndex(6)
	check("the index grown over every id")
	b.SetTierEnabled(false)
	check("the tier switched off")
	for pid, p := range protos {
		if got := b.GibbousCodeOfID(p, uint32(pid)); got != nil {
			t.Errorf("with the tier off proto %d has code %v by id", pid, got)
		}
	}
	b.SetTierEnabled(true)
	check("the tier switched on again")
	if b.GibbousCodeOfID(protos[0], 0) == nil || b.GibbousCodeOfID(protos[5], 5) == nil {
		t.Errorf("a promoted proto has no code by id after the tier was switched on again")
	}
}
