//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package api_test

import (
	"testing"

	wangshu "github.com/Liam0205/wangshu"
)

// TestCollect_EndsAScriptsStopCompiled is TestCollect_EndsAScriptsStop with the allocating loop
// running as compiled code, which decides at its back edge whether to collect: P3 reads the
// collector's pending word there instead of asking the collector.
func TestCollect_EndsAScriptsStopCompiled(t *testing.T) {
	st := wangshu.NewState(wangshu.Options{})
	st.SetForceAllPromote(true)
	checkCollectEndsAScriptsStop(t, st)
	if st.GibbousEntries() == 0 {
		t.Errorf("the probe never entered compiled code (%d protos promoted)", st.PromotionCount())
	}
}
