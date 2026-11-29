//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package difftest

import (
	"fmt"
	"strings"
	"testing"
)

// tieredCallbackAfterCallCases are kernels that call a compiled Lua function and then execute
// an instruction whose host helper calls back into Lua: a metamethod, or the iterator of a
// generic for (issue #387). The helper builds the callback's frame at the top of the stack. A
// callee that P3 compiled tears its frame down in Wasm on return and the caller restores its
// own top there too, so Go has to pick that top up again before it builds anything on it. With
// the callee's top instead, the function value and the arguments of the callback land in the
// middle of the kernel's registers.
//
// setup declares what the kernel uses, as locals of the warm chunk: they are closed upvalues by
// the time the kernel runs, and an open upvalue anywhere would keep the callee's return out of
// the Wasm path. stmt computes z from a callback. The kernel has sixteen locals between the
// call and stmt, far more than the callee's frame is high, and returns their sum. Its second
// parameter o is the global ARG387, for the kernels that set it.
var tieredCallbackAfterCallCases = []struct {
	name, setup, stmt string
	eq                bool // the callback is __eq, see eqMetamethodRunsCompiled
}{
	{"index_function",
		`local obj = setmetatable({}, {__index = function(t, k) return 7 end})`,
		`local z = obj.foo`, false},
	{"newindex_function",
		`local seen
local obj = setmetatable({}, {__newindex = function(t, k, v) seen = v + 1 end})`,
		`obj.n = 5
  local z = seen`, false},
	{"add",
		`local obj = setmetatable({}, {__add = function(x, y) return 7 end})`,
		`local z = obj + 1`, false},
	// The operand is a parameter, so the helper of the addition is the first one the kernel
	// reaches after the call: no GETUPVAL in between has been through the Go boundary.
	{"add_as_the_first_helper_after_the_call",
		`ARG387 = setmetatable({}, {__add = function(x, y) return 7 end})`,
		`local z = o + 1`, false},
	{"unary_minus",
		`local obj = setmetatable({}, {__unm = function(x) return 7 end})`,
		`local z = -obj`, false},
	{"concat",
		`ARG387 = setmetatable({}, {__concat = function(x, y) return "c" end})`,
		`local z = o .. 1`, false},
	{"eq",
		`local mt = {__eq = function(x, y) return true end}
local obj, other = setmetatable({}, mt), setmetatable({}, mt)`,
		`local z = obj == other`, true},
	{"lt",
		`local mt = {__lt = function(x, y) return true end}
local obj, other = setmetatable({}, mt), setmetatable({}, mt)`,
		`local z = obj < other`, false},
	{"le",
		`local mt = {__le = function(x, y) return true end}
local obj, other = setmetatable({}, mt), setmetatable({}, mt)`,
		`local z = obj <= other`, false},
	{"generic_for_over_next",
		`local items = {10, 20, 30}`,
		`local z = 0
  for k, v in next, items do z = z + v end`, false},
	{"generic_for_over_a_lua_iterator",
		`local function iter(s, c) if c < 3 then return c + 1 end end`,
		`local z = 0
  for i in iter, nil, 0 do z = z + i end`, false},
}

// TestTiered_CallbackAfterCompiledCall runs each kernel the four ways
// TestTiered_ClearWhileTraversing does and requires them to agree with each other and with
// lua5.1. The kernel calls the callee twice, which lets the number of entries into compiled
// code tell whether the kernel itself was compiled, see callbackKernelEntries.
func TestTiered_CallbackAfterCompiledCall(t *testing.T) {
	oracle := findOracle()
	for _, c := range tieredCallbackAfterCallCases {
		t.Run(c.name, func(t *testing.T) {
			if c.eq && !eqMetamethodRunsCompiled {
				t.Skip("compiled code on this build does not call __eq")
			}
			warm := fmt.Sprintf(`
%s
local function work(x)
  local s = 0
  for i = 1, 20 do s = s + i * x end
  return s
end
function K387(b, o)
  local p = work(b) + work(b)
  local l1, l2, l3, l4, l5, l6, l7, l8 = 1, 2, 3, 4, 5, 6, 7, 8
  local l9, l10, l11, l12, l13, l14, l15, l16 = 9, 10, 11, 12, 13, 14, 15, 16
  %s
  return l1 + l2 + l3 + l4 + l5 + l6 + l7 + l8 + l9 + l10 + l11 + l12 + l13 + l14 + l15 + l16, z, p
end
for i = 1, 4 do K387(2, ARG387) end`, c.setup, c.stmt)
			run := `
local s, z, p
for i = 1, 3 do s, z, p = K387(2, ARG387) end
return s, tostring(z), p`
			tiered := runWarmThenForced(t, oracle, warm, run)
			if n := tiered.GibbousEntries(); callbackKernelEntries != 0 && n != callbackKernelEntries {
				t.Errorf("warm, then force-all entered compiled code %d times, want %d: the kernel was not compiled",
					n, callbackKernelEntries)
			}
		})
	}
}

// TestTiered_StackGrowsAfterCompiledCall is the other thing Go does with the top of the stack:
// when a call needs a larger value stack, the slots below the top are copied to the new one
// (issue #387). The kernel calls a compiled callee, fills thirty locals and then, in its last
// call only, calls a function with 150 locals, which does not fit. With the callee's top still
// in place the copy stopped below most of the kernel's locals. There is no callback here.
func TestTiered_StackGrowsAfterCompiledCall(t *testing.T) {
	names := make([]string, 150)
	values := make([]string, 150)
	for i := range names {
		names[i] = fmt.Sprintf("v%d", i+1)
		values[i] = "x"
	}
	warm := fmt.Sprintf(`
local function work(x)
  local s = 0
  for i = 1, 20 do s = s + i * x end
  return s
end
local function big(x)
  local %s = %s
  return v1 + v150
end
function K387G(b, grow)
  local p = work(b) + work(b)
  local l1, l2, l3, l4, l5, l6, l7, l8, l9, l10 = 1, 2, 3, 4, 5, 6, 7, 8, 9, 10
  local l11, l12, l13, l14, l15, l16, l17, l18, l19, l20 = 11, 12, 13, 14, 15, 16, 17, 18, 19, 20
  local l21, l22, l23, l24, l25, l26, l27, l28, l29, l30 = 21, 22, 23, 24, 25, 26, 27, 28, 29, 30
  local q = 0
  if grow then q = big(b) end
  return l1 + l2 + l3 + l4 + l5 + l6 + l7 + l8 + l9 + l10
    + l11 + l12 + l13 + l14 + l15 + l16 + l17 + l18 + l19 + l20
    + l21 + l22 + l23 + l24 + l25 + l26 + l27 + l28 + l29 + l30, q, p
end
for i = 1, 4 do K387G(2, false) end`, strings.Join(names, ", "), strings.Join(values, ", "))
	run := `
local s, q, p
for i = 1, 3 do s, q, p = K387G(2, i == 3) end
return s, q, p`
	tiered := runWarmThenForced(t, findOracle(), warm, run)
	if n := tiered.GibbousEntries(); callbackKernelEntries != 0 && n != callbackKernelEntries {
		t.Errorf("warm, then force-all entered compiled code %d times, want %d: the kernel was not compiled",
			n, callbackKernelEntries)
	}
}
