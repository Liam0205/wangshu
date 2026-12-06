//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package difftest

import (
	"fmt"
	"testing"
)

// tieredTailCallCalleeCases are kernels that call a compiled Lua function which ends in a tail
// call (issue #393). A caller that P3 compiled takes its register base from the transfer word
// when the callee is back, because the callee may have moved the value stack. The callee's
// tail call is finished by the interpreter, and the word still held the base the callee was
// entered with: from there on the caller read and wrote every register that many slots too
// high.
//
// setup declares what the callee tail-calls, tail is the callee's last statement, and call is
// how the kernel calls the callee. It calls it twice, which lets the number of entries into
// compiled code tell whether the kernel itself was compiled, see callbackKernelEntries. The
// twelve locals and the sum are written after the calls, and the kernel's return reads them
// from Go.
var tieredTailCallCalleeCases = []struct {
	name, setup, tail, call string
}{
	{"to_a_function_with_a_loop",
		`local function inner(x)
  local s = 0
  for i = 1, 20 do s = s + i * x end
  return s
end`,
		`return inner(x + s)`,
		`local p = work(b) + work(b)`},
	{"to_a_short_function",
		`local function inner(x) return x + 1 end`,
		`return inner(x + s)`,
		`local p = work(b) + work(b)`},
	{"to_a_function_that_tail_calls_again",
		`local function last(x) return x * 2 end
local function inner(x) return last(x + 1) end`,
		`return inner(x + s)`,
		`local p = work(b) + work(b)`},
	{"with_three_results",
		`local function inner(x) return x, x + 1, x + 2 end`,
		`return inner(x + s)`,
		`local p1, p2, p3 = work(b)
  local p4, p5, p6 = work(b)
  local p = p1 + p2 + p3 + p4 + p5 + p6`},
	{"with_no_result_wanted",
		`local count = 0
local function inner(x) count = count + x return count end`,
		`return inner(x + s)`,
		`work(b)
  work(b)
  local p = b`},
	// The callee of the tail call is a host function. The helper leaves the frame in place for
	// that and the function returns through DoReturn, which writes the transfer word itself.
	{"to_a_host_function",
		`local floor = math.floor`,
		`return floor(x + s)`,
		`local p = work(b) + work(b)`},
}

// TestTiered_CalleeEndsInATailCall runs each kernel the four ways
// TestTiered_ClearWhileTraversing does and requires them to agree with each other and with
// lua5.1.
func TestTiered_CalleeEndsInATailCall(t *testing.T) {
	oracle := findOracle()
	for _, c := range tieredTailCallCalleeCases {
		t.Run(c.name, func(t *testing.T) {
			warm := fmt.Sprintf(`
%s
local function work(x)
  local s = 0
  for i = 1, 20 do s = s + i end
  %s
end
function K393(b)
  %s
  local l1, l2, l3, l4, l5, l6 = 1, 2, 3, 4, 5, 6
  local l7, l8, l9, l10, l11, l12 = 7, 8, 9, 10, 11, 12
  return l1 + l2 + l3 + l4 + l5 + l6 + l7 + l8 + l9 + l10 + l11 + l12, p
end
for i = 1, 4 do K393(2) end`, c.setup, c.tail, c.call)
			run := `
local s, p
for i = 1, 3 do s, p = K393(2) end
return s, p`
			tiered := runWarmThenForced(t, oracle, warm, run)
			if n := tiered.GibbousEntries(); callbackKernelEntries != 0 && n != callbackKernelEntries {
				t.Errorf("warm, then force-all entered compiled code %d times, want %d: the kernel was not compiled",
					n, callbackKernelEntries)
			}
		})
	}
}

