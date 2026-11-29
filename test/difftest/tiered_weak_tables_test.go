//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package difftest

import (
	"testing"
)

// tieredWeakTableCases have compiled code write to, read from and count weak tables around
// collections, and compiled code set the __mode that the next collection reads (#348, #367).
// Each case has one kernel, KW: the chunks around it are vararg main chunks, which no tier
// compiles, so every entry into compiled code is a call of the kernel.
//
// The warm chunk defines the kernel and the tables it works on as globals and calls the kernel
// in the interpreter, which fills the inline caches of its table accesses for those tables; the
// run chunk goes on with the same tables. calls is how often the run chunk calls the kernel.
var tieredWeakTableCases = []struct {
	name, warm, run string
	calls           int64
}{
	// The kernel stores strings built at run time as values, in the array part and under
	// string keys. The collector must leave all of them in the weak-valued table.
	{"string_values_stored_by_compiled_code", `
function KW(w, p, n)
  for i = 1, n do
    w[i] = p .. i
    w[p .. i] = p .. i .. p
  end
  return n
end
W348 = setmetatable({}, {__mode = "v"})
for i = 1, 4 do KW(W348, "warm", 3) end`, `
local out = {}
for round = 1, 3 do
  local p = "r" .. round
  KW(W348, p, 20)
  collectgarbage() collectgarbage()
  local c = 0
  for i = 1, 20 do
    if W348[i] == p .. i then c = c + 1 end
    if W348[p .. i] == p .. i .. p then c = c + 1 end
  end
  out[round] = c
end
return table.concat(out, " ")`, 3},
	// The kernel counts what a collection left in a table with weak keys: the string keys stay,
	// the keys that were tables nobody else holds are gone.
	{"entries_counted_by_compiled_code", `
function KW(w)
  local n = 0
  for k, v in next, w do
    n = n + 1
  end
  return n
end
W348 = setmetatable({}, {__mode = "k"})
for i = 1, 4 do KW(W348) end`, `
local out = {}
for round = 1, 3 do
  for i = 1, 5 do
    W348["key" .. round .. "-" .. i] = i
    W348[{}] = i
  end
  collectgarbage() collectgarbage()
  out[round] = KW(W348)
end
return table.concat(out, " ")`, 3},
	// The kernel reads two fields with constant keys, the accesses an inline cache serves. One
	// holds a table that dies between the two calls of a round, the other a string.
	{"fields_read_by_compiled_code", `
function KW(w, n)
  local c = 0
  for i = 1, n do
    if w.obj then c = c + 1 end
    if w.str then c = c + 10 end
  end
  return c
end
W348 = setmetatable({}, {__mode = "v"})
HELD348 = {}
W348.obj, W348.str = HELD348, "s" .. 0
for i = 1, 4 do KW(W348, 2) end`, `
local out = {}
for round = 1, 3 do
  HELD348 = {}
  W348.obj, W348.str = HELD348, "s" .. round
  out[#out + 1] = KW(W348, 2)
  HELD348 = nil
  collectgarbage() collectgarbage()
  out[#out + 1] = KW(W348, 2)
end
return table.concat(out, " ")`, 6},
	// The kernel sets and removes the __mode of a metatable two tables share; each collection
	// goes by what the field is then.
	{"mode_set_by_compiled_code", `
function KW(mt, mode, n)
  for i = 1, n do
    mt.__mode = mode
  end
  return n
end
MT367 = {__mode = "k"}
A367, B367 = setmetatable({}, MT367), setmetatable({}, MT367)
for i = 1, 4 do KW(MT367, "k", 2) end`, `
local out = {}
local function left(t)
  local n = 0
  for _ in pairs(t) do n = n + 1 end
  return n
end
for round = 1, 3 do
  KW(MT367, nil, 2)
  A367[1], B367[1], A367[{}], B367[{}] = {}, {}, 1, 1
  collectgarbage()
  out[#out + 1] = left(A367) + left(B367)
  KW(MT367, "v", 2)
  collectgarbage()
  out[#out + 1] = left(A367) + left(B367)
  KW(MT367, "kv", 2)
  collectgarbage()
  out[#out + 1] = left(A367) + left(B367)
end
return table.concat(out, " ")`, 9},
}

// TestTiered_WeakTables runs each case the four ways TestTiered_ClearWhileTraversing does and
// requires them to agree with each other and with lua5.1. In the run that warms up in the
// interpreter and then forces promotion, the first call of the kernel in the run chunk compiles
// it and every later one runs it as compiled code, so that run has to enter compiled code
// calls - 1 times; it enters none when the tier declines the kernel.
func TestTiered_WeakTables(t *testing.T) {
	oracle := findOracle()
	for _, c := range tieredWeakTableCases {
		t.Run(c.name, func(t *testing.T) {
			tiered := runWarmThenForced(t, oracle, c.warm, c.run)
			if n := tiered.GibbousEntries(); n != c.calls-1 {
				t.Errorf("warm, then force-all entered compiled code %d times, want %d", n, c.calls-1)
			}
		})
	}
}
