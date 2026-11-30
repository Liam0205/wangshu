package compile

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Liam0205/wangshu/internal/bytecode"
)

// TestMethodNameBeyondRKRange pins where a method name goes when its constant index does not fit
// an RK operand (#400). SELF A B C stores the receiver to R(A+1) and only then reads RK(C), so
// the name must not sit in R(A+1): it is loaded to R(A+2), the first register above the pair,
// and that register is free again for the first argument. `luac5.1 -l` has the same LOADK and
// the same operands C on these sources.
//
// The sources start with a table of n distinct numbers, which take the constants 0..n-1; the
// method name is constant n, or n+1 where a string constant comes before it (a receiver that
// is a string, a field name the receiver is read from).
func TestMethodNameBeyondRKRange(t *testing.T) {
	pad := func(n int) string {
		var sb strings.Builder
		sb.WriteString("local pad = {")
		for i := 0; i < n; i++ {
			fmt.Fprintf(&sb, "%d.5,", i)
		}
		sb.WriteString("}\n")
		return sb.String()
	}
	for _, tc := range []struct {
		name     string
		consts   int    // numbers in front
		stmt     string // the statement with the method call, on line 2
		selfA    int    // SELF's A
		nameReg  int    // register the name is loaded to, -1 when it is an RK constant
		callB    int    // B of the CALL that follows
		maxStack int
	}{
		// pad is register 0, o register 1; the call builds in 2, 3, ...
		{"the last index that fits", 255, "local o = {} o:m()", 2, -1, 2, 51},
		{"the first index that does not fit", 256, "local o = {} o:m()", 2, 4, 2, 51},
		{"well beyond", 300, "local o = {} o:m()", 2, 4, 2, 51},
		{"with arguments", 256, "local o = {} o:m(o, o)", 2, 4, 4, 51},
		{"a string receiver", 255, `local s = ("x"):m()`, 1, 3, 2, 51},
		{"the receiver is the result of a call", 256, "local o = {} o.f():m(o)", 2, 4, 3, 51},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := compileSource(t, pad(tc.consts)+tc.stmt)
			var self, load, call bytecode.Instruction
			selfPC := -1
			for pc, ins := range p.Code {
				if bytecode.Op(ins) == bytecode.SELF {
					if selfPC >= 0 {
						t.Fatalf("more than one SELF")
					}
					selfPC, self = pc, ins
					load, call = p.Code[pc-1], p.Code[pc+1]
					for bytecode.Op(call) != bytecode.CALL {
						pc++
						call = p.Code[pc+1]
					}
				}
			}
			if selfPC < 0 {
				t.Fatalf("no SELF in %v", dumpProto(p))
			}
			if a := bytecode.A(self); a != tc.selfA {
				t.Errorf("SELF A = %d, want %d", a, tc.selfA)
			}
			c := bytecode.C(self)
			if tc.nameReg < 0 {
				if !bytecode.IsK(c) || p.StringLits[p.StringLitIdx[bytecode.KIdx(c)]] != "m" {
					t.Errorf("SELF C = %d, want the constant \"m\"", c)
				}
			} else {
				if c != tc.nameReg {
					t.Errorf("SELF C = %d, want register %d: R(%d) is where SELF puts the receiver first", c, tc.nameReg, tc.selfA+1)
				}
				if bytecode.Op(load) != bytecode.LOADK || bytecode.A(load) != tc.nameReg ||
					p.StringLits[p.StringLitIdx[bytecode.Bx(load)]] != "m" {
					t.Errorf("before SELF: %s, want LOADK of \"m\" to register %d", disasm(load), tc.nameReg)
				}
			}
			if a, b := bytecode.A(call), bytecode.B(call); a != tc.selfA || b != tc.callB {
				t.Errorf("CALL A = %d B = %d, want %d and %d", a, b, tc.selfA, tc.callB)
			}
			if int(p.MaxStack) != tc.maxStack {
				t.Errorf("MaxStack = %d, want %d", p.MaxStack, tc.maxStack)
			}
		})
	}
}
