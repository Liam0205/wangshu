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

// constantOperandCases are the other instructions that take a constant as an RK operand, with
// constants beyond the range of one: each loads its operand to a register instead, and none of
// them writes a register before it has read its operands, so the register the frontend picks
// is free in every case. They show that method calls were the only instruction with an order
// to respect; lua5.1 and wangshu agreed on these before the fix as well.
var constantOperandCases = []struct{ name, src, want string }{
	{"arithmetic", `
local a = 7
return a + 5000.5, 6000.5 - a, a * 7000.5, 8000.5 / a, a % 9000.5, a ^ 1.0625`, "5007.5\t5993.5\t49003.5\t1142.9285714286\t7\t7.9052692703073"},
	{"comparison", `
local a, s = 7, "m"
return a < 5100.5, 5200.5 < a, a <= 5300.5, a == 5400.5, a ~= 5500.5, s < "n9", "a9" < s, s == "m", s ~= "zq"`, "true\tfalse\ttrue\tfalse\ttrue\ttrue\ttrue\ttrue\ttrue"},
	{"fields", `
local o = {}
o.newkey1 = 9100.5
o["newkey2"] = "val2"
o[9200.5] = "val3"
return o.newkey1, o.newkey2, o[9200.5], o.missing77`, "9100.5\tval2\tval3\tnil"},
	{"a_constructor", `
local a = 5
local o = {f1 = "g1", f2 = a, [3300.5] = "g3", ["f4"] = 4400.5, "p1", "p2", a}
return o.f1, o.f2, o[3300.5], o.f4, o[1], o[2], o[3]`, "g1\t5\tg3\t4400.5\tp1\tp2\t5"},
	{"globals", `
GNAME400A = "gv1"
GNAME400B = GNAME400A .. "gv2"
return GNAME400A, GNAME400B, GNAME400C`, "gv1\tgv1gv2\tnil"},
	{"concatenation_and_logic", `
local a = "x"
return a .. "c1" .. 7700.5 .. "c2", a and "and1" or "or1", nil or "or2", false and "and2"`, "xc17700.5c2\tand1\tor2\tfalse"},
	{"a_numeric_for", `
local s = 0
for i = 1.5, 3300.5, 1100.25 do s = s + i end
return s`, "3305.25"},
	{"a_multiple_assignment", `
local o, k = {}, "dyn"
o[k], o.ck1, o.ck2 = "cv1", k, "cv2"
return o.dyn, o.ck1, o.ck2`, "cv1\tdyn\tcv2"},
	{"a_call_with_constant_arguments", `
local function f(...) return select("#", ...), ... end
return f("a1", 2200.5, "a3", nil, true)`, "5\ta1\t2200.5\ta3\tnil\ttrue"},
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
// The cases of constantOperandCases run the same way.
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
		for _, c := range constantOperandCases {
			t.Run(fmt.Sprintf("other/%s/%d", c.name, n), func(t *testing.T) {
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

// TestDiff_GlobalNamesOfInnerFunctions is about a function with 300 inner functions that each
// read a global of their own, followed by a method call, a field access and a string method
// in the function itself. The names of those globals are constants of the inner functions
// only, so the outer function's own constants still fit an RK operand: the messages name the
// method and the field, as lua5.1's do. The string method and the inner functions' reads give
// the same results wherever the names are kept.
func TestDiff_GlobalNamesOfInnerFunctions(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("local fs = {}\n")
	for i := 0; i < 300; i++ {
		fmt.Fprintf(&sb, "fs[#fs + 1] = function() return gq%d end\n", i)
	}
	sb.WriteString("local o = {}\n")
	pad := sb.String()
	oracle := findOracle()
	for _, c := range []struct{ name, body, want string }{
		{"a_string_method", `return ("abc"):upper()`, "true\tABC"},
		{"a_method_that_is_missing", `return o:nomethod()`, "false\tattempt to call method 'nomethod' (a nil value)"},
		{"a_field_that_is_indexed", `return o.nofield.x`, "false\tattempt to index field 'nofield' (a nil value)"},
		{"a_field_that_is_called", `return o.nofield()`, "false\tattempt to call field 'nofield' (a nil value)"},
		{"the_inner_functions_read_their_globals", `gq7, gq299 = "g7", "g299" return fs[8](), fs[300](), fs[1]()`, "true\tg7\tg299\tnil"},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := "local function f() " + pad + c.body + " end\n" +
				`local function strip(ok, e, ...) if ok then return ok, e, ... end return ok, (string.gsub(tostring(e), "^[^:]*:%d+: ", "")) end
return strip(pcall(f))`
			if oracle != "" {
				if got := strings.TrimSuffix(runOracle(t, oracle, wrapForOracle(src)), "\n"); got != c.want {
					t.Errorf("the recorded result is not lua5.1's:\n  recorded: %q\n  lua5.1:   %q", c.want, got)
				}
			}
			if got := strings.TrimSuffix(runWangshu(t, src), "\n"); got != c.want {
				t.Errorf("wangshu:\n  got:  %q\n  want: %q", got, c.want)
			}
		})
	}
}
