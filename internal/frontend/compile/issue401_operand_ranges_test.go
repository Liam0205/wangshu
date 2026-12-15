package compile

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Liam0205/wangshu/internal/bytecode"
	"github.com/Liam0205/wangshu/internal/frontend/lex"
	"github.com/Liam0205/wangshu/internal/frontend/parse"
)

// compileOrMessage compiles src and returns the main function, or the message of the compile
// error without its position. A panic that is not a compile error fails the test.
func compileOrMessage(t *testing.T, src string) (main *bytecode.Proto, msg string) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Compile panicked: %v", r)
		}
	}()
	block, err := parse.Parse(lex.New([]byte(src), "test"), "test")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	mainID, protos, err := Compile(block, "test")
	if err != nil {
		ce, ok := err.(*CompileError)
		if !ok {
			t.Fatalf("Compile returned %T: %v", err, err)
		}
		return nil, ce.Msg
	}
	return protos[mainID], ""
}

// TestNumericForBodyAtTheJumpLimit is about the two jumps of a numeric for (#401). With a body of
// n instructions FORPREP jumps n forward and FORLOOP n+1 back, and an sBx holds -131071..131071:
// a body of 131070 is the longest that fits. Each "x = 1" on a local is one LOADK.
func TestNumericForBodyAtTheJumpLimit(t *testing.T) {
	for _, tc := range []struct {
		body int
		fits bool
	}{{131070, true}, {131071, false}, {131072, false}} {
		t.Run(fmt.Sprint(tc.body), func(t *testing.T) {
			src := "local x\nfor i = 1, 3 do\n" + strings.Repeat("x = 1\n", tc.body) + "end\n"
			p, msg := compileOrMessage(t, src)
			if !tc.fits {
				if msg != "control structure too long" {
					t.Fatalf("message %q, want \"control structure too long\"", msg)
				}
				return
			}
			if msg != "" {
				t.Fatalf("compile error %q", msg)
			}
			var prep, loop int
			for pc, ins := range p.Code {
				switch bytecode.Op(ins) {
				case bytecode.FORPREP:
					prep = pc
				case bytecode.FORLOOP:
					loop = pc
				}
			}
			if got := loop - prep - 1; got != tc.body {
				t.Fatalf("%d instructions between FORPREP and FORLOOP, want %d", got, tc.body)
			}
			if got := bytecode.SBx(p.Code[prep]); got != tc.body {
				t.Errorf("FORPREP sBx = %d, want %d", got, tc.body)
			}
			if got := bytecode.SBx(p.Code[loop]); got != -(tc.body + 1) {
				t.Errorf("FORLOOP sBx = %d, want %d", got, -(tc.body + 1))
			}
		})
	}
}

