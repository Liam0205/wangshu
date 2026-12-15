package gc

import (
	"testing"

	"github.com/Liam0205/wangshu/internal/arena"
	"github.com/Liam0205/wangshu/internal/object"
	"github.com/Liam0205/wangshu/internal/value"
)

func TestFinalizerAllocationNextCycle(t *testing.T) {
	for _, when := range []string{"during", "after"} {
		t.Run(when, func(t *testing.T) {
			a, c := newTestVM(t)
			old := object.AllocTable(a, 0, 0)
			c.LinkSweep(old)
			makeRoot := func() arena.GCRef {
				ref := object.AllocTable(a, 1, 0)
				c.LinkSweep(ref)
				object.SetTableArrayAt(a, ref, 0, value.MakeGC(value.TagTable, old))
				c.SetRoots(Roots{Globals: ref})
				return ref
			}
			previous := makeRoot()
			var holder, garbage arena.GCRef
			allocate := func() {
				holder = makeRoot()
				garbage = object.AllocTable(a, 0, 0)
				c.LinkSweep(garbage)
			}
			calls := 0
			c.SetFinalizerRunner(func(arena.GCRef) {
				calls++
				if when == "during" {
					allocate()
				}
			})
			ud := object.AllocUserdata(a, 8)
			c.LinkSweep(ud)
			c.RegisterFinalizer(ud)
			c.Collect()
			if when == "after" {
				allocate()
			}
			if calls != 1 || holder == 0 {
				t.Fatalf("finalizer calls=%d, holder=%d", calls, holder)
			}
			linked := func(ref arena.GCRef) bool {
				for r := c.sweepHead; r != 0; r = object.GCNextOf(object.HeaderOf(a, r)) {
					if r == ref {
						return true
					}
				}
				return false
			}
			c.Collect()
			if !linked(old) || !linked(holder) {
				t.Fatal("the new root must keep its only child alive")
			}
			if linked(previous) || linked(garbage) || linked(ud) {
				t.Fatal("unreachable objects survived the next collection")
			}
			c.SetRoots(Roots{})
			c.Collect()
			if linked(old) || linked(holder) || calls != 1 {
				t.Fatal("dropping the new root must release both tables without another finalization")
			}
		})
	}
}
