//go:build wangshu_p4 && wangshu_profile

package crescent

import (
	"strings"
	"testing"

	jit "github.com/Liam0205/wangshu/internal/gibbous/jit"
	"github.com/Liam0205/wangshu/internal/value"
)

// TestInlineFrameCalleeThatIsNotALuaFunction drives ExecuteCalleeFromInlineFrame with methods
// that are not Lua functions (issue #381). caller is compiled through the SELF spec template
// with frame inlining: its segment fetches the method, writes a frame for it and asks the host
// to run the callee, without looking at what the method is. The host has to make the call the
// way the interpreter does: call a host function, go through __call, or raise the
// interpreter's error.
//
// The test looks at what test/difftest's TestTiered_MethodCalleeKinds cannot see: that every
// call went through the frame-inline request, and what became of the frame depth, which the
// segment incremented in its mirror word before asking. After a call that succeeds the depth is
// what it was. After one that raises, the frames stay until the next run resets them, so the
// test only requires the Go-side depth and the mirror word to agree.
//
// This package's State has no standard library, so a metatable is attached from Go: a case
// that defines the globals CT and MT gets MT set as CT's metatable.
func TestInlineFrameCalleeThatIsNotALuaFunction(t *testing.T) {
	const src = `local o = { m = function(self, a) N = N + 1 end }
local function caller(t) t:m(7) end
N = 0
O = o
CALLER = caller
for i = 1, 50 do caller(o) end`
	cases := []struct {
		name, install string
		// wantErr is a substring of the error the call must raise, or "" when it succeeds.
		wantErr string
		// hostCalls and luaCalls are how often each call reaches the host function and adds to N.
		hostCalls, luaCalls int
	}{
		{"host function", `O.m = HOSTM`, "", 1, 0},
		{"host function that raises", `O.m = HOSTERR`, "raised by the host method", 0, 0},
		{"table with __call", `CT, MT = {}, {__call = function(self, recv, a) N = N + 1 end} O.m = CT`, "", 0, 1},
		{"table with a host __call", `CT, MT = {}, {__call = HOSTM} O.m = CT`, "", 1, 0},
		{"number", `O.m = 0.1`, "attempt to call method 'm' (a number value)", 0, 0},
		{"string", `O.m = "text"`, "attempt to call method 'm' (a string value)", 0, 0},
		{"table without __call", `O.m = {}`, "attempt to call method 'm' (a table value)", 0, 0},
		{"another Lua function", `O.m = function(self, a) N = N + 1 end`, "", 0, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st, mainCl := loadFnP4(t, src)
			hostCalls := 0
			var hostArgs []value.Value
			id := st.RegisterHostFn(func(_ *State, args []value.Value) ([]value.Value, *LuaError) {
				hostCalls++
				hostArgs = append(hostArgs[:0], args...)
				return nil, nil
			})
			st.SetGlobal("HOSTM", value.MakeGC(value.TagFunction, st.MakeHostClosure(id)))
			errID := st.RegisterHostFn(func(*State, []value.Value) ([]value.Value, *LuaError) {
				return nil, errf("raised by the host method")
			})
			st.SetGlobal("HOSTERR", value.MakeGC(value.TagFunction, st.MakeHostClosure(errID)))
			// The spec template needs the SELF inline cache filled when caller is compiled: run once
			// in the interpreter, then again with force-all.
			if _, err := st.Call(value.GCRefOf(mainCl), nil, 0); err != nil {
				t.Fatalf("warm-up run: %v", err)
			}
			st.bridge.SetForceAllPromote(true)
			spec := jit.SpecSelfCallSpecHits()
			runChunk(t, st, `CALLER(O)`)
			if jit.SpecSelfCallSpecHits() == spec {
				t.Fatalf("caller was not compiled through the SELF spec template")
			}
			runChunk(t, st, c.install+"\nN = 0")
			global := func(name string) value.Value {
				v, _ := st.tableGet(st.globals, st.makeStringValue(name))
				return v
			}
			if ct, mt := global("CT"), global("MT"); value.Tag(ct) == value.TagTable && value.Tag(mt) == value.TagTable {
				st.SetMeta(value.GCRefOf(ct), value.GCRefOf(mt))
			}
			hostCalls = 0

			th := st.mainTh
			depth := th.ciDepth
			for i := 1; i <= 3; i++ {
				inline := jit.SpecFrameInlineRunHits()
				err := tryChunk(t, st, `CALLER(O)`)
				if jit.SpecFrameInlineRunHits() == inline {
					t.Fatalf("call %d did not go through the frame-inline request", i)
				}
				switch {
				case c.wantErr == "" && err != nil:
					t.Fatalf("call %d raised: %v", i, err)
				case c.wantErr != "" && err == nil:
					t.Fatalf("call %d did not raise, want an error with %q", i, c.wantErr)
				case c.wantErr != "" && !strings.Contains(err.Error(), c.wantErr):
					t.Fatalf("call %d raised %q, want an error with %q", i, strings.SplitN(err.Error(), "\n", 2)[0], c.wantErr)
				}
				if err == nil && th.ciDepth != depth {
					t.Fatalf("call %d left the frame depth at %d, it was %d", i, th.ciDepth, depth)
				}
				if word := int(uint32(st.arena.WordAt(th.ciDepthWordRef))); word != th.ciDepth {
					t.Fatalf("after call %d the frame depth is %d and its mirror word says %d", i, th.ciDepth, word)
				}
				if hostCalls != i*c.hostCalls {
					t.Errorf("after call %d the host function has run %d times, want %d", i, hostCalls, i*c.hostCalls)
				}
				if n := global("N"); !value.IsNumber(n) || int(value.AsNumber(n)) != i*c.luaCalls {
					t.Errorf("after call %d N is %s, want %d", i, debugVal(st, n), i*c.luaCalls)
				}
			}
			if c.hostCalls > 0 {
				// The arguments of a call: the receiver and 7, after the callable table when there is one.
				if len(hostArgs) < 2 {
					t.Fatalf("the host function got %d arguments, want the receiver and 7", len(hostArgs))
				}
				last := hostArgs[len(hostArgs)-1]
				if !value.IsNumber(last) || value.AsNumber(last) != 7 {
					t.Errorf("the host function's last argument is %s, want 7", debugVal(st, last))
				}
				if recv := hostArgs[len(hostArgs)-2]; recv != global("O") {
					t.Errorf("the host function's receiver is %s, want the table O", debugVal(st, recv))
				}
			}
		})
	}
}
