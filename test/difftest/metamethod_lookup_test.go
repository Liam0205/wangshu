package difftest

import (
	"fmt"
	"testing"
)

// metamethodLookupCases are kernels whose result depends on how a metamethod is found and
// called. TestDiff_MetamethodLookup runs them on every build, TestTiered_MetamethodLookup as
// compiled code on the builds that have a tier:
//
//   - == and ~= on two values that are not the same object (issues #388, #389). lua5.1 asks for
//     __eq when both are tables or both are userdata, takes the handler from the first operand's
//     metatable, accepts the second operand's when the two are raw-equal, and calls whatever it
//     found. P4's native EQ compares the operands' bits itself and leaves the rest to the host.
//   - arithmetic whose handler is a table with __call (issue #390).
//   - # on a userdata (issue #391), which asks for __len.
//   - indexing a string whose metatable has no __index (issue #410): only a table reads as nil
//     without one, a string raises, by name when it is the operand and without one when it is
//     a handler the chain arrived at. These kernels index a table on their first three calls
//     and switch to the value under test on the fourth (see stringIndexSetup): P4 compiles a
//     function only once the inline cache of each of its table accesses has held a hit.
//
// setup assigns the globals GA and GB, the kernel's two arguments. body computes r1..r6 from
// the parameters a and b; it loads no string constant, which would keep P3 from compiling the
// kernel. Errors come back through pcall with their position cut off, since the chunk names
// differ from the oracle's. handlerRecurses marks the one case whose handler is itself compiled
// and entered many times.
var metamethodLookupCases = []struct {
	name, setup, body string
	handlerRecurses   bool
}{
	// == / ~=: operands for which __eq is not consulted.
	{"eq_two_numbers", `GA, GB = 1, 2`, eqKernelBody, false},
	{"eq_two_numbers_one_ulp_apart", `GA, GB = 1.03125, 1.03125 + 2^-52`, eqKernelBody, false},
	{"eq_one_table_twice", `GA = setmetatable({}, {__eq = function() return false end}) GB = GA`, eqKernelBody, false},
	{"eq_two_plain_tables", `GA, GB = {}, {}`, eqKernelBody, false},
	{"eq_a_table_and_nil", `GA, GB = setmetatable({}, {__eq = function() return true end}), nil`, eqKernelBody, false},
	{"eq_a_table_and_a_number", `GA, GB = setmetatable({}, {__eq = function() return true end}), 1`, eqKernelBody, false},
	{"eq_a_table_and_a_string", `GA, GB = setmetatable({}, {__eq = function() return true end}), "s"`, eqKernelBody, false},
	{"eq_a_table_and_a_function", `GA, GB = setmetatable({}, {__eq = function() return true end}), print`, eqKernelBody, false},
	{"eq_a_table_and_a_userdata", `GA, GB = setmetatable({}, {__eq = function() return true end}), io.stdout`, eqKernelBody, false},
	{"eq_a_userdata_and_a_table",
		`getmetatable(io.stdout).__eq = function() return true end
GA, GB = io.stdout, setmetatable({}, {__eq = getmetatable(io.stdout).__eq})`, eqKernelBody, false},
	{"eq_two_functions", `GA, GB = print, type`, eqKernelBody, false},
	{"eq_two_coroutines", `GA, GB = coroutine.create(function() end), coroutine.create(function() end)`, eqKernelBody, false},
	{"eq_only_the_second_table_has_a_metatable",
		`GA, GB = {}, setmetatable({}, {__eq = function() return true end})`, eqKernelBody, false},
	{"eq_only_the_first_table_has_a_metatable",
		`GA, GB = setmetatable({}, {__eq = function() return true end}), {}`, eqKernelBody, false},
	// == / ~=: the handler is found.
	{"eq_two_tables_sharing_a_metatable",
		`local mt = {__eq = function() return true end}
GA, GB = setmetatable({}, mt), setmetatable({}, mt)`, eqKernelBody, false},
	{"eq_two_tables_sharing_a_metatable_without_eq",
		`local mt = {}
GA, GB = setmetatable({}, mt), setmetatable({}, mt)`, eqKernelBody, false},
	{"eq_two_metatables_holding_the_same_handler",
		`local eq = function() return true end
GA, GB = setmetatable({}, {__eq = eq}), setmetatable({}, {__eq = eq})`, eqKernelBody, false},
	{"eq_two_metatables_holding_different_handlers",
		`GA, GB = setmetatable({}, {__eq = function() return true end}), setmetatable({}, {__eq = function() return true end})`, eqKernelBody, false},
	{"eq_handler_sees_the_operands_in_order",
		`local mt = {}
GA, GB = setmetatable({}, mt), setmetatable({}, mt)
mt.__eq = function(x, y) return rawequal(x, GA) and rawequal(y, GB) end`, eqKernelBody, false},
	{"eq_handler_returns_nil",
		`local mt = {__eq = function() return nil end}
GA, GB = setmetatable({}, mt), setmetatable({}, mt)`, eqKernelBody, false},
	{"eq_handler_returns_zero_and_more",
		`local mt = {__eq = function() return 0, false, nil end}
GA, GB = setmetatable({}, mt), setmetatable({}, mt)`, eqKernelBody, false},
	{"eq_handler_raises",
		`local mt = {__eq = function() error("from __eq") end}
GA, GB = setmetatable({}, mt), setmetatable({}, mt)`, eqKernelBody, false},
	{"eq_handler_compares_two_other_objects",
		`local inner = {__eq = function() return true end}
local p, q = setmetatable({}, inner), setmetatable({}, inner)
local mt = {__eq = function() return p == q end}
GA, GB = setmetatable({}, mt), setmetatable({}, mt)`, eqKernelBody, false},
	// == / ~=: the handler is not a function.
	{"eq_handler_is_a_callable_table",
		`local mt = {__eq = setmetatable({}, {__call = function(self, x, y) return rawequal(y, GB) end})}
GA, GB = setmetatable({}, mt), setmetatable({}, mt)`, eqKernelBody, false},
	{"eq_handler_is_a_number",
		`local mt = {__eq = 5}
GA, GB = setmetatable({}, mt), setmetatable({}, mt)`, eqKernelBody, false},
	{"eq_two_metatables_holding_the_same_number",
		`GA, GB = setmetatable({}, {__eq = 5}), setmetatable({}, {__eq = 5})`, eqKernelBody, false},
	{"eq_one_shared_metatable_holding_nan",
		`local mt = {__eq = 0/0}
GA, GB = setmetatable({}, mt), setmetatable({}, mt)`, eqKernelBody, false},
	{"eq_two_metatables_holding_nan",
		`GA, GB = setmetatable({}, {__eq = 0/0}), setmetatable({}, {__eq = 0/0})`, eqKernelBody, false},
	// The minus zero is computed: as a constant, -0 shares the slot of 0 in lua5.1's constant
	// table and both handlers would be plus zero.
	{"eq_two_metatables_holding_zero_and_minus_zero",
		`local zero = 0
GA, GB = setmetatable({}, {__eq = zero}), setmetatable({}, {__eq = -zero})`, eqKernelBody, false},
	{"eq_handler_is_false",
		`local mt = {__eq = false}
GA, GB = setmetatable({}, mt), setmetatable({}, mt)`, eqKernelBody, false},
	// == / ~= on userdata.
	{"eq_two_userdata_without_eq", `GA, GB = io.stdout, io.stderr`, eqKernelBody, false},
	{"eq_two_userdata_with_eq",
		`getmetatable(io.stdout).__eq = function(x, y) return rawequal(x, io.stdout) and rawequal(y, io.stderr) end
GA, GB = io.stdout, io.stderr`, eqKernelBody, false},
	{"eq_one_userdata_twice",
		`getmetatable(io.stdout).__eq = function() return false end
GA, GB = io.stdout, io.stdout`, eqKernelBody, false},
	{"eq_two_userdata_whose_handler_is_a_number",
		`getmetatable(io.stdout).__eq = 5
GA, GB = io.stdout, io.stderr`, eqKernelBody, false},
	// Arithmetic handlers that are not functions.
	{"arith_handler_is_a_callable_table",
		`local h = setmetatable({}, {__call = function(self, x, y) return 7 end})
local mt = {__add = h, __sub = h, __mul = h, __div = h, __mod = h, __pow = h}
GA, GB = setmetatable({}, mt), setmetatable({}, mt)`, arithKernelBody, false},
	{"arith_handler_is_a_callable_table_and_the_other_operand_a_number",
		`local h = setmetatable({}, {__call = function(self, x, y) return 7 end})
local mt = {__add = h, __sub = h, __mul = h, __div = h, __mod = h, __pow = h}
GA, GB = setmetatable({}, mt), 2`, arithKernelBody, false},
	{"arith_handler_is_a_number",
		`local mt = {__add = 5}
GA, GB = setmetatable({}, mt), setmetatable({}, mt)`, arithKernelBody, false},
	{"arith_handler_is_a_function",
		`local h = function(x, y) return 7 end
local mt = {__add = h, __sub = h, __mul = h, __div = h, __mod = h, __pow = h}
GA, GB = setmetatable({}, mt), setmetatable({}, mt)`, arithKernelBody, false},
	// The length of a userdata.
	{"len_of_a_userdata_with_len",
		`getmetatable(io.stdout).__len = function(...)
  local x, y = ...
  return select("#", ...) == 2 and y == nil and rawequal(x, io.stdout) and 7 or 8
end
GA = io.stdout`, lenKernelBody, false},
	{"len_of_a_userdata_without_len", `GA = io.stdout`, lenKernelBody, false},
	{"len_of_a_userdata_whose_handler_is_a_callable_table",
		`getmetatable(io.stdout).__len = setmetatable({}, {__call = function(self, x) return 9 end})
GA = io.stdout`, lenKernelBody, false},
	{"len_of_a_userdata_whose_handler_is_a_number",
		`getmetatable(io.stdout).__len = 5
GA = io.stdout`, lenKernelBody, false},
	{"len_of_a_userdata_whose_handler_raises",
		`getmetatable(io.stdout).__len = function() error("from __len") end
GA = io.stdout`, lenKernelBody, false},
	{"len_of_a_userdata_whose_handler_recurses",
		`local function down(n) if n == 0 then return 0 end return 1 + down(n - 1) end
getmetatable(io.stdout).__len = function() return down(150) end
GA = io.stdout`, lenKernelBody, true},
	{"len_of_a_table_ignores_len",
		`GA = setmetatable({1, 2, 3}, {__len = function() return 9 end})`, lenKernelBody, false},
	{"len_of_a_string", `GA = "four"`, lenKernelBody, false},
	// Indexing a string.
	{"index_of_a_string_without_index",
		stringIndexSetup(`getmetatable("").__index = nil`, `"s"`), indexKernelBody, false},
	{"method_of_a_string_without_index",
		stringIndexSetup(`getmetatable("").__index = nil`, `"s"`), methodKernelBody, false},
	{"index_through_a_handler_that_is_a_string_without_index",
		stringIndexSetup(`getmetatable("").__index = nil`, `setmetatable({}, {__index = "s"})`), indexKernelBody, false},
	{"method_through_a_handler_that_is_a_string_without_index",
		stringIndexSetup(`getmetatable("").__index = nil`, `setmetatable({}, {__index = "s"})`), methodKernelBody, false},
	{"index_of_a_string_whose_index_is_a_function",
		stringIndexSetup(`getmetatable("").__index = function(s, k) return 7 end`, `"s"`), indexKernelBody, false},
	{"index_of_a_string_whose_index_is_a_string",
		stringIndexSetup(`getmetatable("").__index = "other"`, `"s"`), indexKernelBody, false},
	{"index_of_a_string_with_the_library_as_index", stringIndexSetup(``, `"s"`), indexKernelBody, false},
	{"index_of_a_table_without_index", stringIndexSetup(``, `{}`), indexKernelBody, false},
}

