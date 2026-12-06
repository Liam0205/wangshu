//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package difftest

import (
	"testing"

	"github.com/Liam0205/wangshu"
)

// The cases here are about a function that tail calls itself, and what the functions it
// calls see of the stack above them. Every tail call replaces a frame, and lua5.1 keeps
// count: debug.getinfo shows each replaced frame as a "tail" entry with no line, and
// error(msg, level) finds no position at such a level. On P4 the native translator turns a
// self tail call into a jump back to the function's entry, without leaving the compiled
// code, and the levels have to come out the same.
//
// SELF426 counts down by tail calls and adds the global X426 to its sum at the end; MID426
// does the same when n reaches 2 and goes on, so that the compiled code is left and
// re-entered with tail calls on both sides. What X426 holds decides what happens: a table
// whose __add handler records the levels above itself, or one whose handler raises with
// level 2 to 5. Both have a loop in their bodies, so that a compiled caller's tail call
// enters their native code as well. The levels looked at stop below the chunk that calls
// RUN426: what is under it differs between lua5.1 and an embedding host.
//
// The callers: F calls a function that tail calls SELF426, D calls SELF426 itself, N calls
// a function with a loop of its own that tail calls SELF426, G calls MID426. With n = 40
// more frames are replaced than any of the levels looked at.
const tieredSelfTailLevelsWarm = `
X426 = 0
local function SELF426(n, acc, a, b, c, d)
  local s = 0
  for i = 1, 2 do s = s + i end
  if n == 0 then return acc + X426 end
  return SELF426(n - 1, acc + s, a, b, c, d)
end
local function MID426(n, acc)
  local s = 0
  for i = 1, 2 do s = s + i end
  if n == 2 then acc = acc + X426 end
  if n == 0 then return acc end
  return MID426(n - 1, acc + s)
end
local function RTC426(n) return SELF426(n, 0, 3, 4, 5, 6) end
local function RTN426(n)
  local w = 0
  for i = 1, 3 do w = w + i end
  return SELF426(n, w - 6, 3, 4, 5, 6)
end
local function F426(n) local r = RTC426(n) return r end
local function D426(n) local r = SELF426(n, 0, 3, 4, 5, 6) return r end
local function N426(n) local r = RTN426(n) return r end
local function G426(n) local r = MID426(n, 0) return r end
for i = 1, 300 do F426(3) D426(3) N426(3) G426(3) G426(1) end

local function look()
  local out = {}
  for i = 3, 7 do
    local d = debug.getinfo(i, "Sl")
    out[#out + 1] = d.what .. ":" .. d.currentline
  end
  return table.concat(out, " ")
end
local LOOK
local modes = {
  look = setmetatable({}, {__add = function(x, s) LOOK = look() return 0 end}),
  e2 = setmetatable({}, {__add = function() error("E2", 2) end}),
  e3 = setmetatable({}, {__add = function() error("E3", 3) end}),
  e4 = setmetatable({}, {__add = function() error("E4", 4) end}),
  e5 = setmetatable({}, {__add = function() error("E5", 5) end}),
}
function RUN426()
  local out = {}
  for _, c in ipairs({{"F", F426}, {"D", D426}, {"N", N426}, {"G", G426}}) do
    for _, n in ipairs({0, 1, 2, 3, 40}) do
      for _, m in ipairs({"look", "e2", "e3", "e4", "e5", "look"}) do
        X426, LOOK = modes[m], nil
        local ok, v = pcall(c[2], n)
        out[#out + 1] = c[1] .. n .. m .. "=" .. tostring(LOOK or v):gsub("^.-:(%d+: )", "%1")
      end
    end
  end
  X426 = 0
  return table.concat(out, " | ")
end`

const tieredSelfTailLevelsRun = `return RUN426()`

