//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

// issue431_budget_armed_by_host_function_test.go — issue #431 regression: a
// host function arms the step budget, or installs a cancelled context, on its
// own State while the compiled loop that called it is still running.
//
// The interpreter consults both at every back edge. Compiled code counts its
// back edges down from a fuel word and consults them when the word runs out,
// and the word is filled by what was armed when the loop was entered: with
// nothing armed it holds about a billion back edges. Under the Wasm tier the
// word was left as it was when a host function changed the budget or the
// context, so the loop ran to its end.

package regression

import (
	"context"
	"errors"
	"math"
	"runtime"
	"strings"
	"testing"

	"github.com/Liam0205/wangshu"
)

// issue431Kernels are loops that run a host function in every iteration, and
// store the iteration they are in to N431 first. The host function is ARM431,
// or ARMERR431, which does the same and then raises an error. Where the loop
// calls it by name the host function is stored in os.time: the Wasm tier does not compile
// a function that calls a global it does not know, and it knows the names of
// the standard library. The sum of ten constants in those bodies keeps the
// share of calls in the function low enough for the native tier to compile it.
//
// The two kernels with inner431 require both functions to compile.
// Their arithmetic keeps the call density below the native tier threshold.
// On amd64 the metamethod kernels use replay. On arm64 the native translator
// handles __add, but the __index kernels stay in the interpreter.
var issue431Kernels = []struct {
	name   string
	define string
	// small and big are the arguments of the warm calls and of the call
	// that has to be stopped ("" for 3 and 3000000).
	small, big string
	// perIteration is what one iteration charges the budget in the
	// interpreter: 1 for the back edge, 1 more for a Lua frame it enters.
	// 0 for the kernel whose iterations charge at several places after the
	// host function: where the interpreter stops is not checked for it.
	perIteration int
	// oneCheck says the loop has a single place per iteration where the
	// budget and the context are consulted. The tiers then stop at the same
	// instruction and the whole error text has to agree; with more places
	// (a Lua function called by the body) they can stop at different ones.
	oneCheck bool
	// amd64Only says the native tier runs compiled code for the kernel on
	// amd64 only.
	amd64Only bool
}{
	{"numeric_for", `
os.time = ARM431
function K431(n)
  local s = 0
  for i = 1, n do
    local t = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
    N431 = i
    s = s + os.time(i) + t
  end
  return s
end`, "", "", 1, true, false},
	{"while", `
os.time = ARM431
function K431(n)
  local s, i = 0, 0
  while i < n do
    i = i + 1
    local t = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
    N431 = i
    s = s + os.time(i) + t
  end
  return s
end`, "", "", 1, true, false},
	{"repeat", `
os.time = ARM431
function K431(n)
  local s, i = 0, 0
  repeat
    i = i + 1
    local t = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
    N431 = i
    s = s + os.time(i) + t
  until i >= n
  return s
end`, "", "", 1, true, false},
	{"generic_for", `
os.time = ARM431
BIG431 = {}
for i = 1, 300000 do BIG431[i] = i end
function K431(n)
  local nx, u = next, BIG431
  if n < 10 then u = {1, 2, 3} end
  local s = 0
  for k in nx, u do
    N431 = k
    s = s + os.time(k)
  end
  return s
end`, "", "", 1, true, false},
	{"index_metamethod", `
T431 = setmetatable({}, {__index = ARM431})
function K431(n)
  local s = 0
  for i = 1, n do
    N431 = i
    s = s + T431.x
  end
  return s
end`, "", "", 1, true, true},
	{"add_metamethod", `
T431 = setmetatable({}, {__add = ARM431})
function K431(n)
  local s = 0
  for i = 1, n do
    N431 = i
    s = s + (T431 + 1)
  end
  return s
end`, "", "", 1, true, false},
	{"generic_for_index_metamethod", `
T431 = setmetatable({}, {__index = ARM431})
BIG431 = {}
for i = 1, 300000 do BIG431[i] = i end
function K431(u)
  local nx = next
  local s = 0
  for k in nx, u do
    N431 = k
    s = s + T431.x
  end
  return s
end`, "{1, 2, 3}", "BIG431", 1, true, true},
	{"through_a_lua_function", `
os.time = ARM431
local function inner431(i)
  local v = os.time(i)
  return v + i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
end
function K431(n)
  local s = 0
  for i = 1, n do
    N431 = i
    local t = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
    s = s + inner431(i) + t
  end
  return s
end`, "", "", 2, false, false},
	{"inner_loop_after_the_host_function", `
os.time = ARM431
local function inner431(i)
  local s = 0
  for j = 1, 3 do
    s = s + j * i - i
  end
  return s
end
function K431(n)
  local s = 0
  for i = 1, n do
    N431 = i
    local t = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
    local u = i + 11 + 12 + 13 + 14 + 15 + 16 + 17 + 18 + 19 + 20
    s = s + os.time(i) + t + u
    s = s + inner431(i) + t + u
  end
  return s
end`, "", "", 0, false, false},
	{"through_a_lua_metamethod", `
T431 = setmetatable({}, {__index = function(_, k) return ARM431() end})
function K431(n)
  local s = 0
  for i = 1, n do
    N431 = i
    s = s + T431.x
  end
  return s
end`, "", "", 2, false, true},
	// The host function runs inside another host function: table.sort calls
	// the Lua comparison, which calls it.
	{"through_a_callback_of_table_sort", `
os.time = ARM431
local tt431 = {3, 1, 2}
local function cmp431(a, b)
  os.time()
  return a < b
end
function K431(n)
  local s = 0
  for i = 1, n do
    local t = i + 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10
    N431 = i
    table.sort(tt431, cmp431)
    s = s + t
  end
  return s
end`, "", "", 0, false, false},
	// The host function raises after it made its change. The pcall that
	// catches the error is the host function that returns to the loop.
	{"host_function_raises_under_pcall", `
T431 = setmetatable({}, {__index = function(_, k) pcall(ARMERR431) return 0 end})
function K431(n)
  local s = 0
  for i = 1, n do
    N431 = i
    s = s + T431.x
  end
  return s
end`, "", "", 2, false, true},
}

