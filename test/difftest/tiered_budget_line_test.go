//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package difftest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Liam0205/wangshu"
)

// budgetLineKernels are the two sizes each loop is tried in: a short kernel, and one behind
// errorNameFarPad, which puts the loop past pc 255. Which of P4's paths runs a loop depends on
// the loop and on the architecture; the tests say so where it matters to them.
//
// Every loop in this file has one place per iteration where the budget is checked. Compiled
// code checks once per batch of back edges and the interpreter at every one, so in a loop with
// several such places (a nested loop, a while whose branches alternate, a body that calls a Lua
// function, a generic for whose iterator is a Lua function) the two can stop at different
// places and report different lines; that is the granularity of the budget, not the pc these
// tests are about.
var budgetLineKernels = []struct{ name, pad string }{
	{"short_kernel", ""},
	{"beyond_pc_255", errorNameFarPad},
}

// TestTiered_StepBudgetLineInNumericFor covers the pc a compiled numeric for hands the host when
// the step budget runs out on its back edge: the error carries the line of the FORLOOP, where the
// interpreter checks the budget, and so does the traceback that comes with it. The loop header
// spans two lines so that the FORPREP, which luac gives the line of "do", and the FORLOOP, which
// gets the line of "for", differ, and the body is on a line of its own: a pc that is the
// FORPREP's or that of the body's last instruction reports another line.
//
// Each kernel is called a few times with a small bound first, so that it is compiled, and then
// with a bound the budget cannot cover.
func TestTiered_StepBudgetLineInNumericFor(t *testing.T) {
	for _, c := range budgetLineKernels {
		t.Run(c.name, func(t *testing.T) {
			checkStepBudgetLine(t, `SMALL339, BIG339 = 3, 1e12`, `function budget339(t, u)`+c.pad+`
  local s = 0
  for i = 1,
    u do
    s = s + i
  end
  return s
end`)
		})
	}
}

// TestTiered_StepBudgetLineInNumericForBranches is the same for a body that ends in an if
// statement. The loop is then reached from two places, the end of each branch, and the branch
// taken when the budget runs out must not show in the line: the interpreter checks on the
// FORLOOP whichever way the iteration went. The global BRANCH339 picks the branch.
func TestTiered_StepBudgetLineInNumericForBranches(t *testing.T) {
	for _, branch := range []string{"then", "else"} {
		for _, c := range budgetLineKernels {
			t.Run(branch+"_branch/"+c.name, func(t *testing.T) {
				checkStepBudgetLine(t, `SMALL339, BIG339 = 3, 1e12
BRANCH339 = "`+branch+`"`, `function budget339(t, u)`+c.pad+`
  local s = 0
  local first = BRANCH339 == "then"
  for i = 1,
    u do
    if first then
      s = s + i
    else
      s = s - i
    end
  end
  return s
end`)
			})
		}
	}
}

// TestTiered_StepBudgetLineInGenericFor covers the pc a compiled generic for over a host iterator
// hands the host when the step budget runs out on its back edge, the JMP after the TFORLOOP: the
// error and its traceback carry that JMP's line, as in the interpreter. luac gives the TFORLOOP
// the line of the first iterator expression after "in" (the kernels keep "in nx, u do" on one
// line) and the JMP the line of the body's last statement, so a pc that is the TFORLOOP's
// reports the other line.
//
// On amd64 P4 runs the loop of either kernel through head-op replay: handing the host the
// TFORLOOP's pc there fails both. P4 on arm64 has no replay and compiles both through its native
// translator. P3 compiles both on every architecture.
func TestTiered_StepBudgetLineInGenericFor(t *testing.T) {
	for _, c := range budgetLineKernels {
		t.Run(c.name, func(t *testing.T) {
			checkStepBudgetLine(t, `SMALL339, BIG339 = {1, 2, 3}, {}
for i = 1, 300000 do BIG339[i] = i end`, `function budget339(t, u)`+c.pad+`
  local nx = next
  local s = 0
  for k
    in nx, u do
    s = s + 1
  end
  return s
end`)
		})
	}
}

