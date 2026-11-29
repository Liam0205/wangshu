//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package difftest

import (
	"fmt"
	"testing"
)

// tieredClosureBlockEndCases are kernels in which the instruction after a CLOSURE's last
// pseudo-instruction is a jump target: the closure is made at the end of an if branch, at the
// end of the body of a for loop, as the right operand of "or", or right before a while or
// repeat loop. A CLOSURE is followed by one word per captured variable (MOVE 0 B for a local,
// GETUPVAL 0 B for an upvalue). Those words are data, and here they are the last words of a
// basic block. A translator that takes the last word of a block for its last instruction
// executes it, which assigns the captured variable to register 0, the kernel's first parameter
// (issue #382).
//
// Every kernel returns its first parameter, read after the closure was made, and the closure.
// It does not call the closure, and returns a fixed number of values: a call in the last
// position of a return list takes all results, and P3 does not compile a function with one.
var tieredClosureBlockEndCases = []struct{ name, def, args string }{
	{"one_local_at_the_end_of_an_if_branch", `
function K382(a, b)
  local f
  if b > 0 then
    f = function() return b end
  end
  return a, 0, f
end`, `10, 20`},
	// The second word is the last of the block.
	{"two_locals_at_the_end_of_an_if_branch", `
function K382(a, b, c)
  local f
  if c > 0 then
    f = function() return b + c end
  end
  return a, 0, f
end`, `10, 20, 30`},
	{"an_upvalue_at_the_end_of_an_if_branch", `
local up = 7
function K382(a, c)
  local f
  if c then
    f = function() return up end
  end
  return a, 0, f
end`, `10, true`},
	// The first parameter is read again in later iterations.
	{"the_last_statement_of_a_numeric_for", `
function K382(n, x)
  local s, f = 0, nil
  for i = 1, 4 do
    s = s + n * i
    f = function() return x end
  end
  return n, s, f
end`, `10, 2`},
	{"the_last_statement_of_a_generic_for", `
T382 = {3, 4, 5}
function K382(t, x)
  local n, f = 0, nil
  for _, v in next, t do
    n = n + v
    f = function() return x end
  end
  return t == T382, n, f
end`, `T382, 2`},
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
end`, `6, 2`},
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
end`, `6, 2`},
	// The usual way to default a callback: the test that skips the closure jumps to the
	// instruction after its pseudo-instruction.
	{"the_right_operand_of_or", `
function K382(a, cb, b)
  cb = cb or function() return b end
  return a, 0, cb
end`, `10, nil, 20`},
	// The loop's first instruction is where its back edge lands.
	{"the_statement_before_a_while_loop", `
function K382(a, b)
  local i, f = 0, nil
  f = function() return b end
  while i < 3 do
    i = i + 1
  end
  return a, i, f
end`, `10, 20`},
	{"the_statement_before_a_repeat_loop", `
function K382(a, b)
  local i, f = 0, nil
  f = function() return b end
  repeat
    i = i + 1
  until i >= 3
  return a, i, f
end`, `10, 20`},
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
end`, `6, 2`},
	{"the_last_statement_of_a_repeat_loop", `
function K382(u, x)
  local i, f = 0, nil
  repeat
    i = i + 1
    f = function() return x end
  until i >= u
  return u, i, f
end`, `6, 2`},
	// Nothing is captured, so the block ends in the CLOSURE itself, an instruction like any
	// other.
	{"a_closure_that_captures_nothing", `
function K382(a, b)
  local f
  if b > 0 then
    f = function() return 1 end
  end
  return a, 0, f
end`, `10, 20`},
}

// TestTiered_ClosureAtTheEndOfABlock runs each kernel the four ways
// TestTiered_ClearWhileTraversing does and requires them to agree with each other and with
// lua5.1. The run chunk calls the kernel three times. In the run that warms up first and then
// forces promotion the first of those compiles the kernel and the other two run it as compiled
// code, and nothing else can: the closure is called through pcall, which keeps it in the
// interpreter. So that run has to enter compiled code exactly twice, which fails when the tier
// declines the kernel.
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
			tiered := runWarmThenForced(t, oracle, warm, run)
			if n := tiered.GibbousEntries(); n != 2 {
				t.Errorf("warm, then force-all entered compiled code %d times, want 2: the second and third call of the kernel", n)
			}
		})
	}
}