// stringIndexSetup is the setup of the kernels that index a string. pre runs first; the kernel's
// first argument starts as a table that answers every access of indexKernelBody and
// methodKernelBody, and the kernel itself replaces it with final once left has run down, which
// is on its fourth call, the last one of the warm chunk.
func stringIndexSetup(pre, final string) string {
	return fmt.Sprintf(`%s
local left, final = 3, %s
GA, GB = {7, 9, x = function() return 8 end, y = 8}, 2`, pre, final)
}

const eqKernelBody = `
  r1 = a == b
  r2 = a ~= b
  if a == b then r3 = 1 else r3 = 2 end
  local n = 0
  for i = 1, 3 do
    if a ~= b then n = n + 1 end
  end
  r4 = n
  r5 = not (a == b)
  r6 = l1 + l2 + l3 + l4 + l5 + l6 + l7 + l8`

const arithKernelBody = `
  r1 = a + b
  r2 = a - b
  r3 = a * b
  r4 = a / b
  r5 = a % b
  r6 = a ^ b + l1 + l2 + l3 + l4 + l5 + l6 + l7 + l8`

const indexKernelBody = `
  r1 = a[1]
  r2 = a.y
  r3 = a[b]
  if left == 0 then GA = final else left = left - 1 end
  r6 = l1 + l2 + l3 + l4 + l5 + l6 + l7 + l8`

