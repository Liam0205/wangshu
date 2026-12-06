package difftest

import (
	"fmt"
	"strings"
	"testing"
)

// operandLimitCases are sources built to sit right at a limit of an instruction field (#401,
// #402, #403): a jump offset holds -131071..131071, and Bx, which names a constant or a nested
// function, indexes a table of at most 262143 entries. gen is a Lua expression in n that gives
// the source; last is the largest n lua5.1 compiles, and want what the function compiled from
// it returns. One more than last has to be turned away. The messages are not compared: lua5.1
// adds the token it was looking at, and reports the two table limits without a position.
//
// "x = 1" on a local is one instruction. The loops differ in how many instructions they add to
// the body between the two ends of their longest jump, hence the different limits.
var operandLimitCases = []struct {
	name, gen string
	last      int
	want      string
}{
	{"a_numeric_for", `"local x, c = 0, 0 for i = 1, 3 do " .. rep("x = 1 ", n) .. "c = c + 1 end return c, x"`, 131069, "3\t1"},
	{"a_generic_for", `"local x, c = 0, 0 for k in pairs({1, 2, 3}) do " .. rep("x = 1 ", n) .. "c = c + 1 end return c, x"`, 131068, "3\t1"},
	{"a_while_loop", `"local x, c = 0, 0 while c < 3 do " .. rep("x = 1 ", n) .. "c = c + 1 end return c, x"`, 131067, "3\t1"},
	{"a_repeat_loop", `"local x, c = 0, 0 repeat " .. rep("x = 1 ", n) .. "c = c + 1 until c >= 3 return c, x"`, 131068, "3\t1"},
	{"an_if_branch", `"local x, c = 0, false if c then " .. rep("x = 1 ", n) .. "end return c, x"`, 131071, "false\t0"},
	{"an_if_branch_with_else", `"local x, c = 0, true if c then " .. rep("x = 1 ", n) .. "else x = 2 end return c, x"`, 131070, "true\t1"},
	{"two_breaks_of_a_repeat", `"local x, c = 0, false repeat if c then break end " .. rep("x = 1 ", n) .. "break until true return c, x"`, 131070, "false\t1"},
	{"two_breaks_of_a_while", `"local x, c = 0, false while true do if c then break end " .. rep("x = 1 ", n) .. "break end return c, x"`, 131066, "false\t1"},
	{"an_if_without_else_whose_last_branch_is_empty", `"local x, a, b, c = 0, false, true, false if a then x = 5 elseif b then " .. rep("x = 1 ", n) .. "elseif c then end return x"`, 131066, "1"},
	{"an_if_without_else_with_two_long_branches", `"local x, a, b, c, d = 0, false, false, true, false if a then x = 5 elseif b then " .. rep("x = 1 ", 65000) .. "elseif c then " .. rep("x = 2 ", n - 65000) .. "elseif d then end return x"`, 131063, "2"},
	{"an_if_without_else_whose_last_branch_ends_in_an_if", `"local x, a, b, c, d = 0, false, true, false, false if a then x = 5 elseif b then " .. rep("x = 1 ", n) .. "elseif c then if d then end end return x"`, 131063, "1"},
	{"function_literals", `"local f " .. rep("f=function()return 1 end ", n - 1) .. "f=function()return 2 end return f()"`, 262143, "2"},
	{"constants", `"local a " .. numbers(n) .. " return a"`, 262143, "262143.5"},
}

