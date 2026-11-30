//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package difftest

import "testing"

// TestTiered_BooleanLiteralShortCircuit runs and / or expressions with a boolean literal as a
// left operand (#406, see booleanLiteralShortCircuitSrc; the last two follow an if statement
// and a loop, see statementBeforeBooleanLiteralSrc) in a kernel a tier compiles, the four
// ways TestTiered_ClearWhileTraversing does: the instructions the frontend emits for them, a
// LOADBOOL followed by a TEST of the register it wrote, have to give the same values compiled
// as interpreted.
func TestTiered_BooleanLiteralShortCircuit(t *testing.T) {
	const warm = `
function K406(a, b)
  local r1 = ((a or b) and true) or b
  local r2 = ((a or b) and false) and b
  local r3 = ((a and b) or true) or b
  local r4 = ((a and b) or false) and b
  local r5 = (a or b) and (true or b)
  local r6 = (a or b) and (false and b)
  local r7 = (a and b) or (true or b)
  local r8 = (a and b) or (false and b)
  local n = 0
  if ((a or b) and true) or b then n = n + 1 end
  if ((a and b) or false) and b then n = n + 2 end
  local s = b
  if a then s = 1 end
  local r9 = true or s
  while s do s = nil end
  local r10 = false and a
  return r1, r2, r3, r4, r5, r6, r7, r8, n, r9, r10
end
function SHOW406(...)
  local out = {}
  for i = 1, select("#", ...) do out[i] = tostring((select(i, ...))) end
  return table.concat(out, " ")
end
for i = 1, 4 do K406(i, nil) end`
	const run = `
local out = {}
out[1] = SHOW406(K406(1, 2))
out[2] = SHOW406(K406(1, nil))
out[3] = SHOW406(K406(nil, 2))
out[4] = SHOW406(K406(nil, nil))
out[5] = SHOW406(K406(false, "s"))
return table.concat(out, " | ")`
	checkWarmThenForced(t, findOracle(), warm, run)
}