// tieredStackMoveCases are kernels in which a metamethod needs more value stack than there is,
// so the stack is moved to a larger segment while a helper of the compiled kernel is running
// (issue #394). Code that P3 compiled keeps the address of its registers in a Wasm local; the
// helper has to say that they moved, or the kernel goes on reading and writing the segment
// that was left behind.
//
// Every handler calls rec(DEPTH394). Handlers, rec and the method that method_lookup finds are
// vararg functions, which P3 does not compile: the kernel is then the only compiled function,
// and the number of entries tells whether it was compiled (stackMoveKernelEntries). DEPTH394 is 1 until the last call of the
// run chunk and 300 in that one, so the stack moves when the kernel is already compiled. The
// last case has no handler: its iterator is the host function unpack, and the stack moves
// when unpack returns the 6000 values of BIG394, which it is given in that last call. The
// kernel's parameters are the globals ARG394 and ARG394B. After stmt it writes four more
// locals and returns a sum over old and new ones together with z, the result of stmt. The
// two kernels that put a metatable on the globals table give every global the chunks use a
// value first, so that only the kernel's own access reaches the handler.
var tieredStackMoveCases = []struct {
	name, setup, stmt string
	eq                bool // the metamethod is __eq, see eqMetamethodRunsCompiled
}{
	{"add",
		`ARG394 = setmetatable({}, {__add = function(...) return rec(DEPTH394) end})`,
		`local z = o + 1`, false},
	{"unary_minus",
		`ARG394 = setmetatable({}, {__unm = function(...) return rec(DEPTH394) end})`,
		`local z = -o`, false},
	{"concat",
		`ARG394 = setmetatable({}, {__concat = function(...) return rec(DEPTH394) end})`,
		`local z = o .. 1`, false},
	{"index",
		`ARG394 = setmetatable({}, {__index = function(...) return rec(DEPTH394) end})`,
		`local z = o.foo`, false},
	{"newindex",
		`ARG394 = setmetatable({}, {__newindex = function(...) SEEN394 = rec(DEPTH394) end})`,
		`o.n = 5
  local z = 0`, false},
	// SELF leaves the method and the receiver in two registers through the helper; the kernel
	// then writes the two arguments next to them itself.
	{"method_lookup",
		`local function method(...) local self, a, b = ... return a + b end
ARG394 = setmetatable({}, {__index = function(...) rec(DEPTH394) return method end})`,
		`local z = o:m(l7, l8)`, false},
	{"global_read",
		`ARG394, ARG394B = false, false
setmetatable(_G, {__index = function(...) return rec(DEPTH394) end})`,
		`local z = UNSET394`, false},
	{"global_write",
		`ARG394, ARG394B = false, false
K394 = false
setmetatable(_G, {__newindex = function(...) rawset(_G, "SEEN394", rec(DEPTH394)) end})`,
		`UNSET394 = 5
  local z = 0`, false},
	{"lt",
		`local mt = {__lt = function(...) return rec(DEPTH394) > 0 end}
ARG394, ARG394B = setmetatable({}, mt), setmetatable({}, mt)`,
		`local z = o < o2`, false},
	{"le",
		`local mt = {__le = function(...) return rec(DEPTH394) > 0 end}
ARG394, ARG394B = setmetatable({}, mt), setmetatable({}, mt)`,
		`local z = o <= o2`, false},
	{"lt_as_a_condition",
		`local mt = {__lt = function(...) return rec(DEPTH394) > 0 end}
ARG394, ARG394B = setmetatable({}, mt), setmetatable({}, mt)`,
		`local z = 0
  if o < o2 then z = l8 end`, false},
	{"eq",
		`local mt = {__eq = function(...) return rec(DEPTH394) > 0 end}
ARG394, ARG394B = setmetatable({}, mt), setmetatable({}, mt)`,
		`local z = o == o2`, true},
	// The stack moves in a call of the iterator after which the loop goes on. The helper
	// hands the new base back as its result, not through a status.
	{"a_generic_for",
		`ARG394 = function(...) local s, c = ... if c < 2 then return c + rec(DEPTH394) end end`,
		`local z = 0
  for i in o, nil, 0 do z = z + i end`, false},
	// The stack moves in the iterator's last call, the one that returns nil and ends the
	// loop. That result of the helper has no room for an address; the kernel takes its base
	// from the transfer word.
	{"a_generic_for_whose_last_call_moves_the_stack",
		`ARG394 = function(...) local s, c = ... if c < 2 then return c + 1 end rec(DEPTH394) end`,
		`local z = 0
  for i in o, nil, 0 do z = z + i end`, false},
	// The same with a host function as the iterator. Its last call returns nil followed by
	// 5999 values, and the stack moves to make room for them.
	{"a_generic_for_whose_host_iterator_moves_the_stack",
		`ARG394 = {}
BIG394 = {}
for i = 1, 6000 do BIG394[i] = i end
BIG394[1] = nil`,
		`local z = 0
  for a, b, c in unpack, (DEPTH394 > 1 and BIG394 or o) do z = z + 1 end`, false},
}

// TestTiered_ValueStackMovesInAMetamethod runs each kernel the four ways
// TestTiered_ClearWhileTraversing does and requires them to agree with each other and with
// lua5.1.
func TestTiered_ValueStackMovesInAMetamethod(t *testing.T) {
	oracle := findOracle()
	for _, c := range tieredStackMoveCases {
		t.Run(c.name, func(t *testing.T) {
			if c.eq && !eqMetamethodRunsCompiled {
				t.Skip("compiled code on this build does not call __eq")
			}
			warm := fmt.Sprintf(`
local function rec(...)
  local n = ...
  if n == 0 then return 0 end
  local a, b, c, d, e, f = 1, 2, 3, 4, 5, 6
  return 1 + rec(n - 1)
end
DEPTH394 = 1
%s
function K394(o, o2)
  local l1, l2, l3, l4, l5, l6, l7, l8 = 1, 2, 3, 4, 5, 6, 7, 8
  %s
  local m1, m2, m3, m4 = l1 + 10, l2 + 20, l3 + 30, l4 + 40
  return m1 + m2 + m3 + m4 + l5 + l6 + l7 + l8, z
end
for i = 1, 4 do K394(ARG394, ARG394B) end`, c.setup, c.stmt)
			run := `
local s, z
for i = 1, 3 do
  if i == 3 then DEPTH394 = 300 end
  s, z = K394(ARG394, ARG394B)
end
return s, tostring(z), tostring(rawget(_G, "SEEN394"))`
			// Where the count is not checked the kernel is not required to be compiled either:
			// P4 leaves some of these kernels to the interpreter.
			tiered := runWarmThenForcedOn(t, oracle, warm, run, stackMoveKernelEntries != 0)
			if n := tiered.GibbousEntries(); stackMoveKernelEntries != 0 && n != stackMoveKernelEntries {
				t.Errorf("warm, then force-all entered compiled code %d times, want %d: the kernel was not compiled",
					n, stackMoveKernelEntries)
			}
		})
	}
}
