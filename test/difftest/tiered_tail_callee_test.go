//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package difftest

import (
	"fmt"
	"testing"
)

// The cases here are about a compiled function that ends in a tail call. Its frame goes to
// the callee, and on P4 a callee that has native code runs that code on the frame: the three
// callers below are compiled by the SELF + TAILCALL template, by the TAILCALL template and by
// the native translator (it has a loop of its own), and all three reach the same kind of
// callee, a function with a loop.
//
// The callee adds the global X419 to its sum, and what X419 holds decides what happens inside
// it: a number, a table whose __add handler records the three stack levels above itself (the
// callee, the level of the tail call, the function that called the caller), a table whose
// handler raises with level 2 (the position is the callee's line) or level 3 (the level of
// the tail call has no position), or nil (the callee's own arithmetic error). The callers are
// called through F functions, which is not a tail call, so the compiled callers are entered.
const tieredTailCalleeBody = `
  local s = 0
  for i = 1, n do s = s + i * a end
  local v = X419 + s
  return v + b + c + d + e
end`

const tieredTailCalleeWarm = `
X419 = 0
local function K419(n, a, b, c, d, e)` + tieredTailCalleeBody + `
local O419 = {m = function(self, n, a, b, c, d, e)` + tieredTailCalleeBody + `}
local function RTM419(n) return O419:m(n, 2, 3, 4, 5, 6) end
local function RTC419(n) return K419(n, 2, 3, 4, 5, 6) end
local function RTN419(n)
  local w = 0
  for i = 1, 3 do w = w + i end
  return K419(n, w - 4, 3, 4, 5, 6)
end
function FM419(n) local r = RTM419(n) return r end
function FC419(n) local r = RTC419(n) return r end
function FN419(n) local r = RTN419(n) return r end
for i = 1, 100 do FM419(10) FC419(10) FN419(10) end`

const tieredTailCalleeRun = `
local function look()
  local out = {}
  for i = 3, 5 do
    local d = debug.getinfo(i, "Sl")
    out[#out + 1] = d.what .. ":" .. d.currentline
  end
  return table.concat(out, " ")
end
local values = {
  ok = 0,
  look = setmetatable({}, {__add = function(x, s) LOOK419 = look() return s end}),
  err2 = setmetatable({}, {__add = function() error("E", 2) end}),
  err3 = setmetatable({}, {__add = function() error("E", 3) end}),
}
local out = {}
for _, f in ipairs({FM419, FC419, FN419}) do
  for _, mode in ipairs({"ok", "look", "err2", "err3", "nil", "ok"}) do
    X419, LOOK419 = values[mode], nil
    local ok, v = pcall(f, 10)
    out[#out + 1] = tostring(ok) .. " " .. tostring(v):gsub("^.-:(%d+: )", "%1") .. " " .. tostring(LOOK419)
  end
end
return table.concat(out, " | ")`

// TestTiered_TailCalleeOfCompiledCode runs the two chunks the four ways
// TestTiered_ClearWhileTraversing does and requires them to agree with each other and with
// lua5.1. F is called by pcall and the handlers use debug or error, so warmed in the
// interpreter and then forced only the callers and the callees are entered as compiled code.
// tailCalleeEntries is how often that is on this build.
func TestTiered_TailCalleeOfCompiledCode(t *testing.T) {
	st := runWarmThenForced(t, findOracle(), tieredTailCalleeWarm, tieredTailCalleeRun)
	if tailCalleeEntries >= 0 {
		if n := st.GibbousEntries(); n != tailCalleeEntries {
			t.Errorf("warm, then force-all entered compiled code %d times, want %d", n, tailCalleeEntries)
		}
	}
}

// A function whose body is `return t:m(...)`, compiled by the SELF + TAILCALL template, and a
// method that is not the Lua function the caller was warmed up on: a host function (the
// template's host tail call: the results are left in the frame and the template returns
// them), a table with a __call metamethod, something that cannot be called. SIX419 passes six
// arguments so that the default thresholds compile it; REG419 passes its own parameters. The
// F functions call them without a tail call and hand on how many results came back.
const tieredMethodTailCalleeWarm = `
N419 = 0
O419 = { "x", "y", m = %s }
function SIX419(t) return t:m(1, 2, 3, 4, 5, 6) end
function REG419(t, a, b) return t:m(a, b, 3, 4, 5, 6) end
local function count(...) return select("#", ...), ... end
function FSIX419(t) return count(SIX419(t)) end
function FREG419(t, x, y) return count(REG419(t, x, y)) end
for i = 1, 40 do FSIX419(O419) FREG419(O419, 7, i) end`

