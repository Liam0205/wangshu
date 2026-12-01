//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package difftest

import "testing"

// TestTiered_BooleanLiteralShortCircuit runs and / or expressions with a boolean literal as a
// left operand (#406, see booleanLiteralShortCircuitSrc; the last two follow an if statement
// and a loop, see statementBeforeBooleanLiteralSrc) in kernels a tier compiles, the four
// ways TestTiered_ClearWhileTraversing does: the instructions the frontend emits for them, a
// LOADBOOL followed by a TEST or a TESTSET of the register it wrote, have to give the same
// values compiled as interpreted. K406 has the TESTs. KSET406 has the TESTSETs: its results go
// to locals that already hold a value, so the literal is tested in one register and stored to
// another, and a store that is skipped leaves the 7 (or the true) behind.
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
function KSET406(a, b)
  local z1 = 7
  z1 = false and b
  local z2 = 7
  z2 = a or (false and b)
  local z3 = true
  z3 = false and a ~= nil
  local z4 = 7
  z4 = true or b
  local z5 = 7
  z5 = a and (true or b)
  return z1, z2, z3, z4, z5
end
function SHOW406(...)
  local out = {}
  for i = 1, select("#", ...) do out[i] = tostring((select(i, ...))) end
  return table.concat(out, " ")
end
for i = 1, 4 do K406(i, nil) KSET406(i, nil) end`
	const run = `
local out = {}
out[1] = SHOW406(K406(1, 2))
out[2] = SHOW406(K406(1, nil))
out[3] = SHOW406(K406(nil, 2))
out[4] = SHOW406(K406(nil, nil))
out[5] = SHOW406(K406(false, "s"))
out[6] = SHOW406(KSET406(1, 2))
out[7] = SHOW406(KSET406(1, nil))
out[8] = SHOW406(KSET406(nil, 2))
out[9] = SHOW406(KSET406(nil, nil))
out[10] = SHOW406(KSET406(false, "s"))
return table.concat(out, " | ")`
	checkWarmThenForced(t, findOracle(), warm, run)
}

// TestTiered_BooleanLiteralCondition runs loops and an if whose whole condition is the literal
// false (#406) in kernels a tier compiles, the four ways TestTiered_ClearWhileTraversing does.
// The frontend loads and tests the literal, so the loop of `repeat ... until false` is closed
// by a LOADBOOL, a TEST of the register it wrote and the JMP back, and it is left by break or
// by return only.
func TestTiered_BooleanLiteralCondition(t *testing.T) {
	const warm = `
function KUNTIL406(n)
  local i, s = 0, 0
  repeat
    i = i + 1
    s = s + i
    if i >= n then break end
  until false
  return i, s
end
function KRET406(n)
  local i = 0
  repeat
    i = i + 2
    if i > n then return i end
  until false
end
function KDEAD406(a, n)
  local x = 0
  while false do
    x = x + 100
    if x > 500 then break end
  end
  for i = 1, n do
    if false then
      x = x + 1000
    elseif a then
      x = x + i
    else
      x = x - i
    end
  end
  return x
end
for i = 1, 4 do KUNTIL406(i) KRET406(i) KDEAD406(i, i) end`
	const run = `
local out = {}
local function put(...)
  local parts = {}
  for i = 1, select("#", ...) do parts[i] = tostring((select(i, ...))) end
  out[#out + 1] = table.concat(parts, " ")
end
put(KUNTIL406(1))
put(KUNTIL406(300))
put(KRET406(0))
put(KRET406(301))
put(KDEAD406(true, 40))
put(KDEAD406(nil, 40))
put(KDEAD406(false, 0))
return table.concat(out, " | ")`
	checkWarmThenForced(t, findOracle(), warm, run)
}
