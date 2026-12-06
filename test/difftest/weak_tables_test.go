package difftest

import (
	"strings"
	"testing"

	"github.com/Liam0205/wangshu"
)

// weakTableCases pin four things about weak tables, each with the output lua5.1 gives.
//
// A weak table never loses a string (#348): lua5.1's iscleared marks a string it finds on the
// weak side and keeps the entry. The strings are built at run time, because a literal is a
// constant of the chunk and stays alive anyway.
//
// Whether a table is weak is read from its metatable's __mode at each collection (#367), so the
// field as it is when the collection runs decides, for every table that uses the metatable.
//
// A weak-key table marks its values unconditionally, as lua5.1's traversetable does.
//
// The library tables stay when a weak table is the only thing a script still refers to them
// through, the global table included: lua5.1 holds them in its registry (the last two cases).
//
// The results do not depend on when collections run: an object that has to be alive at some
// point is held by a local until then.
var weakTableCases = []struct{ name, src, want string }{
	{"strings_stay_as_weak_values_and_weak_keys", `
local n = 3
local wv = setmetatable({}, {__mode = "v"}) wv[1] = "str" .. n wv.x = "y" .. n wv.t = {}
local wk = setmetatable({}, {__mode = "k"}) wk["key" .. n] = 1 wk[{}] = 2
collectgarbage() collectgarbage()
local ks = {} for k in pairs(wk) do ks[#ks + 1] = tostring(k) end
return wv[1], wv.x, wv.t, table.concat(ks, " ")`, "str3\ty3\tnil\tkey3"},
	// With both sides weak, an entry goes when its key or its value is an object that died, and
	// stays when both are strings or numbers.
	{"strings_stay_with_weak_keys_and_values", `
local n = 3
local w = setmetatable({}, {__mode = "kv"})
w["k" .. n] = "v" .. n
w[1] = "s" .. n
w[{}] = "x" .. n
w["o" .. n] = {}
collectgarbage() collectgarbage()
local count = 0
for _ in pairs(w) do count = count + 1 end
return count, w.k3, w[1], w.o3`, "2\tv3\ts3\tnil"},
	// A weak-valued cache of computed strings keeps what was put into it.
	{"a_cache_of_computed_strings_survives_collections", `
local cache = setmetatable({}, {__mode = "v"})
for i = 1, 200 do cache[i] = ("text"):rep(3) .. i end
for i = 1, 200 do cache["key" .. i] = ("text"):rep(2) .. i end
collectgarbage() collectgarbage()
local n = 0
for i = 1, 200 do
  if cache[i] == "texttexttext" .. i then n = n + 1 end
  if cache["key" .. i] == "texttext" .. i then n = n + 1 end
end
return n`, "400"},
	// The entry the traversal stands on is cleared because its value died; its key is a string,
	// and the traversal continues from it.
	{"traversal_continues_from_the_string_key_of_a_cleared_entry", `
local w = setmetatable({}, {__mode = "kv"})
local keep = {}
for i = 1, 5 do keep[i] = {} w["key" .. i] = keep[i] end
local n = 0
for k, v in pairs(w) do v = nil keep = nil collectgarbage() n = n + 1 end
return n, next(w)`, "1\tnil"},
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
	// A weak-key table marks its values whether or not their keys are alive (5.1 has no
	// ephemerons), so a value that refers to its own key keeps the entry, two weak-key tables
	// that hold each other's keys as values keep each other's entries, and a chain of entries
	// in which every value is the next key stays whole while its head is held.
	{"weak_keys_reached_through_the_values", `
local function count(t) local n = 0 for _ in pairs(t) do n = n + 1 end return n end
local own = setmetatable({}, {__mode = "k"})
for i = 1, 100 do local k = {} own[k] = {k} end
local plain = setmetatable({}, {__mode = "k"})
for i = 1, 100 do local k = {} plain[k] = {i} end
local a = setmetatable({}, {__mode = "k"})
local b = setmetatable({}, {__mode = "k"})
for i = 1, 100 do local k1, k2 = {}, {} a[k1] = k2 b[k2] = k1 end
local chain = setmetatable({}, {__mode = "k"})
local head = {}
local prev = head
for i = 1, 100 do local k = {} chain[prev] = k prev = k end
prev = nil
collectgarbage() collectgarbage()
return count(own), count(plain), count(a), count(b), count(chain), head ~= nil`,
		"100\t0\t100\t100\t100\ttrue"},
	// The global table with weak values: the library tables stay, lua5.1 holds them in its
	// registry as well. SCRATCH is held by the global table only and goes, which shows that the
	// mode took effect. The functions of the global table are saved and put back, because the
	// harness that prints the results for lua5.1 looks its functions up after the chunk returns.
	{"library_tables_outlive_a_weak_global_table", `
local saved = {}
for k, v in pairs(_G) do if type(v) == "function" then saved[k] = v end end
local type, pairs, rawget, setmetatable, collectgarbage = type, pairs, rawget, setmetatable, collectgarbage
local names = {"string", "table", "math", "os", "io", "coroutine", "debug"}
local function probe(weaken)
  SCRATCH = {}
  weaken()
  collectgarbage() collectgarbage()
  local out = ""
  for i = 1, #names do out = out .. names[i] .. "=" .. type(rawget(_G, names[i])) .. " " end
  out = out .. "SCRATCH=" .. type(SCRATCH) .. " floor=" .. type(math and math.floor) .. " stdout=" .. type(io and io.stdout)
  setmetatable(_G, nil)
  for k, v in pairs(saved) do _G[k] = v end
  return out
end
local a = probe(function() setmetatable(_G, {__mode = "v"}) end)
local b = probe(function() local mt = {} setmetatable(_G, mt) mt.__mode = "v" end)
return a, b, a == b`,
		"string=table table=table math=table os=table io=table coroutine=table debug=table SCRATCH=nil floor=function stdout=userdata\t" +
			"string=table table=table math=table os=table io=table coroutine=table debug=table SCRATCH=nil floor=function stdout=userdata\ttrue"},
	// A library table whose global name is set to nil, with a weak-value table as the only
	// reference a script has to it: it stays, lua5.1 holds it in its registry. w.scratch is a
	// table nothing else holds and goes, which shows that w is weak. The names are put back
	// from w, because the harness that prints the results for lua5.1 uses the table library
	// after the chunk returns.
	{"library_tables_outlive_their_global_names", `
local names = {"string", "table", "math", "os", "io", "coroutine", "debug"}
local w = setmetatable({}, {__mode = "v"})
w.scratch = {}
local floor = math.floor
for i = 1, #names do w[names[i]] = _G[names[i]] _G[names[i]] = nil end
collectgarbage() collectgarbage()
local out = ""
for i = 1, #names do out = out .. names[i] .. "=" .. type(w[names[i]]) .. " " end
out = out .. "scratch=" .. type(w.scratch) .. " floor=" .. tostring(w.math ~= nil and w.math.floor == floor)
for i = 1, #names do _G[names[i]] = w[names[i]] end
return out`,
		"string=table table=table math=table os=table io=table coroutine=table debug=table scratch=nil floor=true"},
}

