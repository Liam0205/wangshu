package compile

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Liam0205/wangshu/internal/bytecode"
)

// TestBooleanLiteralOperandIsTested is about a literal true or false as the left operand of
// and / or (#406). Like any other operand that may decide the result, it is loaded and tested.
// Jumps still pending when the operand begins land on that load: those of the operands before
// it, and those a statement before the expression left for the next instruction (the false
// exit of an if without else, the exit of a loop). The listings are luac 5.1.5's for the same
// sources.
func TestBooleanLiteralOperandIsTested(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"true between or and or", "local a, b = ...\nlocal r = ((a or false) and true) or false\nreturn r\n", []string{
			"VARARG A=0 B=3 C=0",
			"TEST A=0 B=0 C=1",
			"JMP A=0 sBx=3",
			"LOADBOOL A=2 B=0 C=0",
			"TEST A=2 B=0 C=0",
			"JMP A=0 sBx=3",
			"LOADBOOL A=2 B=1 C=0",
			"TEST A=2 B=0 C=1",
			"JMP A=0 sBx=1",
			"LOADBOOL A=2 B=0 C=0",
			"RETURN A=2 B=2 C=0",
			"RETURN A=0 B=1 C=0",
		}},
		{"true at the head of the right operand", "local a, b = ...\nlocal r = (a and b) or (true or b)\nreturn r\n", []string{
			"VARARG A=0 B=3 C=0",
			"TEST A=0 B=0 C=0",
			"JMP A=0 sBx=2",
			"TESTSET A=2 B=1 C=1",
			"JMP A=0 sBx=4",
			"LOADBOOL A=2 B=1 C=0",
			"TEST A=2 B=0 C=1",
			"JMP A=0 sBx=1",
			"MOVE A=2 B=1 C=0",
			"RETURN A=2 B=2 C=0",
			"RETURN A=0 B=1 C=0",
		}},
		{"true after an if statement", "local a = ...\nif a then end\nlocal x = true or 1\nreturn x\n", []string{
			"VARARG A=0 B=2 C=0",
			"TEST A=0 B=0 C=0",
			"JMP A=0 sBx=0",
			"LOADBOOL A=1 B=1 C=0",
			"TEST A=1 B=0 C=1",
			"JMP A=0 sBx=1",
			"LOADK A=1 Bx=0",
			"RETURN A=1 B=2 C=0",
			"RETURN A=0 B=1 C=0",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			main, _ := compileSource(t, tc.src)
			if got := dumpProto(main); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("instructions:\n  got:  %s\n  want: %s", strings.Join(got, "; "), strings.Join(tc.want, "; "))
			}
		})
	}
}

