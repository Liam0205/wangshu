//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package difftest

import (
	"strings"
	"testing"

	"github.com/Liam0205/wangshu"
)

// TestTiered_GCStopEndedByCollectOrStep runs gcStopProbe with force-all on, so that the loop
// that allocates runs as compiled code. The collections it observes start in the helper that
// allocates the loop's table, which asks the collector as the interpreter does. The pending word
// that P3 reads at a loop's back edge is not what this test sees: internal/gc's
// TestCollect_EndsAStopInTheGCPendingWord checks that word.
func TestTiered_GCStopEndedByCollectOrStep(t *testing.T) {
	prog, err := wangshu.Compile([]byte(gcStopProbe), "gcstop")
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	st := wangshu.NewState(wangshu.Options{})
	st.SetForceAllPromote(true)
	results, err := prog.Run(st)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	parts := make([]string, len(results))
	for i, r := range results {
		parts[i] = r.Display()
	}
	if got := strings.Join(parts, "\t") + "\n"; got != gcStopProbeWant {
		t.Errorf("force-all:\n  got:  %q\n  want: %q", got, gcStopProbeWant)
	}
	if st.GibbousEntries() == 0 {
		t.Errorf("the probe never entered compiled code (%d protos promoted): this test does not exercise the tier",
			st.PromotionCount())
	}
}
