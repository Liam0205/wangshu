//go:build wangshu_p4 && wangshu_profile

package crescent

import (
	"fmt"
	"testing"

	jit "github.com/Liam0205/wangshu/internal/gibbous/jit"
	"github.com/Liam0205/wangshu/internal/value"
)

// TestInlineFrameWritesInsideTheCallInfoSegment: the SELF spec template with frame inlining
// writes a CallInfo at CI[ciDepth] from compiled code, which has no capacity check of its own
// (issue #384). The slot has to exist whatever the depth caller runs at, so enterLuaFrame keeps
// one frame of headroom above the top frame.
//
// DEEP recurses n levels in Lua, one frame each, and calls caller at the bottom; n goes up by
// one, so caller runs at every depth across the first two sizes of the segment. The method is a
// host function: a host call pushes no frame, so inside it the frame depth is the index the
// segment has just written.
func TestInlineFrameWritesInsideTheCallInfoSegment(t *testing.T) {
	const src = `local o = { m = function(self, a) end }
local function caller(t) t:m(7) end
O = o
function DEEP(n) if n > 0 then DEEP(n - 1) else caller(O) end end
for i = 1, 50 do caller(o) end`
	st, mainCl := loadFnP4(t, src)
	calls, outside := 0, ""
	id := st.RegisterHostFn(func(st *State, _ []value.Value) ([]value.Value, *LuaError) {
		calls++
		if th := st.mainTh; th.ciDepth >= th.ciCap && outside == "" {
			outside = fmt.Sprintf("the segment wrote frame %d of a CallInfo segment with %d frames", th.ciDepth, th.ciCap)
		}
		return nil, nil
	})
	st.SetGlobal("HOSTM", value.MakeGC(value.TagFunction, st.MakeHostClosure(id)))
	// The spec template needs the SELF inline cache filled when caller is compiled: run once in
	// the interpreter, then again with force-all.
	if _, err := st.Call(value.GCRefOf(mainCl), nil, 0); err != nil {
		t.Fatalf("warm-up run: %v", err)
	}
	st.bridge.SetForceAllPromote(true)
	runChunk(t, st, `DEEP(0)`)
	runChunk(t, st, `O.m = HOSTM`)

	th := st.mainTh
	if th.ciCap != initialCISlots {
		t.Fatalf("the CallInfo segment has %d frames before the sweep, want the initial %d", th.ciCap, initialCISlots)
	}
	const deepest = 2*initialCISlots + 10
	for n := 0; n <= deepest; n++ {
		inline, before := jit.SpecFrameInlineRunHits(), calls
		runChunk(t, st, fmt.Sprintf(`DEEP(%d)`, n))
		if jit.SpecFrameInlineRunHits() == inline {
			t.Fatalf("DEEP(%d): the call did not go through the frame-inline request", n)
		}
		if calls != before+1 {
			t.Fatalf("DEEP(%d): the host method ran %d times, want 1", n, calls-before)
		}
		if outside != "" {
			t.Fatalf("DEEP(%d): %s", n, outside)
		}
	}
	if th.ciCap <= 2*initialCISlots {
		t.Errorf("the CallInfo segment has %d frames after the sweep: it did not grow twice, so the sweep did not cross both sizes", th.ciCap)
	}
}