// TestBooleanLiteralConditionIsTested is about a literal false that is the whole condition of
// a repeat, a while or an if (#406). It goes through goIfTrue like the operand of an and, so
// it is loaded and tested too, and the loop of `repeat ... until false` ends in a LOADBOOL, a
// TEST and the JMP back. The listings are luac 5.1.5's for the same sources.
func TestBooleanLiteralConditionIsTested(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"repeat until false", "local n = ...\nlocal i = 0\nrepeat\n  i = i + 1\n  if i > n then break end\nuntil false\nreturn i\n", []string{
			"VARARG A=0 B=2 C=0",
			"LOADK A=1 Bx=0",
			"ADD A=1 B=1 C=257",
			"LT A=0 B=0 C=1",
			"JMP A=0 sBx=1",
			"JMP A=0 sBx=3",
			"LOADBOOL A=2 B=0 C=0",
			"TEST A=2 B=0 C=0",
			"JMP A=0 sBx=-7",
			"RETURN A=1 B=2 C=0",
			"RETURN A=0 B=1 C=0",
		}},
		{"while false", "local n = ...\nwhile false do\n  n = n + 1\nend\nreturn n\n", []string{
			"VARARG A=0 B=2 C=0",
			"LOADBOOL A=1 B=0 C=0",
			"TEST A=1 B=0 C=0",
			"JMP A=0 sBx=2",
			"ADD A=0 B=0 C=256",
			"JMP A=0 sBx=-5",
			"RETURN A=0 B=2 C=0",
			"RETURN A=0 B=1 C=0",
		}},
		{"if false with an elseif", "local a, x = ...\nif false then\n  x = 1\nelseif a then\n  x = 2\nend\nreturn x\n", []string{
			"VARARG A=0 B=3 C=0",
			"LOADBOOL A=2 B=0 C=0",
			"TEST A=2 B=0 C=0",
			"JMP A=0 sBx=2",
			"LOADK A=1 Bx=0",
			"JMP A=0 sBx=3",
			"TEST A=0 B=0 C=0",
			"JMP A=0 sBx=1",
			"LOADK A=1 Bx=1",
			"RETURN A=1 B=2 C=0",
			"RETURN A=0 B=1 C=0",
		}},
		{"repeat until false around a captured local", "local n = ...\nlocal i = 0\nrepeat\n  local j = i\n  n = function() return j end\n  i = i + 1\n  if i > 3 then break end\nuntil false\nreturn i\n", []string{
			"VARARG A=0 B=2 C=0",
			"LOADK A=1 Bx=0",
			"MOVE A=2 B=1 C=0",
			"CLOSURE A=0 Bx=0",
			"MOVE A=0 B=2 C=0",
			"ADD A=1 B=1 C=257",
			"LT A=0 B=258 C=1",
			"JMP A=0 sBx=2",
			"CLOSE A=2 B=0 C=0",
			"JMP A=0 sBx=7",
			"LOADBOOL A=3 B=0 C=0",
			"TEST A=3 B=0 C=0",
			"JMP A=0 sBx=2",
			"CLOSE A=2 B=0 C=0",
			"JMP A=0 sBx=2",
			"CLOSE A=2 B=0 C=0",
			"JMP A=0 sBx=-15",
			"RETURN A=1 B=2 C=0",
			"RETURN A=0 B=1 C=0",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			main, _ := compileSource(t, tc.src)
			if got := dumpProto(main); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("instructions:\n  got:  %s\n  want: %s", strings.Join(got, "; "), strings.Join(tc.want, "; "))
			}
		})
	}
}

// TestSetListBatchWordIsLeftAlone is about the word that follows a SETLIST whose batch number
// does not fit C. It is not an instruction, and with batch 539 its low six bits read as
// TESTSET. Patching a jump looks at the word before the jump for a TESTSET to rewrite. The
// jump of an and / or on a boolean literal follows the test of the literal, so one written
// right after such a constructor leaves the batch word as it is, and so does the jump of a
// statement whose whole condition is the literal false.
func TestSetListBatchWordIsLeftAlone(t *testing.T) {
	const batch = 539
	if bytecode.OpCode(batch&0x3f) != bytecode.TESTSET {
		t.Fatalf("batch %d does not read as TESTSET", batch)
	}
	for _, tail := range []string{
		"local r = false and 1", "local r = true or 1", "local r = false and t", "if false and t then t = nil end",
		"while false do t = nil break end", "if false then t = nil end",
	} {
		t.Run(tail, func(t *testing.T) {
			src := "local t = {" + strings.Repeat("7,", (batch-1)*50+1) + "}\n" + tail + "\n"
			main, _ := compileSource(t, src)
			last := -1
			for pc, ins := range main.Code {
				if bytecode.Op(ins) == bytecode.SETLIST {
					last = pc
				}
			}
			if last < 0 || bytecode.C(main.Code[last]) != 0 {
				t.Fatal("the last SETLIST does not carry its batch number in the next word")
			}
			if got := int(main.Code[last+1]); got != batch {
				t.Errorf("the word after the last SETLIST is %d, want the batch number %d", got, batch)
			}
		})
	}
}
