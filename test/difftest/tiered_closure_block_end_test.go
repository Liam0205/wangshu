//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package difftest

import (
	"fmt"
	"testing"
)

// tieredClosureBlockEndCases are kernels around the two ways a translator can take a CLOSURE's
// pseudo-instructions for instructions (issue #382). A CLOSURE is followed by one word per
// captured variable (MOVE 0 B for a local, GETUPVAL 0 B for an upvalue). Those words are data;
// executed, each assigns its captured variable to register 0, the kernel's first parameter
// (unless that variable is register 0 itself).
//
// Twenty-six kernels came out wrong before the fix. In nineteen of them the instruction after
// the last pseudo-instruction is a jump target, so the pseudo-instructions are the last words
// of a basic block, and a translator that takes the last word of a block for its last
// instruction executes it: the closure goes to a local as the last statement of the last
// branch of an if or of a for body, it is the last operand of an "and" / "or" expression, or a
// while or repeat loop follows, whose back edge lands there. Where a forward jump lands is the
// frontend's doing, and it has two rules. The jump that skips an if branch is pending when the
// branch ends: it is chained on to a JMP the next statement emits, and lands where it is when
// anything else is emitted or a loop takes its label. The short-circuit jumps of an "and" /
// "or" whose value goes to a register are not pending: exp2reg patches them to the position
// right after the last operand's code, whatever is emitted next. In the other seven, marked
// afterLoadBool, a block starts with the pseudo-instruction instead; they say how. In one of
// the seven the pseudo-instructions are the last words of their block as well.
//
// The remaining kernels are controls that were right all along. In sixteen neither holds: the
// block goes on after the pseudo-instructions, or the closure has none. In two the block that
// ends in the pseudo-instructions never runs. In three the executed word copies register 0 to
// itself; one of those is marked afterLoadBool too.
//
// Every kernel reads its first parameter after the closure was made and returns it (the
// generic-for kernel returns what comparing it gives), together with the closure.
// It does not call the closure, and returns a fixed number of values: a call in the last
// position of a return list takes all results, and P3 does not compile a function with one.
var tieredClosureBlockEndCases = []struct {
	name, def, args string
	afterLoadBool   bool
}{
	{"one_local_at_the_end_of_an_if_branch", `
function K382(a, b)
  local f
  if b > 0 then
    f = function() return b end
  end
  return a, 0, f
end`, `10, 20`, false},
	// The second word is the last of the block.
	{"two_locals_at_the_end_of_an_if_branch", `
function K382(a, b, c)
  local f
  if c > 0 then
    f = function() return b + c end
  end
  return a, 0, f
end`, `10, 20, 30`, false},
	{"an_upvalue_at_the_end_of_an_if_branch", `
local up = 7
function K382(a, c)
  local f
  if c then
    f = function() return up end
  end
  return a, 0, f
end`, `10, true`, false},
	// The first parameter is read again in later iterations.
	{"the_last_statement_of_a_numeric_for", `
function K382(n, x)
  local s, f = 0, nil
  for i = 1, 4 do
    s = s + n * i
    f = function() return x end
  end
  return n, s, f
end`, `10, 2`, false},
	{"the_last_statement_of_a_generic_for", `
T382 = {3, 4, 5}
function K382(t, x)
  local n, f = 0, nil
  for _, v in next, t do
    n = n + v
    f = function() return x end
  end
  return t == T382, n, f
end`, `T382, 2`, false},
	// The loop condition reads the first parameter. The if statement is followed by another
	// statement: when it is the last one of a while body, the jump that skips the branch goes
	// straight back to the loop's start and the branch ends in the loop's own JMP.
	{"the_end_of_an_if_branch_in_a_while_loop", `
function K382(u, x)
  local i, n, f = 0, 0, nil
  while i < u do
    i = i + 1
    if i < 3 then
      f = function() return x end
    end
    n = n + 1
  end
  return u, i + n, f
end`, `6, 2`, false},
	{"the_end_of_an_if_branch_in_a_repeat_loop", `
function K382(u, x)
  local i, f = 0, nil
  repeat
    i = i + 1
    if i < 3 then
      f = function() return x end
    end
  until i >= u
  return u, i, f
end`, `6, 2`, false},
	// The usual way to default a callback: the test that skips the closure jumps to the
	// instruction after its pseudo-instruction.
	{"the_right_operand_of_or", `
function K382(a, cb, b)
  cb = cb or function() return b end
  return a, 0, cb
end`, `10, nil, 20`, false},
	{"the_right_operand_of_and", `
function K382(a, b, c)
  local f = b and function() return c end
  return a, 0, f
end`, `10, 20, 30`, false},
	// The result does not go to a local: the test that skips the closure jumps to the
	// instruction that stores it, here a SETUPVAL.
	{"the_right_operand_of_or_stored_in_an_upvalue", `
local up
function K382(a, b)
  up = up or function() return b end
  local f = up
  up = nil
  return a, 0, f
end`, `10, 20`, false},
	// The same with a global, where the instruction is a SETGLOBAL. The kernel resets the
	// global first: left set by the earlier calls, the block that makes the closure would
	// not run again. It resets it to false, not nil: with nil, P4 does not enter compiled
	// code for this kernel.
	{"the_right_operand_of_or_stored_in_a_global", `
function K382(a, b)
  G382or = false
  G382or = G382or or function() return b end
  return a, 0, G382or
end`, `10, 20`, false},
	// A comparison earlier in the expression does not change that when its jump leads into the
	// closure: the only jump over the closure is the one after the plain operand's TESTSET.
	{"the_last_operand_of_or_after_a_comparison_that_leads_into_it", `
function K382(a, b)
  local c = nil
  local f = a > b and c or function() return b end
  return a, 0, f
end`, `10, 20`, false},
	// "f = f or closure" where a plain "f = closure" is a control further down: the instruction
	// after the pseudo-instruction is the same (the loop's own JMP, the JMP over the else
	// branch), but the short-circuit jump lands on it.
	{"the_right_operand_of_or_as_the_last_statement_of_a_while_loop", `
function K382(a, b, n)
  local f, i = nil, 0
  while i < n do
    i = i + 1
    f = f or function() return b end
  end
  return a, i, f
end`, `10, 20, 3`, false},
	{"the_right_operand_of_or_in_a_branch_followed_by_else", `
function K382(a, b, c)
  local f, r = nil, 0
  if c > 0 then
    f = f or function() return b end
  else
    r = 1
  end
  return a, r, f
end`, `10, 20, 30`, false},
	// The constant is not the leftmost operand: the jump of the operand before it skips the
	// closure and lands behind the pseudo-instruction.
	{"the_last_operand_of_or_after_a_plain_operand_and_a_constant", `
function K382(a, b, x)
  local f = x or false or function() return b end
  return a, 0, f
end`, `10, 20, nil`, false},
	// The loop's first instruction is where its back edge lands.
	{"the_statement_before_a_while_loop", `
function K382(a, b)
  local i, f = 0, nil
  f = function() return b end
  while i < 3 do
    i = i + 1
  end
  return a, i, f
end`, `10, 20`, false},
	// The loop's first instruction is an unconditional jump (the break), and the loop's own
	// back edge lands on it.
	{"an_if_followed_by_a_loop_that_starts_with_a_jump", `
function K382(a, b)
  local f
  if b > 0 then
    f = function() return b end
  end
  while true do break end
  return a, 0, f
end`, `10, 20`, false},
	// Here nothing jumps back: "until true" emits no back edge, so the break's JMP is a jump
	// target only because the loop took a label at its start, which made the jump that skips
	// the if branch land there. luac5.1 chains that jump on to the JMP's target instead.
	{"an_if_followed_by_a_repeat_that_only_breaks", `
function K382(a, b)
  local f
  if b > 0 then
    f = function() return b end
  end
  repeat break until true
  return a, 0, f
end`, `10, 20`, false},
	{"the_statement_before_a_repeat_loop", `
function K382(a, b)
  local i, f = 0, nil
  f = function() return b end
  repeat
    i = i + 1
  until i >= 3
  return a, i, f
end`, `10, 20`, false},
	// At the end of a while or repeat body the pseudo-instruction is followed, in the same
	// block, by the loop's own JMP or by the until condition: the block ends in an instruction.
	{"the_last_statement_of_a_while_loop", `
function K382(u, x)
  local i, f = 0, nil
  while i < u do
    i = i + 1
    f = function() return x end
  end
  return u, i, f
end`, `6, 2`, false},
	{"the_last_statement_of_a_repeat_loop", `
function K382(u, x)
  local i, f = 0, nil
  repeat
    i = i + 1
    f = function() return x end
  until i >= u
  return u, i, f
end`, `6, 2`, false},
	// More closures at the end of an if branch or a for body after which the block goes on:
	// the JMP that skips the else branch, the instruction that stores the closure in a global,
	// the CLOSE for a captured loop variable.
	{"an_if_branch_followed_by_else", `
function K382(a, b)
  local f, x
  if b > 0 then
    f = function() return b end
  else
    x = 1
  end
  return a, 0, f
end`, `10, 20`, false},
	// An if statement followed by an unconditional jump that a statement's own code emits
	// (not the first instruction of a loop, see an_if_followed_by_a_loop_that_starts_with_a_jump
	// above): the jump that skips the branch is chained to that jump's target, so nothing lands
	// on the JMP behind the pseudo-instructions. Here the jump is the one over the else part of
	// the enclosing if.
	{"an_if_at_the_end_of_a_branch_followed_by_else", `
function K382(a, b, n)
  local f, x
  if n > 0 then
    x = 1
    if b > 0 then
      f = function() return b end
    end
  else
    x = 2
  end
  return a, x, f
end`, `10, 20, 3`, false},
	// And here it is a break.
	{"an_if_followed_by_break", `
function K382(a, b, n)
  local f
  for i = 1, n do
    if b > 0 then
      f = function() return b end
    end
    break
  end
  return a, 0, f
end`, `10, 20, 3`, false},
	{"a_global_at_the_end_of_an_if_branch", `
function K382(a, b)
  if b > 0 then
    G382 = function() return b end
  end
  local f = G382
  return a, 0, f
end`, `10, 20`, false},
	// And two more stores: into a table field (SETTABLE) and into an upvalue (SETUPVAL).
	{"a_table_field_at_the_end_of_an_if_branch", `
function K382(a, b, t)
  if b > 0 then
    t.f = function() return b end
  end
  local f = t.f
  return a, 0, f
end`, `10, 20, {}`, false},
	{"an_upvalue_assigned_at_the_end_of_an_if_branch", `
local up
function K382(a, b)
  if b > 0 then
    up = function() return b end
  end
  local f = up
  return a, 0, f
end`, `10, 20`, false},
	{"a_closure_over_the_loop_variable", `
function K382(a, b)
  local f
  for i = 1, 4 do
    f = function() return i + b end
  end
  return a, 0, f
end`, `10, 20`, false},
	// The if statement is the last one of the while body: the jump that skips the branch goes
	// straight back to the loop's start, and the branch ends in the loop's own JMP.
	{"an_if_branch_that_ends_a_while_body", `
function K382(u, x)
  local i, f = 0, nil
  while i < u do
    i = i + 1
    if i > 1 then
      f = function() return x end
    end
  end
  return u, i, f
end`, `6, 2`, false},
	// The left operand is a comparison: its result is made a boolean by two LOADBOOLs, and a
	// JMP over them follows the pseudo-instruction.
	{"the_right_operand_of_and_after_a_comparison", `
function K382(a, b)
  local f = a < b and function() return b end
  return a, 0, f
end`, `10, 20`, false},
	// An operand whose short-circuit skips the closure is a "not": like a comparison it leaves a
	// jump that needs a boolean made for it, so the same JMP and LOADBOOLs follow.
	{"the_right_operand_of_or_after_not", `
function K382(a, b)
  local f = not a or function() return b end
  return a, 0, f
end`, `10, 20`, false},
	// The comparison is not the operand next to the closure, but its jump still skips the
	// closure.
	{"the_last_operand_of_or_after_an_earlier_comparison", `
function K382(a, b)
  local c = nil
  local f = a > b or c or function() return b end
  return a, 0, f
end`, `10, 20`, false},
	// The left operand is a constant that makes the closure the result: the compiler emits no
	// jump at all.
	{"the_right_operand_of_or_after_a_constant", `
function K382(a, b)
  local f = false or function() return b end
  return a, 0, f
end`, `10, 20`, false},
	// The left operand is a constant that is the result itself. The compiler still emits the
	// TEST and a JMP that lands right behind the pseudo-instruction, so the block ends in it,
	// but the JMP is always taken and that block never runs.
	{"the_right_operand_of_or_after_a_constant_that_is_the_result", `
function K382(a, b)
  local f = 1 or function() return b end
  return a, 0, f
end`, `10, 20`, false},
	{"the_right_operand_of_and_after_a_constant_that_is_the_result", `
function K382(a, b)
  local f = nil and function() return b end
  return a, 0, f
end`, `10, 20`, false},
	// The expression is a condition: its value is tested, not stored, and a TEST follows the
	// pseudo-instruction.
	{"the_last_operand_of_and_in_a_condition", `
function K382(a, b)
  local f = function() return 7 end
  local r = 0
  if a and function() return b end then
    r = b
  end
  return a, r, f
end`, `10, 20`, false},
	// A LOADBOOL right before the CLOSURE. LOADBOOL can skip the next instruction, so a
	// translator may start a block at each of the two words after it; when it does that for a
	// LOADBOOL that skips nothing, the second of those words is the pseudo-instruction and a
	// block starts with it. P4 splits blocks that way and declines to translate such a function
	// natively, see closureAfterLoadBoolRunsCompiled.
	{"after_a_local_set_to_false", `
function K382(a, b)
  local done = false
  local function f() return b end
  return a, done, f
end`, `10, 20`, true},
	{"after_a_local_set_to_a_comparison", `
function K382(a, b)
  local less = a < b
  local f = function() return b end
  return a, less, f
end`, `10, 20`, true},
	{"after_an_assignment_of_true", `
function K382(a, b)
  local x, f
  x = true
  f = function() return b end
  return a, x, f
end`, `10, 20`, true},
	{"after_true_in_a_table_constructor", `
function K382(a, b)
  local t = {true, function() return b end}
  return a, t[1], t[2]
end`, `10, 20`, true},
	// In a loop the first parameter is read again after the closure was made.
	{"after_a_local_set_to_false_in_a_loop", `
function K382(n, x)
  local c, f = 0, nil
  for i = 1, 30 do
    local last = false
    f = function() return x end
    if i > n then break end
    c = c + 1
  end
  return n, c, f
end`, `5, 100`, true},
	// The word that gets executed copies register 0 to itself: the block ends in the
	// pseudo-instruction and the first parameter still comes out right. The first kernel
	// captures only the first parameter; in the second it is the last one captured, and a block
	// that ends in the pseudo-instructions has only its last word executed.
	{"the_first_parameter_at_the_end_of_an_if_branch", `
function K382(a, b)
  local f
  if b > 0 then
    f = function() return a end
  end
  return a, 0, f
end`, `10, 20`, false},
	{"two_locals_at_the_end_of_an_if_branch_the_first_parameter_last", `
function K382(a, b)
  local f
  if b > 0 then
    f = function() return b + a end
  end
  return a, 0, f
end`, `10, 20`, false},
	// After a LOADBOOL the block starts with the pseudo-instructions and every one of them is
	// executed in turn, so a first parameter captured last does not save it: register 0 ends up
	// with the other captured variable. Capturing the first parameter alone is harmless again.
	{"after_a_local_set_to_false_the_first_parameter_last", `
function K382(a, b)
  local done = false
  local function f() return b + a end
  return a, done, f
end`, `10, 20`, true},
	{"after_a_local_set_to_false_only_the_first_parameter", `
function K382(a, b)
  local done = false
  local function f() return a end
  return a, done, f
end`, `10, 20`, true},
	// Both at once: the LOADBOOL comes right before the CLOSURE, and the pseudo-instructions are
	// the last words before a jump target. The block that starts with the first
	// pseudo-instruction runs up to the jump target, so every word is executed, as after any
	// LOADBOOL, and the first parameter captured last does not save it.
	{"after_an_assignment_of_true_at_the_end_of_an_if_branch_the_first_parameter_last", `
function K382(a, b)
  local x, f
  if b > 0 then
    x = true
    f = function() return b + a end
  end
  return a, x, f
end`, `10, 20`, true},
	// Nothing is captured, so the block ends in the CLOSURE itself, an instruction like any
	// other.
	{"a_closure_that_captures_nothing", `
function K382(a, b)
  local f
  if b > 0 then
    f = function() return 1 end
  end
  return a, 0, f
end`, `10, 20`, false},
}

