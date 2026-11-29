//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package api_test

import (
	"testing"

	wangshu "github.com/Liam0205/wangshu"
)

// TestCollect_EndsAScriptsStopCompiled is TestCollect_EndsAScriptsStop with the allocating loop
// running as compiled code. The collections it observes start in the helper that allocates the
// loop's table; the pending word P3 reads at a back edge is checked by internal/gc's
// TestCollect_EndsAStopInTheGCPendingWord.
func TestCollect_EndsAScriptsStopCompiled(t *testing.T) {
	st := wangshu.NewState(wangshu.Options{})
	st.SetForceAllPromote(true)
	checkCollectEndsAScriptsStop(t, st)
	if st.GibbousEntries() == 0 {
		t.Errorf("the probe never entered compiled code (%d protos promoted)", st.PromotionCount())
	}
}
