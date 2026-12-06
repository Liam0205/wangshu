//go:build wangshu_p4 && wangshu_profile

package difftest

import (
	"testing"

	"github.com/Liam0205/wangshu"
)

// TestP4_FunctionSizeCountsWhatALoadBoolPasses is about functions with one call and just
// enough other instructions for the native translator to take them: it wants sixteen
// instructions for every call. Each kernel has a TEST that only LOADBOOLs lead to, a
// comparison whose result goes to a local that is tested next, or a boolean literal in a
// local that is tested. The CFG takes the edges of those LOADBOOLs past the TEST, so the
// TEST, and after a literal the side it never takes, are in no reachable block; the size of
// the function counts them all the same (reachableBlocksByPlainEdges). Each kernel is called
// 400 times under the default thresholds and has to be entered as compiled code from the
// call that makes it hot on; one kernel is an instruction short and is not compiled.
//
// A call in the side a literal never takes is not one of the function's calls: the kernel
// with one there has two CALLs in fewer than thirty-two instructions and is compiled.
//
// The translator wants a RETURN or a TAILCALL in a function, and looks for one the way it
// sizes the function. The last three kernels leave by an error only. The first has its one
// RETURN on the side a literal in a local never takes, bytecode that had the RETURN in a
// reachable block before the CFG knew the outcome of that test, and it is compiled as it was
// then. The second has it behind `until false` and is compiled as well. The third has none
// but the one the compiler appends after its endless loop, which no edge leads to, and stays
// in the interpreter. They are called through a function that is too short to be promoted.
func TestP4_FunctionSizeCountsWhatALoadBoolPasses(t *testing.T) {
	const call = "out = K(i % 3, 1, i)"
	for _, c := range []struct {
		name, kernel, call string
		entries            int64
		promoted           int
	}{
		{"less_than_into_a_local", `
local function K(a, b, c)
  for i = 1, 3 do
    local x = a < b  if x then c = c + 1 end
  end
  local rs = tostring(c)
  return rs
end`, call, 200, 1},
		{"equal_into_a_local", `
local function K(a, b, c)
  for i = 1, 3 do
    local ok = a == b  if ok then c = c + 1 end
  end
  local rs = tostring(c)
  return rs
end`, call, 200, 1},
		{"literal_false_in_a_local_tested_by_if", `
local function K(a, b, c)
  for i = 1, 3 do
    local dbg = false  if dbg then c = c + 100 end  c = c + 1  c = c + a  c = c + b
  end
  local rs = tostring(c)
  return rs
end`, call, 200, 1},
		{"literal_false_in_a_local_tested_by_while", `
local function K(a, b, c)
  for i = 1, 3 do
    local x = false  while x do c = c + 100 end  c = c + a  c = c + b  c = c + 1
  end
  local rs = tostring(c)
  return rs
end`, call, 200, 1},
		{"one_instruction_short", `
local function K(a, b, c)
  for i = 1, 3 do
    local dbg = false  if dbg then c = c + 100 end  c = c + 1  c = c + a
  end
  local rs = tostring(c)
  return rs
end`, call, 0, 0},
		{"a_call_in_the_side_never_taken", `
local function K(a, b, c)
  for i = 1, 3 do
    local dbg = false  if dbg then c = c + tonumber(a) end  c = c + 1  c = c + a  c = c + b
  end
  local rs = tostring(c)
  return rs
end`, call, 200, 1},
		{"the_only_exit_on_the_side_a_literal_never_takes", `
local function K(a, b, c)
  local none
  local dbg = false
  if dbg then return 0 end
  while true do
    c = c + a  c = c + b  c = c + 1  c = c + a  c = c + b  c = c + 1
    if c > 40 then c = c + none end
  end
end
local function D(i) K(i % 3, 1, i) end`, "out = pcall(D, i)", 200, 1},
		{"the_only_exit_behind_until_false", `
local function K(a, b, c)
  local none
  repeat
    c = c + a  c = c + b  c = c + 1  c = c + a  c = c + b  c = c + 1
    if c > 40 then c = c + none end
  until false
end
local function D(i) K(i % 3, 1, i) end`, "out = pcall(D, i)", 200, 1},
		{"no_exit_an_edge_leads_to", `
local function K(a, b, c)
  local none
  while true do
    c = c + a  c = c + b  c = c + 1  c = c + a  c = c + b  c = c + 1
    if c > 40 then c = c + none end
  end
end
local function D(i) K(i % 3, 1, i) end`, "out = pcall(D, i)", 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := c.kernel + `
local out
for i = 1, 400 do ` + c.call + ` end
return out`
			prog, err := wangshu.Compile([]byte(src), "density")
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			interp := newInterpBaselineState()
			want := runAutoOnce(t, prog, interp, "interpreter")
			st := wangshu.NewState(wangshu.Options{})
			if got := runAutoOnce(t, prog, st, "default thresholds"); got != want {
				t.Errorf("default thresholds: %q, the interpreter: %q", got, want)
			}
			// The 200th call makes the kernel hot and still runs in the interpreter.
			if n := st.GibbousEntries(); n != c.entries {
				t.Errorf("400 calls entered compiled code %d times, want %d", n, c.entries)
			}
			if n := st.PromotionCount(); n != c.promoted {
				t.Errorf("%d functions promoted, want %d", n, c.promoted)
			}
		})
	}
}
