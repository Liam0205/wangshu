//go:build wangshu_p4 && wangshu_profile

package difftest

import (
	"fmt"
	"strings"
	"testing"

	wangshu "github.com/Liam0205/wangshu"
)

// tieredMethodCallDepth is the script of issue #384. S is a function whose whole body is one
// method call, the form P4 compiles through the SELF spec template with frame inlining: its
// compiled code writes a CallInfo for the callee itself, at the frame depth it runs at, and has
// no capacity check of its own. The method calls S again, two frames per level, so with %d
// levels S runs at every second depth up to twice that. The loop before it promotes S under
// the default thresholds; no force-all is involved.
//
// What a write past the CallInfo segment damages depends on what the arena put behind the
// segment. In this script, on a fresh State, it is the table T: without a free slot above the
// running frame the run with 33 levels ends in an internal panic when #T is taken. The test
// cannot see a write that lands on something the script never reads again;
// internal/crescent's TestInlineFrameWritesInsideTheCallInfoSegment looks at the index that
// is written.
const tieredMethodCallDepth = `
local DEPTH, S, O, T = 0, nil, {}, { 1, 2, 3 }
function S(t) t:m(1, 2, 3, 4, 5, 6) end
O.m = function(self) DEPTH = DEPTH - 1 if DEPTH > 0 then S(self) end end
for i = 1, 300 do DEPTH = 1 S(O) end
DEPTH = %d
S(O)
return DEPTH, #T`

// TestTiered_MethodCallAtTheEndOfTheCallInfoSegment runs the script on a fresh State for each
// number of levels around the first two sizes of the CallInfo segment (64 and 128 frames) and
// requires the interpreter's result, and that compiled code ran.
func TestTiered_MethodCallAtTheEndOfTheCallInfoSegment(t *testing.T) {
	run := func(t *testing.T, st *wangshu.State, levels int) string {
		prog, err := wangshu.Compile([]byte(fmt.Sprintf(tieredMethodCallDepth, levels)), "depth")
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		res, err := prog.Run(st)
		if err != nil {
			return "error: " + strings.SplitN(err.Error(), "\n", 2)[0]
		}
		parts := make([]string, len(res))
		for i, r := range res {
			parts[i] = r.Display()
		}
		return strings.Join(parts, " ")
	}
	var levels []int
	for n := 28; n <= 40; n++ {
		levels = append(levels, n)
	}
	for n := 60; n <= 70; n++ {
		levels = append(levels, n)
	}
	for _, n := range levels {
		interp := newInterpBaselineState()
		want := run(t, interp, n)
		if want != "0 3" {
			t.Fatalf("%d levels: the interpreter returned %q, want \"0 3\"", n, want)
		}
		st := wangshu.NewState(wangshu.Options{})
		if got := run(t, st, n); got != want {
			t.Errorf("%d levels: default thresholds returned %q, the interpreter %q", n, got, want)
		}
		if st.GibbousEntries() == 0 {
			t.Errorf("%d levels: the run with default thresholds never entered compiled code (%d protos promoted)", n, st.PromotionCount())
		}
	}
}
