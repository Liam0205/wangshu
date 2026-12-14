//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package difftest

import (
	"fmt"
	"testing"
)

// The cases here are about a function whose whole body is one method call without results,
// `t:m(...)`. P4 compiles such a function through a template that fetches the method with an
// inline check and then builds the callee's frame itself, and the method is whatever the
// receiver's field holds at that call: a Lua function, a host function, a table with a __call
// metamethod, or something that cannot be called (issue #381). Each case warms the caller up on
// one value of the field and then calls it with another.
//
// SIX381 passes six arguments: with the default thresholds a function shorter than ten
// instructions is not compiled, and the six argument loads make it long enough. ZERO381 is the
// shortest form; force-all compiles it. TWO381 asks the call for two results, which go to
// locals nothing reads: the template takes that form too. GET381 returns the call's one
// result, so a method that returns nothing has to come out as nil.
const tieredMethodCalleeWarm = `
N381 = 0
LOG381 = {}
O381 = { m = %s }
function ZERO381(t) t:m() end
function SIX381(t) t:m(1, 2, 3, 4, 5, 6) end
function REG381(t, a, b) t:m(a, b) end
function TWO381(t) local a, b = t:m(5) end
function GET381(t) local r = t:m() return r end
for i = 1, 40 do ZERO381(O381) SIX381(O381) REG381(O381, i, i) TWO381(O381) GET381(O381) end`

// tieredMethodCalleeRun installs the second value and calls the five callers through pcall
// wrappers (a Lua function called by pcall stays in the interpreter, the caller it calls does
// not, unless it is a tail call). What pcall returns after the status is logged: the error, of
// whose position only the line number is kept because the chunk names differ, or the
// wrapper's result, which is nil except for GET381; there its type is logged, an address
// would differ from run to run.
const tieredMethodCalleeRun = `
O381.m = %s
local function try(f, ...)
  local ok, msg = pcall(f, ...)
  LOG381[#LOG381 + 1] = tostring(ok) .. " " .. tostring(msg):gsub("^.-:(%%d+: )", "%%1")
end
local function zero() ZERO381(O381) end
local function six() SIX381(O381) end
local function reg() REG381(O381, 7, 8) end
local function two() TWO381(O381) end
local function get() local r = GET381(O381) return type(r) end
for i = 1, 3 do try(zero) try(six) try(reg) try(two) try(get) end
return N381, table.concat(LOG381, " | ")`

var tieredMethodCalleeKinds = []struct{ name, first, second string }{
	{"lua_function_then_host_function", `function(self) N381 = N381 + 1 end`, `type`},
	{"lua_function_then_host_function_that_raises", `function(self) N381 = N381 + 1 end`, `string.rep`},
	{"host_function_from_the_start", `tostring`, `tostring`},
	// table.sort returns nothing.
	{"lua_function_then_host_function_without_results", `function(self) N381 = N381 + 1 end`, `table.sort`},
	{"host_function_then_lua_function", `type`, `function(self, a) N381 = N381 + (a or 100) end`},
	{"lua_function_then_callable_table", `function(self) N381 = N381 + 1 end`,
		`setmetatable({}, {__call = function(self, recv, a) N381 = N381 + (a or 100) end})`},
	{"callable_table_from_the_start", `setmetatable({}, {__call = function(self, recv, a) N381 = N381 + (a or 100) end})`,
		`setmetatable({}, {__call = function(self, recv, a) N381 = N381 + (a or 1000) end})`},
	{"lua_function_then_number", `function(self) N381 = N381 + 1 end`, `0.1`},
	// A number whose low 48 bits are a multiple of 8 far beyond any arena.
	{"lua_function_then_number_with_a_large_payload", `function(self) N381 = N381 + 1 end`, `1 + 140737488355320 / 4503599627370496`},
	{"lua_function_then_string", `function(self) N381 = N381 + 1 end`, `"text"`},
	{"lua_function_then_boolean", `function(self) N381 = N381 + 1 end`, `true`},
	{"lua_function_then_plain_table", `function(self) N381 = N381 + 1 end`, `{}`},
	{"lua_function_then_coroutine", `function(self) N381 = N381 + 1 end`, `coroutine.create(function() end)`},
	{"lua_function_then_vararg_lua_function", `function(self) N381 = N381 + 1 end`, `function(...) N381 = N381 + select("#", ...) end`},
	{"lua_function_then_another_lua_function", `function(self) N381 = N381 + 1 end`, `function(self, a) N381 = N381 + (a or 100) end`},
}

// TestTiered_MethodCalleeKinds runs each case the four ways TestTiered_ClearWhileTraversing does
// and requires them to agree with each other and with lua5.1.
func TestTiered_MethodCalleeKinds(t *testing.T) {
	oracle := findOracle()
	for _, c := range tieredMethodCalleeKinds {
		t.Run(c.name, func(t *testing.T) {
			checkWarmThenForced(t, oracle, fmt.Sprintf(tieredMethodCalleeWarm, c.first), fmt.Sprintf(tieredMethodCalleeRun, c.second))
		})
	}
}

// A function whose body is `return t:m(...)`. The method reports the two stack levels above
// itself and raises with level 2: both tell a tail call from a call that left its frame on
// the stack (issue #419). RT419 is called through f, which is not a tail call, so the
// compiled RT419 is entered.
const tieredMethodTailCallWarm = `
MODE419 = "ok"
O419 = {}
function O419.m(self, a)
  if MODE419 == "err" then error("E", 2) end
  if MODE419 == "look" then
    local out = {}
    for i = 2, 3 do
      local d = debug.getinfo(i, "Sl")
      out[#out + 1] = d.what .. ":" .. d.currentline
    end
    return table.concat(out, " ")
  end
  return a
end
function RT419(t) return t:m(1, 2, 3, 4, 5, 6) end
function F419() local r = RT419(O419) return r end
for i = 1, 100 do F419() end`

const tieredMethodTailCallRun = `
local out = {}
for _, mode in ipairs({"ok", "look", "err", "ok"}) do
  MODE419 = mode
  local ok, v = pcall(F419)
  out[#out + 1] = tostring(ok) .. " " .. tostring(v)
end
return table.concat(out, " | ")`

// TestTiered_MethodTailCallLeavesNoFrame runs the two chunks the four ways
// TestTiered_ClearWhileTraversing does and requires them to agree with each other and with
// lua5.1.
func TestTiered_MethodTailCallLeavesNoFrame(t *testing.T) {
	checkWarmThenForced(t, findOracle(), tieredMethodTailCallWarm, tieredMethodTailCallRun)
}
