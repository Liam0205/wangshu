//go:build wangshu_p4 && !wangshu_p3 && wangshu_profile && (amd64 || arm64)

package regression

import (
	"context"
	"testing"

	"github.com/Liam0205/wangshu"
	"github.com/Liam0205/wangshu/internal/gibbous/jit"
	"github.com/Liam0205/wangshu/internal/gibbous/jit/peroptranslator"
)

func TestIssue431_StraightLineCallerResumes(t *testing.T) {
	def, err := wangshu.Compile([]byte(`
os.time = ARM
local function g(i) return i+1+2+3+4+5+6+7+8+9+10 end
function F(i)
  local x = i+1+2+3+4+5+6+7+8+9+10+11+12+13+14+15+16+17+18+19+20
  local y = x+1+2+3+4+5+6+7+8+9+10+11+12+13+14+15+16+17+18+19+20
  os.time()
  return g(i) + y
end`), "straight")
	if err != nil {
		t.Fatal(err)
	}
	call, err := wangshu.Compile([]byte(`local r = F(1) return r`), "call")
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"replace", "exhaust", "budget", "both", "unlimited", "remove", "disable", "before_entry"} {
		t.Run(scenario, func(t *testing.T) {
			st := wangshu.NewState(wangshu.Options{})
			st.SetForceAllPromote(true)
			if scenario == "replace" || scenario == "exhaust" || scenario == "both" || scenario == "remove" {
				st.SetContext(context.Background())
			}
			if scenario == "budget" || scenario == "both" || scenario == "disable" {
				st.SetStepBudget(1 << 20)
			}
			changes := 0
			st.Register("BEFORE", func(s *wangshu.State, _ []wangshu.Value) ([]wangshu.Value, error) {
				changes++
				s.SetContext(context.Background())
				return nil, nil
			})
			invoke := call
			replace := false
			st.Register("ARM", func(s *wangshu.State, _ []wangshu.Value) ([]wangshu.Value, error) {
				if replace {
					switch scenario {
					case "remove":
						s.RemoveContext()
					case "disable":
						s.SetStepBudget(0)
					default:
						s.SetContext(context.Background())
					}
					replace = false
				}
				return nil, nil
			})
			if _, err := def.Run(st); err != nil {
				t.Fatal(err)
			}
			run := func(n int) int64 {
				t.Helper()
				before := peroptranslator.SegToSegHitCount.Load()
				for i := 0; i < n; i++ {
					out, err := invoke.Run(st)
					if err != nil || len(out) != 1 || out[0].Number() != 477 {
						t.Fatalf("iteration %d: %v, %v", i, out, err)
					}
				}
				return peroptranslator.SegToSegHitCount.Load() - before
			}
			if run(16) == 0 {
				t.Fatal("no direct calls during warmup")
			}
			if scenario == "before_entry" {
				withChange, err := wangshu.Compile([]byte(`BEFORE(); local r = F(1) return r`), "before")
				if err != nil {
					t.Fatal(err)
				}
				invoke = withChange
			} else if scenario == "replace" || scenario == "remove" || scenario == "disable" {
				replace = true
				run(1)
				if replace {
					t.Fatal("callback was not invoked")
				}
			} else {
				run(jit.SegCallFuelBudgeted)
			}
			hits := run(16)
			if scenario == "before_entry" && changes != 16 {
				t.Fatalf("context changes: got %d, want 16", changes)
			}
			if hits == 0 {
				t.Fatal("no direct calls after the host check")
			}
		})
	}
}
