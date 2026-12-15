//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package regression

import (
	"math"
	"strings"
	"testing"

	"github.com/Liam0205/wangshu"
)

func TestIssue431_CallAndBackEdgeBeforeReset(t *testing.T) {
	def, err := wangshu.Compile([]byte(`
os.time = ARM
local function g(i) return i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10 end
function K(n)
  local s = 0
  for i = 1, n do
    local t = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
    local u = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
    N = i
    s = s + os.time(i) + t + u
    if i ~= 100 then s = s + g(i) + t + u end
  end
  return s
end
for w = 1, 4 do K(3) end`), "mixed")
	if err != nil {
		t.Fatal(err)
	}
	call, err := wangshu.Compile([]byte(`local r = K(300) return r`), "call")
	if err != nil {
		t.Fatal(err)
	}
	for _, force := range []bool{false, true} {
		st := wangshu.NewState(wangshu.Options{})
		if force {
			st.SetForceAllPromote(true)
		} else {
			st.SetHotThresholds(math.MaxUint32, math.MaxUint32)
		}
		reset := false
		var hits int64
		st.Register("ARM", func(s *wangshu.State, args []wangshu.Value) ([]wangshu.Value, error) {
			switch args[0].Number() {
			case 100:
				s.SetStepBudget(2)
			case 101:
				hits = issue431SegHits()
			case 102:
				reset = true
				s.SetStepBudget(1000)
			}
			return []wangshu.Value{wangshu.Number(0)}, nil
		})
		if _, err := def.Run(st); err != nil {
			t.Fatal(err)
		}
		entries := st.GibbousEntries()
		_, err := call.Run(st)
		if force && (st.GibbousEntries() == entries || st.PromotionCount() < 2) {
			t.Error("expected compiled execution and promotion of both caller and callee")
		}
		if force && issue431NativeTier && issue431SegHits() == hits {
			t.Error("expected a completed segment call before the excess back edge")
		}
		if reset || st.GetGlobal("N").Number() != 101 || err == nil || !strings.Contains(err.Error(), "instruction budget exceeded") {
			t.Errorf("force=%v: N=%s reset=%v error=%v", force, st.GetGlobal("N").Display(), reset, err)
		}
	}
}

func TestIssue431_CompiledCaughtBudget(t *testing.T) {
	checkCaughtBudget(t, true)
}