// runWeakCase runs src on a fresh State. stress collects at every safepoint.
func runWeakCase(t *testing.T, src string, stress bool) string {
	t.Helper()
	prog, err := wangshu.Compile([]byte(src), "weak")
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	st := wangshu.NewState(wangshu.Options{})
	st.SetGCStressMode(stress)
	results, err := prog.Run(st)
	if err != nil {
		t.Fatalf("run (stress=%v): %v", stress, err)
	}
	parts := make([]string, len(results))
	for i, r := range results {
		parts[i] = r.Display()
	}
	return strings.Join(parts, "\t")
}

// TestDiff_WeakTables compares each case with the recorded lua5.1 output and, where lua5.1 is
// installed, the recorded output with lua5.1 itself. wangshu runs each case twice: with the
// collector in its normal mode and collecting at every safepoint. The cases are main chunks,
// which no tier compiles, so they run in the interpreter on every build; TestTiered_WeakTables
// has compiled code work on weak tables.
func TestDiff_WeakTables(t *testing.T) {
	oracle := findOracle()
	for _, c := range weakTableCases {
		t.Run(c.name, func(t *testing.T) {
			if oracle != "" {
				if got := strings.TrimSuffix(runOracle(t, oracle, wrapForOracle(c.src)), "\n"); got != c.want {
					t.Errorf("the recorded result is not lua5.1's:\n  recorded: %q\n  lua5.1:   %q", c.want, got)
				}
			}
			for _, stress := range []bool{false, true} {
				if got := runWeakCase(t, c.src, stress); got != c.want {
					t.Errorf("wangshu (collecting at every safepoint: %v):\n  got:  %q\n  want: %q", stress, got, c.want)
				}
			}
		})
	}
}