// The second value is installed and the two callers are called through pcall. What is logged:
// the status, then the error with only the line number of its position (the chunk names
// differ), or the number of results and the first two, a table or function shown as its type.
const tieredMethodTailCalleeRun = `
O419.m = %s
local LOG = {}
local function show(v)
  if type(v) == "table" or type(v) == "function" then return type(v) end
  return tostring(v)
end
local function try(f, ...)
  local ok, n, a, b = pcall(f, ...)
  if ok then
    LOG[#LOG + 1] = "true " .. n .. " " .. show(a) .. " " .. show(b)
  else
    a = n
    LOG[#LOG + 1] = "false " .. tostring(a):gsub("^.-:(%%d+: )", "%%1")
  end
end
for i = 1, 3 do try(FSIX419, O419) try(FREG419, O419, 7, 8) end
return N419, table.concat(LOG, " | ")`

var tieredMethodTailCalleeKinds = []struct{ name, first, second string }{
	{"lua_function_then_host_function", `function(self, a) N419 = N419 + 1 return a end`, `type`},
	// unpack(t, 1, 2) and unpack(t, 7, 8).
	{"lua_function_then_host_function_with_two_results", `function(self, a) N419 = N419 + 1 return a end`, `unpack`},
	// table.remove returns the element it removed, and nothing for a position outside the
	// array: position 7 never is inside, position 1 is until the array is empty.
	{"lua_function_then_host_function_without_results", `function(self, a) N419 = N419 + 1 return a end`, `table.remove`},
	{"lua_function_then_host_function_that_raises", `function(self, a) N419 = N419 + 1 return a end`, `string.rep`},
	{"host_function_from_the_start", `type`, `rawequal`},
	{"host_function_then_lua_function", `type`, `function(self, a, b) N419 = N419 + a return a, b end`},
	{"lua_function_then_callable_table", `function(self, a) N419 = N419 + 1 return a end`,
		`setmetatable({}, {__call = function(self, recv, a, b) N419 = N419 + a return a, b end})`},
	{"lua_function_then_callable_table_that_raises", `function(self, a) N419 = N419 + 1 return a end`,
		`setmetatable({}, {__call = function(self, recv, a) error("E" .. a, 2) end})`},
	{"callable_table_from_the_start", `setmetatable({}, {__call = function(self, recv, a) N419 = N419 + a return a end})`,
		`setmetatable({}, {__call = function(self, recv, a, b) N419 = N419 + 10 * a return b, a end})`},
	{"lua_function_then_number", `function(self, a) N419 = N419 + 1 return a end`, `0.5`},
	{"lua_function_then_string", `function(self, a) N419 = N419 + 1 return a end`, `"text"`},
	{"lua_function_then_nil", `function(self, a) N419 = N419 + 1 return a end`, `nil`},
	{"lua_function_then_plain_table", `function(self, a) N419 = N419 + 1 return a end`, `{}`},
	{"lua_function_then_vararg_lua_function", `function(self, a) N419 = N419 + 1 return a end`,
		`function(...) N419 = N419 + select("#", ...) return select("#", ...), (select(2, ...)) end`},
	{"lua_function_then_another_lua_function", `function(self, a) N419 = N419 + 1 return a end`,
		`function(self, a, b) N419 = N419 + b return b, a end`},
}

// TestTiered_MethodTailCallCalleeKinds runs each case the four ways
// TestTiered_ClearWhileTraversing does and requires them to agree with each other and with
// lua5.1.
func TestTiered_MethodTailCallCalleeKinds(t *testing.T) {
	oracle := findOracle()
	for _, c := range tieredMethodTailCalleeKinds {
		t.Run(c.name, func(t *testing.T) {
			checkWarmThenForced(t, oracle, fmt.Sprintf(tieredMethodTailCalleeWarm, c.first), fmt.Sprintf(tieredMethodTailCalleeRun, c.second))
		})
	}
}