// TestJumpListMembersTooFarApart is about the links of a jump list (#402). Pending jumps to one
// target are chained through their own sBx fields, each holding the offset to the next member,
// so two members more than 131071 instructions apart cannot be linked and the function is too
// long, as it is for luaK_concat. The link is refused where it would be written, whatever the
// list goes on to: more members, a patch to a target near its first member, or one far from it.
func TestJumpListMembersTooFarApart(t *testing.T) {
	far := strings.Repeat("x = 1\n", 131080)
	for _, tc := range []struct{ name, src string }{
		{"two breaks of a while",
			"local x, y\nwhile true do\nif y then break end\n" + far + "break\nend\n"},
		{"three breaks of a while",
			"local x, y\nwhile true do\nif y then break end\n" + far + "if y then break end\nbreak\nend\n"},
		{"three breaks of a repeat",
			"local x, y\nrepeat\nif y then break end\n" + far + "if y then break end\nbreak\nuntil true\n"},
		{"three breaks of a numeric for",
			"local x, y\nfor i = 1, 2 do\nif y then break end\n" + far + "if y then break end\nbreak\nend\n"},
		{"three breaks after other code",
			"local x, y, z\n" + strings.Repeat("z = 5\n", 140000) +
				"while true do\nif y then break end\n" + far + "if y then break end\nbreak\nend\n"},
		{"an if statement before a break",
			"local x, c\nwhile true do\nif c then\n" + far + "end\nbreak\nend\n"},
		{"branches of an if statement",
			"local x, a, b, c\nif a then x = 0 elseif b then\n" + far + "elseif c then x = 3 else x = 4 end\n"},
		{"two operands of or",
			"local a, x\nlocal r = a or {" + strings.Repeat("x,", 131080) + "}\n"},
		{"three operands of or",
			"local a, b, x\nlocal r = a or {" + strings.Repeat("x,", 131080) + "} or b\n"},
		{"three operands of and",
			"local a, b, x\nlocal r = a and {" + strings.Repeat("x,", 131080) + "} and b\n"},
		{"three operands of and in a condition",
			"local a, c, x\nif a and {" + strings.Repeat("x,", 131080) + "} and c then x = 1 end\n"},
		{"an if statement before the break of a repeat",
			"local x, c\nrepeat\nif c then\n" + far + "end\nbreak\nuntil true\n"},
		{"an if statement at the end of an else branch",
			"local x, a, b\nif a then x = 1 else\n" + far + "if b then x = 2 end\nend\n"},
		{"and with an operand in parentheses",
			"local a, b, x\nlocal r = a and ({" + strings.Repeat("x,", 131080) + "} and b)\n"},
		{"or with an operand in parentheses",
			"local a, b, x\nlocal r = a or ({" + strings.Repeat("x,", 131080) + "} or b)\n"},
		{"or with a comparison",
			"local a, b, x\nlocal r = a or {" + strings.Repeat("x,", 131080) + "} == b\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, msg := compileOrMessage(t, tc.src); msg != "control structure too long" {
				t.Fatalf("message %q, want \"control structure too long\"", msg)
			}
		})
	}
	// The same shapes compile when the members are close enough.
	near := strings.Repeat("x = 1\n", 1000)
	for _, tc := range []struct{ name, src string }{
		{"three breaks of a while, near",
			"local x, y\nwhile true do\nif y then break end\n" + near + "if y then break end\nbreak\nend\n"},
		{"three operands of or, near",
			"local a, b, x\nlocal r = a or {" + strings.Repeat("x,", 1000) + "} or b\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, msg := compileOrMessage(t, tc.src); msg != "" {
				t.Fatalf("compile error %q", msg)
			}
		})
	}
}

// TestIfWithoutElseAtTheJumpLimit is about the list an if statement without an else patches to
// its end: the escapes of the clauses and, behind them, the false exits of the last condition
// (ifstat's luaK_concat(&escapelist, flist)). Which member is linked to which decides how long
// a clause may be before a link does not fit, so each source is taken at the largest size luac
// compiles and at one more.
func TestIfWithoutElseAtTheJumpLimit(t *testing.T) {
	ones := func(n int) string { return strings.Repeat("x = 1\n", n) }
	for _, tc := range []struct {
		name string
		gen  func(n int) string
		last int
	}{
		{"an empty last clause", func(n int) string {
			return "local x, a, b, c\nif a then x = 5 elseif b then\n" + ones(n) + "elseif c then end\n"
		}, 131066},
		{"two long clauses", func(n int) string {
			return "local x, a, b, c, d\nif a then x = 5 elseif b then\n" + ones(65000) +
				"elseif c then\n" + ones(n-65000) + "elseif d then end\n"
		}, 131063},
		{"a last clause that ends in an if statement", func(n int) string {
			return "local x, a, b, c, d\nif a then x = 5 elseif b then\n" + ones(n) +
				"elseif c then if d then end end\n"
		}, 131063},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, msg := compileOrMessage(t, tc.gen(tc.last)); msg != "" {
				t.Errorf("%d: compile error %q", tc.last, msg)
			}
			if _, msg := compileOrMessage(t, tc.gen(tc.last+1)); msg != "control structure too long" {
				t.Errorf("%d: message %q, want \"control structure too long\"", tc.last+1, msg)
			}
		})
	}
}

