package difftest

import (
	"strings"
	"testing"

	"github.com/Liam0205/wangshu"
)

// weakTableCases pin when a table is weak, each with the output lua5.1 gives: the collector
// reads __mode from the table's metatable at each collection (#367), so the field as it is when
// the collection runs decides, for every table that uses the metatable.
//
// The results do not depend on when collections run: an object that has to be alive at some
// point is held by a local until then.
var weakTableCases = []struct{ name, src, want string }{
	{"mode_set_after_setmetatable", `
local mt = {}
local t = setmetatable({}, mt)
t.a = {}
mt.__mode = "v"
collectgarbage()
return next(t)`, "nil"},
	{"mode_removed_after_setmetatable", `
local mt = {__mode = "v"}
local t = setmetatable({}, mt)
local hold = {}
t.a = hold
mt.__mode = nil
hold = nil
collectgarbage()
return (next(t))`, "a"},
	{"mode_set_by_rawset_after_a_collection", `
local mt = {}
local t = setmetatable({}, mt)
collectgarbage()
rawset(mt, "__mode", "k")
t[{}] = 1
collectgarbage()
return next(t)`, "nil"},
	// From one collection to the next the weak side moves from the values to the keys.
	{"mode_changed_between_collections", `
local mt = {__mode = "v"}
local t = setmetatable({}, mt)
t[1] = {} t[{}] = 2
collectgarbage()
local n1 = 0 for _ in pairs(t) do n1 = n1 + 1 end
mt.__mode = "k"
t[3] = {}
collectgarbage()
local n2 = 0 for _ in pairs(t) do n2 = n2 + 1 end
return n1, t[1], n2, type(t[3])`, "1\tnil\t1\ttable"},
	{"mode_of_a_shared_metatable", `
local mt = {}
local a, b = setmetatable({}, mt), setmetatable({}, mt)
a.x, b.x = {}, {}
mt.__mode = "v"
collectgarbage()
return next(a), next(b)`, "nil\tnil"},
	{"a_table_that_is_its_own_metatable", `
local t = {}
setmetatable(t, t)
t.x = {}
t.__mode = "v"
collectgarbage()
return t.x, t.__mode`, "nil\tv"},
	// Only a string makes a table weak, and in it only the letters k and v. Each call leaves a
	// dead value under a number and a dead key over a number, and counts what is left.
	{"mode_values", `
local function left(mode)
  local w = setmetatable({}, {__mode = mode})
  w[1] = {} w[{}] = 1
  collectgarbage()
  local n = 0
  for _ in pairs(w) do n = n + 1 end
  return n
end
return left("k"), left("v"), left("kv"), left("vk"), left("xkx"), left("x"), left(""), left(5), left(true), left("K"), left({})`,
		"1\t1\t0\t0\t1\t2\t2\t2\t2\t2\t2"},
}

// runWeakCase runs src on a fresh State. stress collects at every safepoint; force asks for
// every function to be promoted at its first call, which changes nothing in the default build.
func runWeakCase(t *testing.T, src string, stress, force bool) string {
	t.Helper()
	prog, err := wangshu.Compile([]byte(src), "weak")
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	st := wangshu.NewState(wangshu.Options{})
	st.SetGCStressMode(stress)
	st.SetForceAllPromote(force)
	results, err := prog.Run(st)
	if err != nil {
		t.Fatalf("run (stress=%v, force=%v): %v", stress, force, err)
	}
	parts := make([]string, len(results))
	for i, r := range results {
		parts[i] = r.Display()
	}
	return strings.Join(parts, "\t")
}

// TestDiff_WeakTables compares each case with the recorded lua5.1 output and, where lua5.1 is
// installed, the recorded output with lua5.1 itself. wangshu runs each case four ways: with the
// collector in its normal mode and collecting at every safepoint, each with and without
// force-all promotion requested.
func TestDiff_WeakTables(t *testing.T) {
	oracle := findOracle()
	for _, c := range weakTableCases {
		t.Run(c.name, func(t *testing.T) {
			if oracle != "" {
				if got := strings.TrimSuffix(runOracle(t, oracle, wrapForOracle(c.src)), "\n"); got != c.want {
					t.Errorf("the recorded result is not lua5.1's:\n  recorded: %q\n  lua5.1:   %q", c.want, got)
				}
			}
			for _, force := range []bool{false, true} {
				for _, stress := range []bool{false, true} {
					if got := runWeakCase(t, c.src, stress, force); got != c.want {
						t.Errorf("wangshu (collecting at every safepoint: %v, force-all: %v):\n  got:  %q\n  want: %q",
							stress, force, got, c.want)
					}
				}
			}
		})
	}
}