// TestTiered_ClosureAtTheEndOfABlock runs each kernel the four ways
// TestTiered_ClearWhileTraversing does and requires them to agree with each other and with
// lua5.1. The run chunk calls the kernel three times. In the run that warms up first and then
// forces promotion the first of those compiles the kernel and the other two run it as compiled
// code, and nothing else can: the closure is called through pcall, which keeps it in the
// interpreter. So that run has to enter compiled code exactly twice, which fails when the tier
// declines the kernel. The kernels with a LOADBOOL before the closure are held to that only
// where closureAfterLoadBoolRunsCompiled says the tier compiles them; elsewhere they compare
// results.
func TestTiered_ClosureAtTheEndOfABlock(t *testing.T) {
	oracle := findOracle()
	for _, c := range tieredClosureBlockEndCases {
		t.Run(c.name, func(t *testing.T) {
			warm := fmt.Sprintf("%s\nfor i = 1, 4 do K382(%s) end", c.def, c.args)
			run := fmt.Sprintf(`
local a, b, f
for i = 1, 3 do a, b, f = K382(%s) end
local ok, v = pcall(f)
return tostring(a), b, ok, v`, c.args)
			if c.afterLoadBool && !closureAfterLoadBoolRunsCompiled {
				runWarmThenForcedOn(t, oracle, warm, run, false)
				return
			}
			tiered := runWarmThenForced(t, oracle, warm, run)
			if n := tiered.GibbousEntries(); n != 2 {
				t.Errorf("warm, then force-all entered compiled code %d times, want 2: the second and third call of the kernel", n)
			}
		})
	}
}
