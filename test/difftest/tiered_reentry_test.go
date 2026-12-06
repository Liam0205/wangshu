//go:build (wangshu_p3 || wangshu_p4) && wangshu_profile

package difftest

import (
	"fmt"
	"testing"
)

// tieredReentryCases are kernels that are entered again while one of their own helpers is
// still running (issue #399): an instruction of the compiled kernel calls a metamethod handler
// or an iterator, and that calls the kernel. Code that P3 compiled runs on a native stack that
// belongs to the function it was entered through, so the inner call needs an entry of its own
// or it runs over the frames the outer call is suspended in.
//
// setup installs the handler, which calls inner() once and then answers; stmt is the body of
// the kernel's loop. inner calls the kernel when it is not already inside such a call, so
// every iteration of an outer call makes one inner call of three iterations. The handlers and
// inner are vararg functions, which P3 does not compile: the kernel is the only compiled
// function.
var tieredReentryCases = []struct {
	name, setup, stmt string
	eq                bool // the handler is __eq, see eqMetamethodRunsCompiled
}{
	{"lt", `mt.__lt = function(...) local l, r = ... inner() return l.v < r.v end`,
		`if a < b then c = c + 1 end`, false},
	{"le", `mt.__le = function(...) local l, r = ... inner() return l.v <= r.v end`,
		`if a <= b then c = c + 1 end`, false},
	{"eq", `mt.__eq = function(...) local l, r = ... inner() return l.v ~= r.v end`,
		`if a == b then c = c + 1 end`, true},
	{"add", `mt.__add = function(...) inner() return 1 end`,
		`c = c + (a + b)`, false},
	{"unary_minus", `mt.__unm = function(...) inner() return 1 end`,
		`c = c + (-a)`, false},
	{"concat", `mt.__concat = function(...) inner() return 1 end`,
		`c = c + (a .. b)`, false},
	{"index", `mt.__index = function(...) inner() return 1 end`,
		`c = c + a.nope`, false},
	{"newindex", `mt.__newindex = function(...) inner() end`,
		`a.nope = i
    c = c + 1`, false},
	{"method_lookup", `local function method(...) return 1 end
mt.__index = function(...) inner() return method end`,
		`c = c + a:nope()`, false},
	{"a_generic_for", `ITER399 = function(...) local s, k = ... if k == 0 then inner() return 1 end end`,
		`for _ in ITER399, nil, 0 do c = c + 1 end`, false},
}

// TestTiered_KernelEnteredAgainFromItsOwnHelper runs each kernel the four ways
// TestTiered_ClearWhileTraversing does and requires them to agree with each other and with
// lua5.1. The kernels return their count and the number of inner calls made.
func TestTiered_KernelEnteredAgainFromItsOwnHelper(t *testing.T) {
	oracle := findOracle()
	for _, c := range tieredReentryCases {
		t.Run(c.name, func(t *testing.T) {
			if c.eq && !eqMetamethodRunsCompiled {
				t.Skip("compiled code on this build does not call __eq")
			}
			warm := fmt.Sprintf(`
local mt = {}
local depth = 0
INNER399 = 0
local function inner(...)
  if depth == 0 then
    depth = 1
    INNER399 = INNER399 + K399(P399, Q399, 3)
    depth = 0
  end
end
%s
function K399(a, b, n)
  local c = 0
  for i = 1, n do
    %s
  end
  return c
end
X399, Y399 = setmetatable({v = 1}, mt), setmetatable({v = 2}, mt)
P399, Q399 = setmetatable({v = 1}, mt), setmetatable({v = 2}, mt)
for i = 1, 4 do K399(X399, Y399, 20) end`, c.setup, c.stmt)
			run := `
local c
for i = 1, 3 do c = K399(X399, Y399, 20) end
return c, INNER399`
			tiered := runWarmThenForcedOn(t, oracle, warm, run, reentryKernelEntries != 0)
			if n := tiered.GibbousEntries(); reentryKernelEntries != 0 && n != reentryKernelEntries {
				t.Errorf("warm, then force-all entered compiled code %d times, want %d: the kernel was not compiled",
					n, reentryKernelEntries)
			}
		})
	}
}

// TestTiered_CallerEnteredAgainFromItsCalleesHelper: the function that is entered again need
// not be the one whose helper is running. W calls the kernel from compiled code, which on P3
// stays on W's native stack (call_indirect); the kernel's handler then calls W. The kernel has
// not been entered through Run at that point, so nothing but W's own entry says that a call
// is in progress on that stack. With one entry function for every level, only the unary
// minus, the comparisons and the generic for of the kernels above fail when the kernel is
// entered again; here every kernel fails. W and the kernel are locals: P3 does not compile a
// function that calls a global.
func TestTiered_CallerEnteredAgainFromItsCalleesHelper(t *testing.T) {
	oracle := findOracle()
	for _, c := range tieredReentryCases {
		t.Run(c.name, func(t *testing.T) {
			if c.eq && !eqMetamethodRunsCompiled {
				t.Skip("compiled code on this build does not call __eq")
			}
			warm := fmt.Sprintf(`
local mt = {}
local depth = 0
INNER399 = 0
local W
local function inner(...)
  if depth == 0 then
    depth = 1
    INNER399 = INNER399 + W(P399, Q399, 3)
    depth = 0
  end
end
%s
local function K(a, b, n)
  local c = 0
  for i = 1, n do
    %s
  end
  return c
end
W = function(a, b, n)
  local s = 0
  for j = 1, 2 do s = s + K(a, b, n) end
  return s
end
W399 = W
X399, Y399 = setmetatable({v = 1}, mt), setmetatable({v = 2}, mt)
P399, Q399 = setmetatable({v = 1}, mt), setmetatable({v = 2}, mt)
for i = 1, 4 do W399(X399, Y399, 20) end`, c.setup, c.stmt)
			run := `
local c
for i = 1, 3 do c = W399(X399, Y399, 20) end
return c, INNER399`
			tiered := runWarmThenForcedOn(t, oracle, warm, run, reentryCallerEntries != 0)
			if n := tiered.GibbousEntries(); reentryCallerEntries != 0 && n != reentryCallerEntries {
				t.Errorf("warm, then force-all entered compiled code %d times, want %d: W399 or the kernel was not compiled",
					n, reentryCallerEntries)
			}
		})
	}
}
