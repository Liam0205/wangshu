//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package difftest

import "testing"

// TestTiered_MetamethodLookup runs each kernel of metamethodLookupCases the four ways
// TestTiered_ClearWhileTraversing does and requires them to agree with each other and with
// lua5.1.
func TestTiered_MetamethodLookup(t *testing.T) {
	oracle := findOracle()
	for _, c := range metamethodLookupCases {
		t.Run(c.name, func(t *testing.T) {
			warm, run := metamethodLookupChunks(c.setup, c.body)
			tiered := runWarmThenForced(t, oracle, warm, run)
			// The run chunk calls the kernel three times with force-all on: the first call
			// compiles it, the other two enter the compiled code. With a kernel that cannot
			// be compiled (given a vararg parameter) the count is 0 on both tiers, so the two
			// entries are the kernel's own. The case whose handler recurses enters the
			// handler's helper as well.
			if n := tiered.GibbousEntries(); !c.handlerRecurses && n != 2 {
				t.Errorf("warm, then force-all entered compiled code %d times, want 2: the kernel was not compiled", n)
			}
		})
	}
}