// TestTiered_SelfTailCallLevels runs the two chunks the four ways
// TestTiered_ClearWhileTraversing does and requires them to agree with each other and with
// lua5.1. selfTailLoopHits counts the self tail calls that stayed inside compiled code on
// this build; the case is not about them when there are none.
func TestTiered_SelfTailCallLevels(t *testing.T) {
	hits := selfTailLoopHits()
	checkWarmThenForced(t, findOracle(), tieredSelfTailLevelsWarm, tieredSelfTailLevelsRun)
	if hits >= 0 && selfTailLoopHits() == hits {
		t.Errorf("no self tail call stayed inside compiled code: the case does not exercise the loop it is about")
	}
}

// How many levels a chain of self tail calls leaves. COUNT426 tail calls itself n times and
// then counts the "tail" entries above itself, with debug.getinfo and, for the chains short
// enough for a traceback to list every level, in debug.traceback as well; FC calls it
// through a function that tail calls it (one more level), DC calls it directly. The count
// stops at 31, the most a frame records (#424), in the interpreter and in compiled code
// alike, so lua5.1 is not asked.
// The longer chains are there for the compiled loop: it counts in a byte, and 255, 256 and
// 260 calls are where a count that did not stop at 31 would come round to 0 again; 5000 is
// more self tail calls than the loop makes before it lets the host bill them.
const tieredSelfTailCountWarm = `
local function COUNT426(n, acc)
  local s = 0
  for i = 1, 2 do s = s + i end
  if n == 0 then return acc + X426 end
  return COUNT426(n - 1, acc + s)
end
local function RTC426(n) return COUNT426(n, 0) end
local function FC426(n) local r = RTC426(n) return r end
local function DC426(n) local r = COUNT426(n, 0) return r end
X426 = 0
for i = 1, 300 do FC426(3) DC426(3) end
local TAILS, LISTED
X426 = setmetatable({}, {__add = function()
  local n = 0
  while debug.getinfo(3 + n, "S").what == "tail" do n = n + 1 end
  TAILS = n
  -- One "(tail call)" line of the traceback is the tail call of RUN426 by the run chunk.
  if n <= 6 then LISTED = select(2, debug.traceback("", 1):gsub("%(tail call%)", "")) - 1 end
  return 0
end})
function RUN426()
  local out = {}
  for _, c in ipairs({{"F", FC426}, {"D", DC426}}) do
    for _, n in ipairs({0, 1, 5, 29, 30, 31, 32, 100, 255, 256, 260, 5000}) do
      TAILS, LISTED = nil, "-"
      c[2](n)
      out[#out + 1] = c[1] .. n .. "=" .. tostring(TAILS) .. "/" .. LISTED
    end
  end
  return table.concat(out, " ")
end`

const tieredSelfTailCountWant = "F0=1/1 F1=2/2 F5=6/6 F29=30/- F30=31/- F31=31/- F32=31/- F100=31/- F255=31/- F256=31/- F260=31/- F5000=31/- " +
	"D0=0/0 D1=1/1 D5=5/5 D29=29/- D30=30/- D31=31/- D32=31/- D100=31/- D255=31/- D256=31/- D260=31/- D5000=31/-\n"

// TestTiered_SelfTailCallLevelCount runs the two chunks the four ways
// TestTiered_ClearWhileTraversing does, requires them to agree, and requires the counts
// above.
func TestTiered_SelfTailCallLevelCount(t *testing.T) {
	hits := selfTailLoopHits()
	st := runWarmThenForced(t, "", tieredSelfTailCountWarm, tieredSelfTailLevelsRun)
	if hits >= 0 && selfTailLoopHits() == hits {
		t.Errorf("no self tail call stayed inside compiled code: the case does not exercise the loop it is about")
	}
	prog, err := wangshu.Compile([]byte(tieredSelfTailLevelsRun), "tail-count")
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if got := runAutoOnce(t, prog, st, "warm, then force-all, again"); got != tieredSelfTailCountWant {
		t.Errorf("levels counted:\n  got  %q\n  want %q", got, tieredSelfTailCountWant)
	}
}
