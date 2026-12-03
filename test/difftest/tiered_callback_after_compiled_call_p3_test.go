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

// reentryCallerEntries is the same count for TestTiered_CallerEnteredAgainFromItsCalleesHelper
// when both W and the kernel are compiled. Each of the three calls of W makes forty inner
// calls of W, which enter compiled code once each: the kernel they call is reached through
// call_indirect. The first call of W still runs in the interpreter and enters the kernel
// once, for the second of its two calls; the other two enter W. With an interpreted W the
// count is 245, with an interpreted kernel it is 0.
const reentryCallerEntries = 123

// fullCallTablePrefix is the start of a chunk that, under force-all, compiles more functions
// than the table compiled functions call each other through holds (8192): it defines 8300
// small functions and calls each once, leaving their sum in the local filled. Functions
// compiled after them get no slot, and compiled code reaches them through Go.
func fullCallTablePrefix() string {
	var sb strings.Builder
	sb.WriteString("local F = {}\n")
	for i := 1; i <= 8300; i++ {
		fmt.Fprintf(&sb, "F[%d] = function(x) return x + %d end\n", i, i)
	}
	sb.WriteString("local filled = 0\nfor i = 1, #F do filled = filled + F[i](1) end\n")
	return sb.String()
}

// TestTiered_RecursionThroughRunWithAFullCallTable is the other way a compiled function is
// entered again before its own helper has returned (issue #399): a recursive function without
// a slot in the call table. Its call of itself goes to Go, which enters its compiled code
// once more, so a recursion n levels deep is n entries nested in one another, each of which
// needs a stack of its own. The last two depths go past the number of nested entry functions
// a code keeps between calls; level 70 recurses a second time after its first recursion has
// returned, with more levels still open above it.
//
// The run under force-all enters compiled code 577 times when it goes that way: for every
// depth n but the first one (whose calls compile R and rec and still run in the interpreter),
// once for R and n+1 times for rec, and 70 more for the second recursion in each of the two
// depths that reach level 70.
func TestTiered_RecursionThroughRunWithAFullCallTable(t *testing.T) {
	src := fullCallTablePrefix() + `do
  local function rec(n)
    if n == 0 then return 0 end
    local a, b, c, d, e, f = 1, 2, 3, 4, 5, 6
    local r = rec(n - 1)
    if n == 70 then r = r + rec(n - 1) - (n - 1) end
    return a + r + (b + c + d + e + f - 20)
  end
  function R399(n) local r = rec(n) return r end
end
local out = {}
for _, n in ipairs({0, 1, 2, 3, 4, 5, 6, 100, 300}) do out[#out + 1] = R399(n) end
return filled, table.concat(out, " ")`
	prog, err := wangshu.Compile([]byte(src), "full-table-recursion")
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
	if n := forced.GibbousEntries(); n != 577 {
		t.Errorf("force-all entered compiled code %d times, want 577: the recursion did not go through Run (%d protos promoted)",
			n, forced.PromotionCount())
	}
}

// TestTiered_CallbackAfterCalleeRunThroughRun is the kernel of issue #387 with a callee that
// has no slot in the table compiled functions call each other through. The script first
// fills that table (fullCallTablePrefix), so the kernel and its callee, compiled after, get
// no slot: the kernel's call goes to Go, which runs the callee's compiled code to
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
	sb.WriteString(fullCallTablePrefix())
	sb.WriteString(`do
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