// TestTiered_StepBudgetLineInGenericForBranches is the same for a body that ends in an if
// statement. The JMP after the TFORLOOP then has the line of the if statement's "end", the last
// token of the body, which is the line of no instruction in either branch: the interpreter
// reports it whichever branch the iteration took. The global BRANCH339 picks the branch.
func TestTiered_StepBudgetLineInGenericForBranches(t *testing.T) {
	for _, branch := range []string{"then", "else"} {
		for _, c := range budgetLineKernels {
			t.Run(branch+"_branch/"+c.name, func(t *testing.T) {
				checkStepBudgetLine(t, `SMALL339, BIG339 = {1, 2, 3}, {}
for i = 1, 300000 do BIG339[i] = i end
BRANCH339 = "`+branch+`"`, `function budget339(t, u)`+c.pad+`
  local nx = next
  local s = 0
  local first = BRANCH339 == "then"
  for k
    in nx, u do
    if first then
      s = s + 1
    else
      s = s - 1
    end
  end
  return s
end`)
			})
		}
	}
}

// TestTiered_StepBudgetLineInWhileAndRepeat is the same for the two loops whose back edge is a
// plain JMP, again with a body that ends in an if statement. In a while loop the JMP that leaves
// the then branch goes straight back to the condition (luac chains it into the loop's own
// backward JMP), so the two branches run out of budget on different instructions with different
// lines; in a repeat loop both branches reach the condition, whose JMP is the only back edge.
func TestTiered_StepBudgetLineInWhileAndRepeat(t *testing.T) {
	loops := []struct{ name, open, close string }{
		{"while", "while i <= u do", "end"},
		{"repeat", "repeat", "until i > u"},
	}
	for _, loop := range loops {
		for _, branch := range []string{"then", "else"} {
			for _, c := range budgetLineKernels {
				t.Run(loop.name+"/"+branch+"_branch/"+c.name, func(t *testing.T) {
					checkStepBudgetLine(t, `SMALL339, BIG339 = 3, 1e12
BRANCH339 = "`+branch+`"`, `function budget339(t, u)`+c.pad+`
  local s, i = 0, 1
  local first = BRANCH339 == "then"
  `+loop.open+`
    i = i + 1
    if first then
      s = s + i
    else
      s = s - i
    end
  `+loop.close+`
  return s
end`)
				})
			}
		}
	}
}

// TestTiered_ContextCancelLineInLoops covers the other error raised at a loop's back edge: a
// context that is cancelled while the loop runs. It is reported on the same instruction as the
// step budget, so the same four loops are tried, each with a body that ends in an if statement
// and each on both branches.
func TestTiered_ContextCancelLineInLoops(t *testing.T) {
	numeric := `SMALL339, BIG339 = 3, 1e12`
	generic := `SMALL339, BIG339 = {1, 2, 3}, {}
for i = 1, 300000 do BIG339[i] = i end`
	loops := []struct{ name, setup, locals, open, close string }{
		{"numeric_for", numeric, "", "for i = 1,\n    u do", "end"},
		{"generic_for", generic, "local nx = next", "for k\n    in nx, u do", "end"},
		{"while", numeric, "", "while i <= u do", "end"},
		{"repeat", numeric, "", "repeat", "until i > u"},
	}
	for _, loop := range loops {
		for _, branch := range []string{"then", "else"} {
			for _, c := range budgetLineKernels {
				t.Run(loop.name+"/"+branch+"_branch/"+c.name, func(t *testing.T) {
					checkPreemptLine(t, loop.setup+`
BRANCH339 = "`+branch+`"`, `function budget339(t, u)`+c.pad+`
  local s, i = 0, 1
  local first = BRANCH339 == "then"
  `+loop.locals+`
  `+loop.open+`
    i = i + 1
    if first then
      s = s + i
    else
      s = s - i
    end
  `+loop.close+`
  return s
end`, "context canceled: context canceled", func(st *wangshu.State) {
						st.SetContext(&cancelAfter{left: 40})
					})
				})
			}
		}
	}
}

