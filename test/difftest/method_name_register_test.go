package difftest

import (
	"fmt"
	"strings"
	"testing"
)

// methodNameRegisterCases are method calls whose method name is a constant with an index that
// does not fit an RK operand (#400). The frontend then loads the name to a register, and SELF
// reads it from there after it has stored the receiver next to the method's register; the name
// must sit above that pair.
//
// Every script starts with a table of n distinct numbers, which take the first n constants of
// the function the call is in, so the constants the case itself uses come after them. want is
// lua5.1's output; it is also what the test compares with where no lua5.1 is installed.
var methodNameRegisterCases = []struct{ name, src, want string }{
	{"a_string_receiver", `return ("abc"):upper()`, "ABC"},
	{"a_table_receiver_with_arguments", `
local o = {get = function(self, a, b) return self == nil, a + b end}
return o:get(40, 2)`, "false\t42"},
	{"a_chain_of_calls", `return ("Hello"):lower():upper():len()`, "5"},
	{"a_call_among_the_arguments", `
local s = "xyz"
return s:rep(("ab"):len())`, "xyzxyz"},
	{"inside_an_expression", `
local s = "xyz"
return 5000.5 + s:len() * 7000.25`, "26001.25"},
	{"several_results", `
local s = "abc"
local a, b, c = s:byte(1, 3)
local x, y = s:upper(), s:len()
return a, b, c, x, y`, "97\t98\t99\tABC\t3"},
	{"a_statement", `
local log = {}
local o = {push = function(self, v) log[#log + 1] = v end}
o:push("s1")
o:push("s2")
return log[1], log[2]`, "s1\ts2"},
	{"the_receiver_is_the_result_of_a_call", `
local function mk() return {zq = function(self, a) return a end} end
return mk():zq("r1")`, "r1"},
	{"the_receiver_is_a_field", `
local o = {}
o.inner = {zw = function(self, a) return self == o.inner, a end}
return o.inner:zw("r2")`, "true\tr2"},
	{"the_receiver_is_a_global", `
G400 = {v = 3, get = function(self, d) return self.v + d end}
return G400:get(4)`, "7"},
	{"a_tail_call_with_varargs", `
local o = {cat = function(self, ...) return select("#", ...), ... end}
local function f(...) return o:cat(...) end
return o:cat(f("a", "b"))`, "3\t2\ta\tb"},
	{"the_method_comes_from_an_index_handler", `
local o = setmetatable({}, {__index = function(t, k) return function(self, a) return k .. a end end})
return o:made("up")`, "madeup"},
}

// methodNameRegisterErrorCases raise inside the function that has the many constants; the
// message is returned without its position. A missing method is reported as method '?' once
// its name is in a register (lua5.1 does the same: kname only names constants) and by its name
// while the name is still an RK constant, which is wantFits.
var methodNameRegisterErrorCases = []struct{ name, body, want, wantFits string }{
	{"a_method_that_is_missing", `local o = {} return o:nomethod()`,
		"attempt to call method '?' (a nil value)", "attempt to call method 'nomethod' (a nil value)"},
	{"a_receiver_that_is_nil", `local n return n:nomethod()`,
		"attempt to index local 'n' (a nil value)", ""},
	{"a_method_that_raises", `local o = {boom = function(self) error("boom " .. type(self), 0) end} return o:boom()`,
		"boom table", ""},
}

// numberPad is a table constructor with n distinct numbers.
func numberPad(n int) string {
	var sb strings.Builder
	sb.WriteString("local pad = {")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&sb, "%d.5,", 1000+i)
	}
	sb.WriteString("} ")
	return sb.String()
}

// TestDiff_MethodNameBeyondRKRange runs each case behind 200, 255, 256 and 300 numbers. With
// 200 every constant of the case still fits an RK operand; with 256 and 300 none does; 255
// leaves room for exactly one, so the first constant a case uses fits and the next does not.
func TestDiff_MethodNameBeyondRKRange(t *testing.T) {
	oracle := findOracle()
	check := func(t *testing.T, src, want string) {
		t.Helper()
		if oracle != "" {
			if got := strings.TrimSuffix(runOracle(t, oracle, wrapForOracle(src)), "\n"); got != want {
				t.Errorf("the recorded result is not lua5.1's:\n  recorded: %q\n  lua5.1:   %q", want, got)
			}
		}
		if got := strings.TrimSuffix(runWangshu(t, src), "\n"); got != want {
			t.Errorf("wangshu:\n  got:  %q\n  want: %q", got, want)
		}
	}
	for _, n := range []int{200, 255, 256, 300} {
		for _, c := range methodNameRegisterCases {
			t.Run(fmt.Sprintf("%s/%d", c.name, n), func(t *testing.T) {
				check(t, numberPad(n)+c.src, c.want)
			})
		}
		for _, c := range methodNameRegisterErrorCases {
			t.Run(fmt.Sprintf("raise/%s/%d", c.name, n), func(t *testing.T) {
				want := c.want
				// The method name is the first constant these bodies use.
				if n <= 255 && c.wantFits != "" {
					want = c.wantFits
				}
				src := "local function f() " + numberPad(n) + c.body + " end\n" +
					`local ok, e = pcall(f) return ok, (string.gsub(tostring(e), "^[^:]*:%d+: ", ""))`
				check(t, src, "false\t"+want)
			})
		}
	}
}
