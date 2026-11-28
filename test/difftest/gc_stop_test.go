package difftest

import (
	"testing"
)

// gcStopProbe reports, for each option that may follow collectgarbage("stop"), whether
// automatic collection is still off afterwards: an object that only a weak-valued table holds
// is still there after 300000 small tables were allocated. lua5.1 has no stopped state. "stop"
// raises the threshold out of reach, and a full collection or a step computes the threshold
// anew, so either one ends the stop, as "restart" does; "setpause", "setstepmul" and "count"
// leave the threshold alone. The allocating loop is in churn354, a function of its own, so
// that a build with a compiled tier can run it compiled.
//
// The differential fuzz does not see collectgarbage (its prelude replaces it with a stub), so
// this probe is what compares the option with lua5.1.
const gcStopProbe = `
local function churn354(keep, n) for i = 1, n do keep[i % 50 + 1] = {i} end end
local function stillStopped(setup)
  collectgarbage("restart") collectgarbage()
  setup()
  local w = setmetatable({}, {__mode = "v"})
  w[1] = {}
  local keep = {}
  churn354(keep, 100) churn354(keep, 100)
  churn354(keep, 300000)
  local alive = w[1] ~= nil
  collectgarbage("restart") collectgarbage()
  return alive
end
return stillStopped(function() collectgarbage("stop") end),
  stillStopped(function() collectgarbage("stop") collectgarbage("collect") end),
  stillStopped(function() collectgarbage("stop") collectgarbage() end),
  stillStopped(function() collectgarbage("stop") collectgarbage("step") end),
  stillStopped(function() collectgarbage("stop") collectgarbage("setpause", 200) end),
  stillStopped(function() collectgarbage("stop") collectgarbage("setstepmul", 200) end),
  stillStopped(function() collectgarbage("stop") collectgarbage("count") end),
  stillStopped(function() collectgarbage("stop") collectgarbage("restart") end)`

// gcStopProbeWant is lua5.1's output for gcStopProbe.
const gcStopProbeWant = "true\tfalse\tfalse\tfalse\ttrue\ttrue\ttrue\tfalse\n"

// TestDiff_GCStopEndedByCollectOrStep compares gcStopProbe with the recorded lua5.1 output and,
// where lua5.1 is installed, the recorded output with lua5.1 itself.
func TestDiff_GCStopEndedByCollectOrStep(t *testing.T) {
	if got := runWangshu(t, gcStopProbe); got != gcStopProbeWant {
		t.Errorf("wangshu:\n  got:  %q\n  want: %q", got, gcStopProbeWant)
	}
	oracle := findOracle()
	if oracle == "" {
		t.Skip("lua5.1 oracle not found on PATH; only wangshu's side was checked")
	}
	if got := runOracle(t, oracle, wrapForOracle(gcStopProbe)); got != gcStopProbeWant {
		t.Errorf("the recorded result is not lua5.1's:\n  recorded: %q\n  lua5.1:   %q", gcStopProbeWant, got)
	}
}
