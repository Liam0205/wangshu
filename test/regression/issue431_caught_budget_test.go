package regression

import (
	"strings"
	"testing"

	"github.com/Liam0205/wangshu"
)

func TestIssue431_CaughtBudget(t *testing.T) {
	checkCaughtBudget(t, false)
}

func checkCaughtBudget(t *testing.T, compiled bool) {
	for _, tc := range []struct {
		name, after     string
		observe, charge bool
	}{
		{"return", "", false, false},
		{"observe", "os.clock(ok)", true, false},
		{"new_work", "os.clock(ok); for j=1,10 do end", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := wangshu.NewState(wangshu.Options{})
			st.SetForceAllPromote(compiled)
			armed, observed := false, 0
			st.Register("arm", func(s *wangshu.State, _ []wangshu.Value) ([]wangshu.Value, error) {
				if armed {
					s.SetStepBudget(1)
				}
				return nil, nil
			})
			st.Register("observe", func(_ *wangshu.State, args []wangshu.Value) ([]wangshu.Value, error) {
				if armed {
					observed++
					if len(args) != 1 || !args[0].IsBool() || args[0].Bool() {
						t.Error("expected pcall to return false")
					}
				}
				return nil, nil
			})
			// A direct pcall prevents promotion. Use a recognized call site
			// and keep the caller above the native call-density threshold.
			def, err := wangshu.Compile([]byte(`
os.time, os.clock, os.date = arm, observe, pcall
local function inner() for i=1,10 do end end
function K(x)
  local a = x+1+2+3+4+5+6+7+8+9+10+11+12+13+14+15+16+17+18+19+20
  local b = a+1+2+3+4+5+6+7+8+9+10+11+12+13+14+15+16+17+18+19+20
  local c = b+1+2+3+4+5+6+7+8+9+10+11+12+13+14+15+16+17+18+19+20
  os.time()
  local ok, err = os.date(inner)
  `+tc.after+`
  return ok,err
end
for i=1,4 do K(i) end`), "caught")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := def.Run(st); err != nil {
				t.Fatal(err)
			}
			call, err := wangshu.Compile([]byte(`local ok,err=K(1) return ok,err`), "call")
			if err != nil {
				t.Fatal(err)
			}
			armed = true
			before := st.GibbousEntries()
			out, err := call.Run(st)
			if compiled && st.GibbousEntries() == before {
				t.Fatal("outer function did not enter compiled code")
			}
			if tc.charge {
				if err == nil || !strings.Contains(err.Error(), "instruction budget exceeded") {
					t.Errorf("expected new work to exceed the budget, got %v", err)
				}
			} else if err != nil || len(out) != 2 || !out[0].IsBool() || out[0].Bool() || !strings.Contains(out[1].Display(), "instruction budget exceeded") {
				t.Errorf("expected caught budget error, got %v, %v", out, err)
			}
			if (tc.observe && observed != 1) || (!tc.observe && observed != 0) {
				t.Errorf("observe calls=%d", observed)
			}
		})
	}
}
