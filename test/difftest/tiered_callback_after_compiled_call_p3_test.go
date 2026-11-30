//go:build wangshu_p3 && !wangshu_p4 && wangshu_profile

package difftest

import (
	"fmt"
	"strings"
	"testing"

	wangshu "github.com/Liam0205/wangshu"
)

// eqMetamethodRunsCompiled reports whether code compiled on this build calls the __eq
// metamethod when == compares two tables.
const eqMetamethodRunsCompiled = true

// callbackKernelEntries is how many times the run that warms up and then forces promotion
// enters compiled code when the kernel of TestTiered_CallbackAfterCompiledCall is compiled:
// once for the callee in the kernel's first call, which the interpreter still runs (the first
// of the two calls there compiles the callee), and once each for the kernel's second and third
// call. A compiled kernel reaches the callee through call_indirect, which is not an entry. An
// interpreted kernel would enter the compiled callee twice in each of those calls: five
// entries.
const callbackKernelEntries = 3

// stackMoveKernelEntries is how many times the run that warms up and then forces promotion
// enters compiled code when the kernel of TestTiered_ValueStackMovesInAMetamethod is compiled:
// once each for the kernel's second and third call (its first call under force-all compiles
// it and still runs in the interpreter). Nothing else in those chunks is compiled; with an
// interpreted kernel the count is 0.
const stackMoveKernelEntries = 2

// reentryKernelEntries is how many times the run that warms up and then forces promotion
// enters compiled code when the kernel of TestTiered_KernelEnteredAgainFromItsOwnHelper is
// compiled: twice for the kernel's second and third call, and once for each of the twenty
// inner calls that each of the three calls makes (the first call under force-all compiles
// the kernel and still runs in the interpreter, but its inner calls enter the compiled
// code). With an interpreted kernel the count is 0.
const reentryKernelEntries = 62

// TestTiered_CallbackAfterCalleeRunThroughRun is the kernel of issue #387 with a callee that
// has no slot in the table compiled functions call each other through. The script first
// compiles more functions than the table holds (8192), so the kernel and its callee, compiled
// after them, get none: the kernel's call goes to Go, which runs the callee's compiled code to
// the end and comes back. That return syncs Go's frame depth, and only afterwards does the
// kernel restore its top in Wasm. The helper of the addition then finds the depth unchanged
// and the top stale, which is the state a sync that reads the top only when the depth changed
// would miss.
//
// The run under force-all enters compiled code ten times when it goes that way: five for the
// kernel's second to sixth call and five for the callee inside them. With a slot the callee
// would be reached through call_indirect and the count would be five.
func TestTiered_CallbackAfterCalleeRunThroughRun(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("local F = {}\n")
	for i := 1; i <= 8300; i++ {
		fmt.Fprintf(&sb, "F[%d] = function(x) return x + %d end\n", i, i)
	}
	sb.WriteString(`local filled = 0
for i = 1, #F do filled = filled + F[i](1) end
do
  local obj = setmetatable({}, {__add = function(x, y) return 7 end})
  local function work(x)
    local s = 0
    for i = 1, 20 do s = s + i * x end
    return s
  end
  function K387F(b)
    local p = work(b)
    local l1, l2, l3, l4, l5, l6, l7, l8, l9, l10, l11, l12 = 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12
    local z = obj + 1
    return l1 + l2 + l3 + l4 + l5 + l6 + l7 + l8 + l9 + l10 + l11 + l12, z, p
  end
end
local out = {}
for n = 1, 6 do
  local s, z, p = K387F(20)
  out[n] = s .. " " .. z .. " " .. p
end
return filled, table.concat(out, ", ")`)
	src := sb.String()
	prog, err := wangshu.Compile([]byte(src), "full-table")
	if err != nil {
		t.Fatalf("wangshu compile: %v", err)
	}
	baseline := runAutoOnce(t, prog, newInterpBaselineState(), "interpreter")
	if oracle := findOracle(); oracle != "" {
		if want := runOracle(t, oracle, wrapForOracle(src)); baseline != want {
			t.Errorf("interpreter vs oracle:\n  wangshu: %q\n  oracle:  %q", baseline, want)
		}
	}
	forced := wangshu.NewState(wangshu.Options{})
	forced.SetForceAllPromote(true)
	if got := runAutoOnce(t, prog, forced, "force-all"); got != baseline {
		t.Errorf("force-all diverged from the interpreter:\n  force-all:   %q\n  interpreter: %q", got, baseline)
	}
	if n := forced.GibbousEntries(); n != 10 {
		t.Errorf("force-all entered compiled code %d times, want 10: the callee did not run through Run from a compiled kernel (%d protos promoted)",
			n, forced.PromotionCount())
	}
}