// jumpListFarCases have two members of one jump list more than 131071 instructions apart: the
// members are chained through their offset fields, so the link between the two does not fit
// (#402). The first seven give the list a third member after them; in the last five the list
// has just the two and is patched to a target near the later one. loadstring has to return nil
// and "control structure too long", as it does in lua5.1.
var jumpListFarCases = []struct{ name, gen string }{
	{"three_breaks_of_a_while", `"local x, y while true do if y then break end " .. rep("x = 1 ", 131080) .. "if y then break end break end"`},
	{"three_breaks_of_a_repeat", `"local x, y repeat if y then break end " .. rep("x = 1 ", 131080) .. "if y then break end break until true"`},
	{"three_breaks_of_a_numeric_for", `"local x, y for i = 1, 2 do if y then break end " .. rep("x = 1 ", 131080) .. "if y then break end break end"`},
	{"three_breaks_after_other_code", `"local x, y, z " .. rep("z = 5 ", 140000) .. "while true do if y then break end " .. rep("x = 1 ", 131080) .. "if y then break end break end"`},
	{"three_operands_of_or", `"local a, b, x local r = a or {" .. rep("x,", 131080) .. "} or b"`},
	{"three_operands_of_and", `"local a, b, x local r = a and {" .. rep("x,", 131080) .. "} and b"`},
	{"three_operands_of_and_in_a_condition", `"local a, c, x if a and {" .. rep("x,", 131080) .. "} and c then x = 1 end"`},
	{"an_if_before_the_break_of_a_repeat", `"local x, c repeat if c then " .. rep("x = 1 ", 131080) .. "end break until true"`},
	{"an_if_at_the_end_of_an_else_branch", `"local x, a, b if a then x = 1 else " .. rep("x = 1 ", 131080) .. "if b then x = 2 end end"`},
	{"and_with_an_operand_in_parentheses", `"local a, b, x local r = a and ({" .. rep("x,", 131080) .. "} and b)"`},
	{"or_with_an_operand_in_parentheses", `"local a, b, x local r = a or ({" .. rep("x,", 131080) .. "} or b)"`},
	{"or_with_a_comparison", `"local a, b, x local r = a or {" .. rep("x,", 131080) .. "} == b"`},
}

// operandLimitCasesTooLargeForRace are the two cases with 262143 entries in one table. Under the
// race detector they take 1.5 and 0.7 GiB; the same two limits are tested without a State in
// internal/frontend/compile (TestFunctionLiteralAndConstantCounts).
var operandLimitCasesTooLargeForRace = map[string]bool{"function_literals": true, "constants": true}

// TestDiff_OperandLimits compiles each source with loadstring at its limit and one past it, and
// compares with lua5.1 where one is installed and with the recorded result otherwise.
func TestDiff_OperandLimits(t *testing.T) {
	oracle := findOracle()
	for _, c := range operandLimitCases {
		t.Run(c.name, func(t *testing.T) {
			if raceEnabled && operandLimitCasesTooLargeForRace[c.name] {
				t.Skip("too much memory under the race detector")
			}
			src := fmt.Sprintf(`
local rep = string.rep
local function numbers(n)
  local t = {}
  for i = 1, n do t[i] = "a=" .. i .. ".5" end
  return table.concat(t, " ")
end
local function gen(n) return %s end
local out = {}
local f = loadstring(gen(%d))
if f then
  local r = {pcall(f)}
  for i = 2, #r do out[#out + 1] = tostring(r[i]) end
  out[#out + 1] = tostring(r[1])
else
  out[#out + 1] = "rejected"
end
local ok, g = pcall(loadstring, gen(%d))
out[#out + 1] = ok and g and "one more compiles" or "one more is rejected"
return table.concat(out, "\t")`, c.gen, c.last, c.last+1)
			want := c.want + "\ttrue\tone more is rejected"
			if oracle != "" {
				if got := strings.TrimSuffix(runOracle(t, oracle, wrapForOracle(src)), "\n"); got != want {
					t.Errorf("the recorded result is not lua5.1's:\n  recorded: %q\n  lua5.1:   %q", want, got)
				}
			}
			if got := strings.TrimSuffix(runWangshu(t, src), "\n"); got != want {
				t.Errorf("wangshu:\n  got:  %q\n  want: %q", got, want)
			}
		})
	}
	for _, c := range jumpListFarCases {
		t.Run("far/"+c.name, func(t *testing.T) {
			src := fmt.Sprintf(`
local rep = string.rep
local ok, f, msg = pcall(loadstring, %s)
return ok, f, (string.find(tostring(msg), "control structure too long", 1, true)) ~= nil`, c.gen)
			const want = "true\tnil\ttrue"
			if oracle != "" {
				if got := strings.TrimSuffix(runOracle(t, oracle, wrapForOracle(src)), "\n"); got != want {
					t.Errorf("the recorded result is not lua5.1's:\n  recorded: %q\n  lua5.1:   %q", want, got)
				}
			}
			if got := strings.TrimSuffix(runWangshu(t, src), "\n"); got != want {
				t.Errorf("wangshu:\n  got:  %q\n  want: %q", got, want)
			}
		})
	}
}