// TestFunctionLiteralAndConstantCounts is about the two tables an instruction indexes with Bx
// (#403): the functions a CLOSURE names and the constants. Each holds 262143 entries, the
// limit luaM_growvector is given for both, and one more is "constant table overflow".
func TestFunctionLiteralAndConstantCounts(t *testing.T) {
	literals := func(n int) string {
		return "local f\n" + strings.Repeat("f = function() end\n", n)
	}
	constants := func(n int) string {
		var sb strings.Builder
		sb.WriteString("local a\n")
		for i := 0; i < n; i++ {
			fmt.Fprintf(&sb, "a = %d.5\n", i)
		}
		return sb.String()
	}
	t.Run("262143 function literals", func(t *testing.T) {
		p, msg := compileOrMessage(t, literals(262143))
		if msg != "" {
			t.Fatalf("compile error %q", msg)
		}
		if len(p.Protos) != 262143 {
			t.Fatalf("%d nested functions, want 262143", len(p.Protos))
		}
		last := -1
		for _, ins := range p.Code {
			if bytecode.Op(ins) == bytecode.CLOSURE {
				last = bytecode.Bx(ins)
			}
		}
		if last != 262142 {
			t.Errorf("the last CLOSURE names function %d, want 262142", last)
		}
	})
	t.Run("262144 function literals", func(t *testing.T) {
		if _, msg := compileOrMessage(t, literals(262144)); msg != "constant table overflow" {
			t.Fatalf("message %q, want \"constant table overflow\"", msg)
		}
	})
	t.Run("262143 constants", func(t *testing.T) {
		p, msg := compileOrMessage(t, constants(262143))
		if msg != "" {
			t.Fatalf("compile error %q", msg)
		}
		if len(p.Consts) != 262143 {
			t.Fatalf("%d constants, want 262143", len(p.Consts))
		}
	})
	t.Run("262144 constants", func(t *testing.T) {
		if _, msg := compileOrMessage(t, constants(262144)); msg != "constant table overflow" {
			t.Fatalf("message %q, want \"constant table overflow\"", msg)
		}
	})
}

// TestGlobalNameIsAConstantOfTheFunctionThatUsesIt pins which constant table a global's name
// goes to: the one of the function the name is written in, as in lua5.1 (singlevar), and not
// the ones of the functions around it. The enclosing functions keep their constant indices
// for their own constants, so a function's 256th constant is counted from what it uses itself
// (#400), and so is the limit on the number of constants (#403).
func TestGlobalNameIsAConstantOfTheFunctionThatUsesIt(t *testing.T) {
	t.Run("the enclosing functions do not get the name", func(t *testing.T) {
		main, protos := compileSource(t, `
local function outer()
  local function inner() return gname1 + gname2 end
  return inner
end
local o = {}
`)
		if len(main.Consts) != 0 {
			t.Errorf("the main chunk has %d constants %q, want none", len(main.Consts), main.StringLits)
		}
		var withNames int
		for _, p := range protos {
			switch len(p.Consts) {
			case 0:
			case 2:
				withNames++
				if p.StringLits[0] != "gname1" || p.StringLits[1] != "gname2" {
					t.Errorf("constants %q, want [gname1 gname2]", p.StringLits)
				}
			default:
				t.Errorf("a function with %d constants %q", len(p.Consts), p.StringLits)
			}
		}
		if len(protos) != 3 || withNames != 1 {
			t.Errorf("%d functions, %d of them with the two names; want 3 and 1", len(protos), withNames)
		}
	})
	t.Run("a name an upvalue is found under is no constant", func(t *testing.T) {
		main, protos := compileSource(t, `
local up = 1
local function outer()
  return function() return up end
end
`)
		for _, p := range protos {
			if p != main && len(p.Consts) != 0 {
				t.Errorf("a function with %d constants %q, want none", len(p.Consts), p.StringLits)
			}
		}
		if len(main.Consts) != 1 || main.IsStringConst(0) {
			t.Errorf("the main chunk has %d constants %q, want the number 1 only", len(main.Consts), main.StringLits)
		}
	})
	t.Run("the constant limit counts a function's own constants", func(t *testing.T) {
		var sb strings.Builder
		sb.WriteString("local a\n")
		for i := 0; i < 262143; i++ {
			fmt.Fprintf(&sb, "a = %d.5\n", i)
		}
		sb.WriteString("local function f() return someglobal end\n")
		p, msg := compileOrMessage(t, sb.String())
		if msg != "" {
			t.Fatalf("compile error %q", msg)
		}
		if len(p.Consts) != 262143 {
			t.Fatalf("%d constants, want 262143", len(p.Consts))
		}
	})
}
