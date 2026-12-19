//go:build wangshu_p4 && !wangshu_p3 && wangshu_profile && (amd64 || arm64)

package regression

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/Liam0205/wangshu"
	"github.com/Liam0205/wangshu/internal/gibbous/jit/peroptranslator"
)

// Each iteration charges an outer back edge, a Lua call and m inner
// back edges. A deopt must undo only the work the host will replay.
func TestIssue431_SegmentReplay(t *testing.T) {
	call, err := wangshu.Compile([]byte(`local r = K(30000) return r`), "call")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []int{2, 20, 100} {
		def, err := wangshu.Compile([]byte(fmt.Sprintf(`
os.time = ARM
local function g(m) local s = 0 for j = 1, m do s = s + j end return s end
function K(n)
  local s = 0
  for i = 1, n do
    local t = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
    local u = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
    N = i
    s = s + os.time(i) + t + u
    s = s + g(%d) + t + u
  end
  return s
end
for w = 1, 4 do K(3) end`, m)), "seg")
		if err != nil {
			t.Fatal(err)
		}
		for _, every := range []int{1, 3, 7, 20, 200} {
			for _, reset := range []bool{false, true} {
				t.Run(fmt.Sprintf("inner_%d/every_%d/reset_%t", m, every, reset), func(t *testing.T) {
					run := func(force bool) int {
						st := wangshu.NewState(wangshu.Options{})
						if force {
							st.SetForceAllPromote(true)
						} else {
							st.SetHotThresholds(math.MaxUint32, math.MaxUint32)
						}
						measuring, resetSeen := false, false
						st.Register("ARM", func(s *wangshu.State, args []wangshu.Value) ([]wangshu.Value, error) {
							if i := int(args[0].Number()); measuring && i%every == 0 {
								if reset && i == 5*every {
									resetSeen = true
									s.SetStepBudget(5000)
								}
								if (i/every)%2 == 1 {
									s.RemoveContext()
								} else {
									s.SetContext(context.Background())
								}
							}
							return []wangshu.Value{wangshu.Number(0)}, nil
						})
						if _, err := def.Run(st); err != nil {
							t.Fatal(err)
						}
						st.SetStepBudget(10000)
						measuring = true
						hits, deopts := peroptranslator.SegToSegHitCount.Load(), peroptranslator.SegToSegDeoptCount.Load()
						if _, err := call.Run(st); err == nil || !strings.Contains(err.Error(), "instruction budget exceeded") {
							t.Fatalf("force=%v: want budget error, got %v", force, err)
						}
						if force && every == 200 && m == 20 {
							if peroptranslator.SegToSegHitCount.Load() == hits || peroptranslator.SegToSegDeoptCount.Load() == deopts {
								t.Error("expected both completed and replayed segment calls during measurement")
							}
						}
						if force && (st.PromotionCount() < 2 || st.GibbousEntries() == 0) {
							t.Error("expected both loop functions to compile and compiled code to run")
						}
						// Two frame entries and the first outer loop step precede ARM.
						if wantReset := reset && 3+(5*every-1)*(m+2) <= 10000; resetSeen != wantReset {
							t.Errorf("force=%t: reset observed=%t, want %t", force, resetSeen, wantReset)
						}
						return int(st.GetGlobal("N").Number())
					}
					want, got := run(false), run(true)
					// A call and its loop may settle on separate host returns.
					if got < want || got > want+1 {
						t.Errorf("stopped in iteration %d, interpreter stopped in %d", got, want)
					}
				})
			}
		}
	}
}