// TestIssue431_HostFunctionArmsBudgetOrContextMidLoop calls each kernel a few
// times with a small bound, so that it is compiled, and then with a bound it
// cannot reach. During that call the host function changes the step budget or
// the context as the case says. The loop has to stop with the interpreter's
// error and the call has to have entered compiled code.
//
// Compiled code consults the budget and the context at the first loop back
// edge after the host function that changed either, as the interpreter does
// at every back edge, and from then on once per batch of back edges
// (issue431Batch) or earlier if less budget remains. Cancellation with
// one check per iteration must stop in the same iteration as the interpreter.
// Where a budget stops it: not earlier than the interpreter, because back
// edges that ran before a budget was armed must not be charged to it, and
// less than a batch later.
//
// Two budgets are used, because a budget is exceeded only when more than it
// has been charged. With a budget of 4097 (budget; one more than a multiple
// of the batch of either tier), compiled code that charged it even one back
// edge from before it was armed is over it a batch earlier, one iteration
// before the interpreter. With a budget of 8191 (budgetShort), compiled code
// that does not consult at the back edge after the change, and charges the
// budget the whole batch the change fell into, is over it before the
// interpreter by the part of that batch that ran before the change.
func TestIssue431_HostFunctionArmsBudgetOrContextMidLoop(t *testing.T) {
	const (
		armAt       = 6000
		budget      = 4096 + 1
		budgetShort = 2*4096 - 1
	)
	cancelled := func(st *wangshu.State) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		st.SetContext(ctx)
	}
	// each runs in every iteration of the call that is stopped, with the
	// number of the iteration; a case makes a new one for every State.
	type each func(st *wangshu.State, i float64)
	at := func(i float64, f func(st *wangshu.State)) each {
		return func(st *wangshu.State, j float64) {
			if j == i {
				f(st)
			}
		}
	}
	cases := []struct {
		name string
		// before runs before the call that is stopped.
		before     func(st *wangshu.State)
		each       func() each
		wantSuffix string
		// budgetFrom is the iteration the budget that stops the loop was
		// armed in, 0 when a context stops it (in iteration armAt); budget
		// is that budget.
		budgetFrom, budget int
		// changes is how many iterations change the budget or the context,
		// 0 for most of them.
		changes int
	}{
		{"small_budget_before_reset", nil, func() each {
			return func(st *wangshu.State, i float64) {
				switch i {
				case armAt:
					st.SetStepBudget(2)
				case armAt + 3:
					st.SetStepBudget(10000)
				}
			}
		}, "instruction budget exceeded", armAt, 2, 1},
		{"budget", nil, func() each {
			return at(armAt, func(st *wangshu.State) { st.SetStepBudget(budget) })
		}, "instruction budget exceeded", armAt, budget, 1},
		{"cancelled_context", nil, func() each {
			return at(armAt, cancelled)
		}, "context canceled: context canceled", 0, 0, 1},
		// A context from the start: compiled code is counting its back edges
		// in batches when the budget arrives, and the part of the batch that
		// ran before must not be charged.
		{"budget_over_a_live_context", func(st *wangshu.State) { st.SetContext(context.Background()) }, func() each {
			return at(armAt, func(st *wangshu.State) { st.SetStepBudget(budget) })
		}, "instruction budget exceeded", armAt, budget, 1},
		{"other_budget_over_a_live_context", func(st *wangshu.State) { st.SetContext(context.Background()) }, func() each {
			return at(armAt, func(st *wangshu.State) { st.SetStepBudget(budgetShort) })
		}, "instruction budget exceeded", armAt, budgetShort, 1},
		// Two budgets one iteration apart: the second arrives before compiled
		// code has consulted the first.
		{"budget_set_twice", nil, func() each {
			return func(st *wangshu.State, i float64) {
				switch i {
				case armAt:
					st.SetStepBudget(1 << 40)
				case armAt + 1:
					st.SetStepBudget(budget)
				}
			}
		}, "instruction budget exceeded", armAt + 1, budget, 2},
		// A budget far too large to matter is set again in every iteration.
		// Each SetStepBudget starts a new billing window; if it also gave
		// the loop a whole new batch, the loop would never use one up and
		// never consult the context.
		{"cancelled_context_while_every_iteration_sets_a_budget", nil, func() each {
			return func(st *wangshu.State, i float64) {
				st.SetStepBudget(1 << 40)
				if i == armAt {
					cancelled(st)
				}
			}
		}, "context canceled: context canceled", 0, 0, 0},
		// The same, with the context in place from the first iteration and
		// cancelled by its cancel function: no call changes the context in
		// iteration armAt, only the budget keeps being set.
		{"context_cancelled_while_every_iteration_sets_a_budget", nil, func() each {
			ctx, cancel := context.WithCancel(context.Background())
			return func(st *wangshu.State, i float64) {
				st.SetStepBudget(1 << 40)
				switch i {
				case 1:
					st.SetContext(ctx)
				case armAt:
					cancel()
				}
			}
		}, "context canceled: context canceled", 0, 0, 0},
		// The same context is taken off and put back in every iteration, and
		// cancelled in iteration armAt: taking it off must not give the loop
		// a batch it never uses up either.
		{"context_replaced_in_every_iteration_and_then_cancelled", nil, func() each {
			ctx, cancel := context.WithCancel(context.Background())
			return func(st *wangshu.State, i float64) {
				if i == armAt {
					cancel()
				}
				st.RemoveContext()
				st.SetContext(ctx)
			}
		}, "context canceled: context canceled", 0, 0, 0},
		// A context that is taken off in one iteration and put back in the
		// next, so that compiled code goes between counting in batches and
		// not counting, and a budget that arrives in the middle of that.
		{"budget_while_the_context_goes_on_and_off", nil, func() each {
			return func(st *wangshu.State, i float64) {
				if math.Mod(i, 2) == 1 {
					st.RemoveContext()
				} else {
					st.SetContext(context.Background())
				}
				if i == armAt {
					st.SetStepBudget(budget)
				}
			}
		}, "instruction budget exceeded", armAt, budget, 0},
		// A budget, and from then on the context replaced in every tenth
		// iteration: the nine back edges before each change have been counted
		// but not yet charged when the change comes, and have to be charged.
		{"budget_and_then_the_context_replaced_every_tenth_iteration", nil, func() each {
			return func(st *wangshu.State, i float64) {
				switch {
				case i == armAt:
					st.SetStepBudget(budget)
				case i > armAt && math.Mod(i, 10) == 0:
					st.SetContext(context.Background())
				}
			}
		}, "instruction budget exceeded", armAt, budget, 0},
		// The same switching, and then a cancelled context that stays.
		{"cancelled_context_after_the_context_went_on_and_off", nil, func() each {
			return func(st *wangshu.State, i float64) {
				switch {
				case i == armAt:
					cancelled(st)
				case i > armAt:
				case math.Mod(i, 2) == 1:
					st.RemoveContext()
				default:
					st.SetContext(context.Background())
				}
			}
		}, "context canceled: context canceled", 0, 0, 0},
	}
	for _, k := range issue431Kernels {
		define, err := wangshu.Compile([]byte(k.define), "kernel")
		if err != nil {
			t.Fatalf("%s: compile: %v", k.name, err)
		}
		small, big := k.small, k.big
		if small == "" {
			small, big = "3", "3000000"
		}
		warm, err := wangshu.Compile([]byte(`local r = K431(`+small+`) return r`), "call")
		if err != nil {
			t.Fatalf("%s: compile: %v", k.name, err)
		}
		call, err := wangshu.Compile([]byte(`local r = K431(`+big+`) return r`), "call")
		if err != nil {
			t.Fatalf("%s: compile: %v", k.name, err)
		}
		for _, c := range cases {
			if c.name == "small_budget_before_reset" && !k.oneCheck {
				continue
			}
			t.Run(k.name+"/"+c.name, func(t *testing.T) {
				promoted := 0
				consults := int64(0)
				run := func(force bool) (string, float64, int64) {
					st := wangshu.NewState(wangshu.Options{})
					if force {
						st.SetForceAllPromote(true)
					} else {
						st.SetHotThresholds(math.MaxUint32, math.MaxUint32)
					}
					measured, last, each := false, 0.0, c.each()
					arm := func(s *wangshu.State) {
						if i := s.GetGlobal("N431").Number(); measured && i != last {
							last = i
							each(s, i)
						}
					}
					st.Register("ARM431", func(s *wangshu.State, args []wangshu.Value) ([]wangshu.Value, error) {
						arm(s)
						return []wangshu.Value{wangshu.Number(0)}, nil
					})
					st.Register("ARMERR431", func(s *wangshu.State, args []wangshu.Value) ([]wangshu.Value, error) {
						arm(s)
						return nil, errors.New("raised after the change")
					})
					if _, err := define.Run(st); err != nil {
						t.Fatalf("define: %v", err)
					}
					for i := 0; i < 4; i++ {
						if _, err := warm.Run(st); err != nil {
							t.Fatalf("warm call %d: %v", i, err)
						}
					}
					if c.before != nil {
						c.before(st)
					}
					measured = true
					entered := st.GibbousEntries()
					consults = issue431Consults(st)
					_, err := call.Run(st)
					consults = issue431Consults(st) - consults
					if err == nil {
						t.Fatalf("force-all %v: the loop ran to its end (iteration %s)", force, st.GetGlobal("N431").Display())
					}
					promoted = st.PromotionCount()
					return err.Error(), st.GetGlobal("N431").Number(), st.GibbousEntries() - entered
				}
				want, interp, n := run(false)
				if n != 0 {
					t.Errorf("the interpreter-only run entered compiled code %d times", n)
				}
				first, _, _ := strings.Cut(want, "\n")
				if !strings.HasSuffix(first, c.wantSuffix) {
					t.Fatalf("interpreter: %q, want an error ending in %q", want, c.wantSuffix)
				}
				// The interpreter stops at the charge that takes the count past the
				// budget. The first charge after the budget was armed is the back
				// edge of that iteration (a Lua frame the iteration enters was
				// entered before the host function ran).
				wantAt := float64(armAt)
				if c.budgetFrom != 0 {
					wantAt = float64(c.budgetFrom + (c.budget+k.perIteration-1)/max(k.perIteration, 1))
				}
				if interp != wantAt && k.perIteration != 0 {
					t.Errorf("interpreter: stopped in iteration %.0f, want %.0f", interp, wantAt)
				}
				got, at, n := run(true)
				if n == 0 && !(k.amd64Only && issue431NativeTier && runtime.GOARCH != "amd64") {
					t.Errorf("force-all: the call that was stopped never entered compiled code")
				}
				// An entry into inner431 alone does not exercise the compiled outer loop.
				if (k.name == "through_a_lua_function" || k.name == "inner_loop_after_the_host_function") && promoted < 2 {
					t.Errorf("force-all: compiled %d functions, want both K431 and inner431", promoted)
				}
				if k.oneCheck {
					if got != want {
						t.Errorf("force-all diverged from the interpreter:\n  force-all:   %q\n  interpreter: %q", got, want)
					}
				} else if first, _, _ := strings.Cut(got, "\n"); !strings.HasSuffix(first, c.wantSuffix) {
					t.Errorf("force-all: %q, want an error ending in %q", got, c.wantSuffix)
				}
				late := 1.0
				if c.budgetFrom != 0 {
					late = issue431Batch - 1
				}
				if k.oneCheck && (c.budgetFrom == 0 || c.name == "small_budget_before_reset") {
					late = 0
				}
				if at < interp || at > interp+late {
					t.Errorf("force-all: stopped in iteration %.0f, want %.0f to %.0f", at, interp, interp+late)
				}
				// A host function that changes nothing must not make the loop
				// consult: with a batch of at least 64 back edges, the loops came
				// back to Go at most once per 64 back edges, once more per change,
				// and a few times for the collections their allocations asked for.
				if most := int64(at)/64*int64(max(k.perIteration, 4)) + int64(c.changes) + 16; c.changes != 0 && consults > most {
					t.Errorf("force-all: compiled code came back from a back edge %d times in %.0f iterations, want at most %d", consults, at, most)
				}
				t.Logf("stopped in iteration %.0f by the interpreter, %.0f under force-all (%d entries into compiled code, %d functions compiled, %d consults)", interp, at, n, promoted, consults)
			})
		}
	}
}