const methodKernelBody = `
  r1 = a:x()
  if left == 0 then GA = final else left = left - 1 end
  r6 = l1 + l2 + l3 + l4 + l5 + l6 + l7 + l8`

const lenKernelBody = `
  r1 = #a
  r2 = #a + 1
  r6 = l1 + l2 + l3 + l4 + l5 + l6 + l7 + l8`

// metamethodLookupChunks returns the two chunks of a case. The warm chunk defines the kernel KM,
// which keeps eight locals alive across the operation (a handler that ran on a frame built in
// the wrong place would show in r6), and calls it four times; the run chunk calls it three more
// times and returns what the last call gave. The wrapper does not tail-call the kernel: a tail
// call from the interpreter would not enter compiled code.
func metamethodLookupChunks(setup, body string) (warm, run string) {
	warm = fmt.Sprintf(`
function SHOWM(...)
  local t = {}
  for i = 1, select("#", ...) do
    t[i] = string.gsub(tostring((select(i, ...))), "^.-:%%d+: ", "")
  end
  return table.concat(t, ",")
end
%s
function KM(a, b)
  local l1, l2, l3, l4, l5, l6, l7, l8 = 1, 2, 3, 4, 5, 6, 7, 8
  local r1, r2, r3, r4, r5, r6
  %s
  return r1, r2, r3, r4, r5, r6
end
local function call()
  local r1, r2, r3, r4, r5, r6 = KM(GA, GB)
  return r1, r2, r3, r4, r5, r6
end
function RUNKM() return SHOWM(pcall(call)) end
for i = 1, 4 do RUNKM() end`, setup, body)
	run = `
local r
for i = 1, 3 do r = RUNKM() end
return r`
	return warm, run
}

// TestDiff_MetamethodLookup compares each kernel with lua5.1 on whatever this build runs by
// default.
func TestDiff_MetamethodLookup(t *testing.T) {
	oracle := findOracle()
	if oracle == "" {
		t.Skip("lua5.1 oracle not found on PATH; skipping difftest")
	}
	for _, c := range metamethodLookupCases {
		t.Run(c.name, func(t *testing.T) {
			warm, run := metamethodLookupChunks(c.setup, c.body)
			src := "do " + warm + "\nend\n" + run
			want := runOracle(t, oracle, wrapForOracle(src))
			if got := runWangshu(t, src); got != want {
				t.Errorf("byte-diff:\n  wangshu: %q\n  oracle:  %q", got, want)
			}
		})
	}
}
