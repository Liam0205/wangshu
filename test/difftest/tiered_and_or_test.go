//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package difftest

import (
	"fmt"
	"testing"
)

// tieredAndOrCases are kernels whose result comes out of a TESTSET: `x and y` and `x or y`
// where the result goes to a register other than x's. The instruction copies x to the result
// only on the side that keeps x, and which side that is depends on its C operand: the false
// side for `and`, the true side for `or`; an emitter that ignores C leaves the result register
// of `x and y` with a false x as it was (issue #396).
//
// body computes r1 to r6 from the parameters a and b. The result registers hold a number
// before the expression, so a store that did not happen shows.
var tieredAndOrCases = []struct{ name, body string }{
	{"and_returned", `r1 = a and b`},
	{"or_returned", `r1 = a or b`},
	{"and_into_a_local_that_held_a_value", `local z = 7
  z = a and b
  r1 = z`},
	{"or_into_a_local_that_held_a_value", `local z = 7
  z = a or b
  r1 = z`},
	{"and_then_or", `r1 = a and b or 9`},
	{"or_then_and", `r1 = (a or b) and 9`},
	{"and_of_three", `r1 = a and b and 9`},
	{"or_of_three", `r1 = a or b or 9`},
	{"both_orders", `r1, r2, r3, r4 = a and b, b and a, a or b, b or a`},
	{"and_as_an_argument", `r1 = tostring(a and b)`},
	{"and_in_a_loop", `for i = 1, 3 do r1 = a and b r2 = (r2 or 0) + i end`},
}

// tieredAndOrOperands are the pairs each kernel is called with: every combination of the two
// values that are false with two that are true.
var tieredAndOrOperands = []string{
	`false, 5`, `nil, 5`, `3, 5`, `"s", 5`,
	`false, false`, `nil, false`, `3, false`,
	`false, nil`, `nil, nil`, `3, nil`,
	`0, false`, `true, "t"`,
}

// TestTiered_AndOr runs each kernel the four ways TestTiered_ClearWhileTraversing does and
// requires them to agree with each other and with lua5.1. The run chunk calls the kernel with
// every operand pair, three rounds; under force-all the first call compiles the kernel and
// the remaining thirty-five enter it. Only KAO is called once per pair:
// formatting must not add Lua calls to the entry count.
func TestTiered_AndOr(t *testing.T) {
	oracle := findOracle()
	calls := ""
	for i, ops := range tieredAndOrOperands {
		calls += fmt.Sprintf(`  do
    local r1, r2, r3, r4, r5, r6 = KAO(%s)
    out[%d] = tostring(r1) .. " " .. tostring(r2) .. " " .. tostring(r3) .. " " .. tostring(r4) .. " " .. tostring(r5) .. " " .. tostring(r6)
  end
`, ops, i+1)
	}
	for _, c := range tieredAndOrCases {
		t.Run(c.name, func(t *testing.T) {
			warm := fmt.Sprintf(`
function KAO(a, b)
  local r1, r2, r3, r4, r5, r6 = 1, 2, 3, 4, 5, 6
  %s
  return r1, r2, r3, r4, r5, r6
end
function RUNAO()
  local out = {}
%s  return table.concat(out, ", ")
end
for i = 1, 4 do RUNAO() end`, c.body, calls)
			run := `
local r
for i = 1, 3 do r = RUNAO() end
return r`
			tiered := runWarmThenForced(t, oracle, warm, run)
			if n, want := tiered.GibbousEntries(), int64(3*len(tieredAndOrOperands)-1); n < want {
				t.Errorf("warm, then force-all entered compiled code %d times, want at least %d: the kernel was not compiled", n, want)
			}
		})
	}
}
