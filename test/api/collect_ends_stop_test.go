package api_test

import (
	"testing"

	wangshu "github.com/Liam0205/wangshu"
)

// collectProbe allocates 300000 small tables while a weak-valued table holds an object nothing
// else refers to, and returns whether the object is gone afterwards: true exactly when a
// collection ran in between. The allocating loop is in the global function churn354, so that a
// build with a compiled tier can run it as compiled code.
const collectProbe = `
function churn354(keep, n) for i = 1, n do keep[i % 50 + 1] = {i} end end
local w = setmetatable({}, {__mode = "v"})
w[1] = {}
local keep = {}
churn354(keep, 100) churn354(keep, 100)
churn354(keep, 300000)
return w[1] == nil`

func runCollectProbe(t *testing.T, st *wangshu.State, src string) string {
	t.Helper()
	prog, err := wangshu.Compile([]byte(src), "probe")
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	res, err := prog.Run(st)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(res) == 0 {
		return ""
	}
	return res[0].Display()
}

// checkCollectEndsAScriptsStop: a script that calls collectgarbage("stop") leaves the State
// without automatic collection, also for the scripts that run on it afterwards. The host's
// Collect ends that, as collectgarbage("collect") does (lua_gc's LUA_GCCOLLECT leaves a normal
// threshold behind).
func checkCollectEndsAScriptsStop(t *testing.T, st *wangshu.State) {
	t.Helper()
	if got := runCollectProbe(t, st, collectProbe); got != "true" {
		t.Fatalf("collected = %s before any stop, want true (the probe does not allocate enough)", got)
	}
	runCollectProbe(t, st, `collectgarbage("stop")`)
	if got := runCollectProbe(t, st, collectProbe); got != "false" {
		t.Fatalf("collected = %s while stopped, want false", got)
	}
	st.Collect()
	if got := runCollectProbe(t, st, collectProbe); got != "true" {
		t.Errorf("collected = %s after the host's Collect, want true", got)
	}
}

func TestCollect_EndsAScriptsStop(t *testing.T) {
	checkCollectEndsAScriptsStop(t, wangshu.NewState(wangshu.Options{}))
}
