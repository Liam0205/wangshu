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
// long, as it is for luaK_concat. A list of just those two members is turned away when it is
// patched; a list that gets a third member is walked to its end first, across the link that
// does not fit.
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
