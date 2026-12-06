//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package difftest

import (
	"testing"

	"github.com/Liam0205/wangshu"
)

// requireKernelEntries checks how many times the run that warms up and then forces promotion
// entered compiled code. Under force-all a kernel is compiled by its first call of the run
// chunk and entered by every later one, so the count is exact, and a kernel a tier stops
// compiling shows as a lower one.
func requireKernelEntries(t *testing.T, tiered *wangshu.State, want int64) {
	t.Helper()
	if n := tiered.GibbousEntries(); n != want {
		t.Errorf("warm, then force-all entered compiled code %d times, want %d (%d protos promoted): a kernel is not compiled",
			n, want, tiered.PromotionCount())
	}
}

// TestTiered_BooleanLiteralShortCircuit runs and / or expressions with a boolean literal as a
// left operand (#406, see booleanLiteralShortCircuitSrc; the last two follow an if statement
// and a loop, see statementBeforeBooleanLiteralSrc) in kernels a tier compiles, the four
// ways TestTiered_ClearWhileTraversing does: the instructions the frontend emits for them, a
// LOADBOOL followed by a TEST or a TESTSET of the register it wrote, have to give the same
// values compiled as interpreted. K406 has the TESTs. KSET406 has the TESTSETs: its results go
// to locals that already hold a value, so the literal is tested in one register and stored to
// another, and a store that is skipped leaves the 7 (or the true) behind. Both tiers do the
// store of a literal's TESTSET where they follow the literal past its test (the CFG rules of
// the two translators), not in the code they emit for a TESTSET; z5, whose `a and` tests a
// variable, is the one result of KSET406 that goes through that code.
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
	// Two kernels, five calls each.
	requireKernelEntries(t, runWarmThenForced(t, findOracle(), warm, run), 8)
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
	// Three kernels, called twice, twice and three times.
	requireKernelEntries(t, runWarmThenForced(t, findOracle(), warm, run), 4)
}

// TestTiered_DeadBranchBehindBooleanLiteral has kernels in which the side a literal false (or
// a literal true before or) never takes reads or writes a table field or a global. That
// access never runs, so its inline cache stays empty, and P4 declines a function with such an
// access in a reachable block. The literal is loaded into a register and tested; the P4 CFG
// follows the LOADBOOL past the test of its register (loadBoolContinuation), so the dead
// side is unreachable there. The last two kernels
// assign to a local that already holds a value: the test is a TESTSET, and it stores on the
// side that is taken.
func TestTiered_DeadBranchBehindBooleanLiteral(t *testing.T) {
	const warm = `
T413 = {x = 1}
function KIF413(n) local c = 0 for i = 1, n do if false then c = c + T413.x end c = c + i end return c end
function KWHILE413(n) local c = 0 for i = 1, n do while false do c = c + T413.x end c = c + i end return c end
function KELSEIF413(n) local c = 0 for i = 1, n do if i < 0 then c = c - 1 elseif false then T413.y = i end c = c + i end return c end
function KAND413(n) local c = 0 for i = 1, n do local d = false and DEBUG413 if d then c = c + 1000 end c = c + i end return c end
function KOR413(n) local c = 0 for i = 1, n do local d = true or T413.missing if d then c = c + 2 end c = c + i end return c end
function KSETAND413(n)
  local c, d = 0, 7
  for i = 1, n do
    d = false and DEBUG413
    if d == false then c = c + 3 end
    d = i
    c = c + i
  end
  return c
end
function KSETOR413(n)
  local c, d = 0, 7
  for i = 1, n do
    d = true or T413.missing
    if d == true then c = c + 5 end
    d = i
    c = c + i
  end
  return c
end
for w = 1, 4 do KIF413(3) KWHILE413(3) KELSEIF413(3) KAND413(3) KOR413(3) KSETAND413(3) KSETOR413(3) end`
	const run = `
local out = {}
for _, k in ipairs({KIF413, KWHILE413, KELSEIF413, KAND413, KOR413, KSETAND413, KSETOR413}) do
  out[#out + 1] = k(10) .. " " .. k(0) .. " " .. k(40)
end
return table.concat(out, " | ") .. " | " .. tostring(T413.y) .. " " .. tostring(DEBUG413)`
	// Seven kernels, three calls each.
	requireKernelEntries(t, runWarmThenForced(t, findOracle(), warm, run), 14)
}

// TestTiered_DeadBranchWithCodeATierDeclines is TestTiered_DeadBranchBehindBooleanLiteral with
// what P3 does not translate in the side that never runs: a string constant loaded into a
// register, a concatenation with one, a table constructor that ends in a call, a call whose
// last argument is a call. P3 declines a function with one of these in a reachable block, so
// its CFG gives the test of a boolean literal one successor as well (literalTestOutcome).
// KSETSTR413 and KSETTAB413 have the TESTSET. The callees of the last two kernels are local
// functions: a call of a global function the script defines makes the caller not compilable
// wherever the call is (ReasonUnknownCall), so such a kernel would show nothing.
func TestTiered_DeadBranchWithCodeATierDeclines(t *testing.T) {
	const warm = `
local function g() return 1, 2 end
local function f(a, b) return a + b end
function KSTR413(n) local c = 0 for i = 1, n do if false then local s = "abc" c = c + #s end c = c + i end return c end
function KCAT413(n) local c, k = 0, 0 for i = 1, n do while false do c = c .. "x" end k = k + i end return k + c end
function KANDSTR413(n) local c = 0 for i = 1, n do local d = false and "dbg" if d then c = c + 1000 end c = c + i end return c end
function KIFTAB413(n) local c = 0 for i = 1, n do if false then local t = {g()} c = c + #t end c = c + i end return c end
function KORTAB413(n) local c = 0 for i = 1, n do local d = true or {g()} if d then c = c + 2 end c = c + i end return c end
function KSETSTR413(n)
  local c, d = 0, 7
  for i = 1, n do
    d = false and "dbg"
    if d == false then c = c + 3 end
    d = i
    c = c + i
  end
  return c
end
function KSETTAB413(n)
  local c, d = 0, 7
  for i = 1, n do
    d = true or {g()}
    if d == true then c = c + 5 end
    d = i
    c = c + i
  end
  return c
end
function KIFCALL413(n) local c = 0 for i = 1, n do if false then c = c + f(g()) end c = c + i end return c end
function KORCALL413(n) local c = 0 for i = 1, n do local d = true or f(g()) if d then c = c + 2 end c = c + i end return c end
for w = 1, 4 do
  KSTR413(3) KCAT413(3) KANDSTR413(3) KIFTAB413(3) KORTAB413(3) KSETSTR413(3) KSETTAB413(3) KIFCALL413(3) KORCALL413(3)
end`
	const run = `
local out = {}
for _, k in ipairs({KSTR413, KCAT413, KANDSTR413, KIFTAB413, KORTAB413, KSETSTR413, KSETTAB413, KIFCALL413, KORCALL413}) do
  out[#out + 1] = k(10) .. " " .. k(0) .. " " .. k(40)
end
return table.concat(out, " | ")`
	// Nine kernels, three calls each.
	requireKernelEntries(t, runWarmThenForced(t, findOracle(), warm, run), 18)
}