// cancelAfter is a context that reports itself cancelled once its Err has been asked a number
// of times, which makes the cancellation arrive in the middle of a loop without a timer. The
// tiers ask at different intervals (the interpreter on every back edge, compiled code once per
// refill of its loop fuel), so they stop in different iterations; the line they report is what
// has to agree.
type cancelAfter struct{ left int }

func (c *cancelAfter) Deadline() (time.Time, bool) { return time.Time{}, false }
func (c *cancelAfter) Done() <-chan struct{}       { return nil }
func (c *cancelAfter) Value(any) any               { return nil }
func (c *cancelAfter) Err() error {
	if c.left > 0 {
		c.left--
		return nil
	}
	return context.Canceled
}

// checkStepBudgetLine is checkPreemptLine with a step budget the loop cannot finish in.
func checkStepBudgetLine(t *testing.T, setup, kernel string) {
	t.Helper()
	checkPreemptLine(t, setup, kernel, "instruction budget exceeded", func(st *wangshu.State) {
		st.SetStepBudget(200000)
	})
}

// checkPreemptLine defines the globals of setup and the kernel budget339(t, u), calls the kernel
// a few times with SMALL339 so that it is compiled, and then, after arm has set up what stops
// the loop, with BIG339. The first line of the error has to end in wantSuffix. The error text,
// traceback included, has to be the same with the interpreter alone and under force-all, and
// under force-all that last call has to enter compiled code: the warm calls enter it too, so
// only the count across the last call says where the loop was stopped.
func checkPreemptLine(t *testing.T, setup, kernel, wantSuffix string, arm func(st *wangshu.State)) {
	t.Helper()
	prepare, err := wangshu.Compile([]byte(setup), "setup")
	if err != nil {
		t.Fatalf("wangshu compile: %v", err)
	}
	define, err := wangshu.Compile([]byte(kernel), "budget")
	if err != nil {
		t.Fatalf("wangshu compile: %v", err)
	}
	call, err := wangshu.Compile([]byte(`local r = budget339({1, 2}, USEBIG339 and BIG339 or SMALL339) return r`), "call")
	if err != nil {
		t.Fatalf("wangshu compile: %v", err)
	}
	run := func(force bool) (string, int64) {
		st := newInterpBaselineState()
		if _, err := prepare.Run(st); err != nil {
			t.Fatalf("setup: %v", err)
		}
		if _, err := define.Run(st); err != nil {
			t.Fatalf("define: %v", err)
		}
		if force {
			st.SetForceAllPromote(true)
		}
		for i := 0; i < 4; i++ {
			if _, err := call.Run(st); err != nil {
				t.Fatalf("warm call %d: %v", i, err)
			}
		}
		st.SetGlobal("USEBIG339", wangshu.Bool(true))
		arm(st)
		before := st.GibbousEntries()
		_, err := call.Run(st)
		if err == nil {
			t.Fatalf("force-all %v: the loop ran to its end", force)
		}
		return err.Error(), st.GibbousEntries() - before
	}
	want, n := run(false)
	if n != 0 {
		t.Errorf("the interpreter-only run entered compiled code %d times", n)
	}
	if first, _, _ := strings.Cut(want, "\n"); !strings.HasSuffix(first, wantSuffix) {
		t.Fatalf("interpreter: %q, want an error ending in %q", want, wantSuffix)
	}
	got, n := run(true)
	if n == 0 {
		t.Errorf("force-all: the call that was stopped never entered compiled code")
	}
	if got != want {
		t.Errorf("force-all diverged from the interpreter:\n  force-all:   %q\n  interpreter: %q", got, want)
	}
	t.Logf("%q; entries into compiled code during that call under force-all: %d", want, n)
}
