package difftest

import (
	"strings"
	"testing"
)

// booleanLiteralShortCircuitSrc evaluates and / or expressions that have a literal true or
// false as a left operand, behind or ahead of another and / or (#406), and checks each against
// a reference written with if statements. X, Y and Z run over seven operands: three constants
// that are true or nil, the two boolean literals, a local that holds a number and one that
// holds nil. Every expression is taken once as a value and once as a condition. The script
// returns how many it evaluated, how many differed from the reference, and the first that did.
const booleanLiteralShortCircuitSrc = `
local function AND(x, y) if x then return y else return x end end
local function OR(x, y) if x then return x else return y end end
local leaves = {
  {"1", 1}, {"'hi'", "hi"}, {"nil", nil}, {"true", true}, {"false", false}, {"a", 7}, {"b", nil},
}
local forms = {
  {"((X or Y) and true) or Z", function(x, y, z) return OR(AND(OR(x, y), true), z) end},
  {"((X or Y) and false) and Z", function(x, y, z) return AND(AND(OR(x, y), false), z) end},
  {"((X and Y) or true) or Z", function(x, y, z) return OR(OR(AND(x, y), true), z) end},
  {"((X and Y) or false) and Z", function(x, y, z) return AND(OR(AND(x, y), false), z) end},
  {"(X or Y) and (true or Z)", function(x, y, z) return AND(OR(x, y), OR(true, z)) end},
  {"(X or Y) and (false and Z)", function(x, y, z) return AND(OR(x, y), AND(false, z)) end},
  {"(X and Y) or (true or Z)", function(x, y, z) return OR(AND(x, y), OR(true, z)) end},
  {"(X and Y) or (false and Z)", function(x, y, z) return OR(AND(x, y), AND(false, z)) end},
  {"(X or true) and Z", function(x, y, z) return AND(OR(x, true), z) end},
  {"(X and false) or Z", function(x, y, z) return OR(AND(x, false), z) end},
  {"true or (X and Y)", function(x, y, z) return true end},
  {"false and (X or Y)", function(x, y, z) return false end},
  {"not ((X or Y) and true) or Z", function(x, y, z) return OR(not AND(OR(x, y), true), z) end},
  {"((X or Y) and true) == Z", function(x, y, z) return AND(OR(x, y), true) == z end},
}
local count, bad, first = 0, 0, ""
local batch = {}
local function flush()
  if #batch == 0 then return end
  local src = {"local a, b = 7, nil local r, c = {}, {}"}
  for i, e in ipairs(batch) do
    src[#src + 1] = "r[" .. i .. "] = " .. e[1]
    src[#src + 1] = "if " .. e[1] .. " then c[" .. i .. "] = true else c[" .. i .. "] = false end"
  end
  src[#src + 1] = "return r, c"
  local r, c = assert(loadstring(table.concat(src, "\n")))()
  for i, e in ipairs(batch) do
    count = count + 1
    if r[i] ~= e[2] or c[i] ~= (e[2] and true or false) then
      bad = bad + 1
      if first == "" then first = e[1] .. " gave " .. tostring(r[i]) .. ", want " .. tostring(e[2]) end
    end
  end
  batch = {}
end
for _, f in ipairs(forms) do
  for _, x in ipairs(leaves) do for _, y in ipairs(leaves) do for _, z in ipairs(leaves) do
    local e = f[1]:gsub("X", x[1]):gsub("Y", y[1]):gsub("Z", z[1])
    batch[#batch + 1] = {e, f[2](x[2], y[2], z[2])}
    if #batch == 60 then flush() end
  end end end
end
flush()
return count, bad, first`

// TestDiff_BooleanLiteralShortCircuit requires every expression of
// booleanLiteralShortCircuitSrc to match its reference, here and in lua5.1.
func TestDiff_BooleanLiteralShortCircuit(t *testing.T) {
	const want = "4802\t0\t"
	if oracle := findOracle(); oracle != "" {
		if got := strings.TrimSuffix(runOracle(t, oracle, wrapForOracle(booleanLiteralShortCircuitSrc)), "\n"); got != want {
			t.Errorf("the recorded result is not lua5.1's:\n  recorded: %q\n  lua5.1:   %q", want, got)
		}
	}
	if got := strings.TrimSuffix(runWangshu(t, booleanLiteralShortCircuitSrc), "\n"); got != want {
		t.Errorf("wangshu:\n  got:  %q\n  want: %q", got, want)
	}
}

// statementBeforeBooleanLiteralSrc puts a statement that leaves a jump pending at the next
// instruction (an if without else, a loop, an and / or assigned to a variable) in front of an
// and / or that begins with a boolean literal (#406). Each chunk is compiled a second time
// with the literals of the expression replaced by the locals T and F, which hold true and
// false and are tested like any variable, and the two have to return the same for four sets
// of arguments. The script returns how many runs it compared, how many differed, and the
// first that did.
const statementBeforeBooleanLiteralSrc = `
local pre = {
  "if a then end",
  "if a then b = 1 end",
  "if a then b = 1 elseif c then b = 2 end",
  "if a == b then b = 1 end",
  "while a do a = nil end",
  "for i = 1, 0 do b = i end",
  "repeat b = 1 until true",
  "repeat if a then break end until true",
  "while true do if c then break end b = 3 break end",
  "do local z = a and b end",
  "b = a and c",
  "b = (a or c)",
}
local post = {
  "local x = true or 1 return x",
  "local x = false and 1 return x",
  "local x = true or c return x",
  "b = true or c return b",
  "b = false and c return b",
  "return true or c",
  "return false and c",
  "return (true or c), 5",
  "local t = {false and c, true or c} return t[1], t[2]",
  "return f(true or c)",
  "return f(false and c, 1)",
  "local x = (true or c) and 9 return x",
  "local x = not (true or c) return x",
  "local x = (false and c) == false return x",
  "if true or c then return 'T' else return 'F' end",
  "while false and c do return 'W' end return 'N'",
  "local x repeat x = true or c until true or c return x",
}
local vals = {{nil, 7, 3}, {5, 7, nil}, {false, nil, "s"}, {7, 7, false}}
local function id(...) return ... end
local function run(fn, v)
  local r = {pcall(fn, v[1], v[2], v[3], id, true, false)}
  for i = 1, 4 do r[i] = tostring(r[i]) end
  return table.concat(r, " ", 1, 4)
end
local count, bad, first = 0, 0, ""
for _, p in ipairs(pre) do
  for _, q in ipairs(post) do
    local head = "local a, b, c, f, T, F = ... " .. p .. " "
    local literal = assert(loadstring(head .. q))
    local variable = assert(loadstring(head .. q:gsub("true", "T"):gsub("false", "F")))
    for _, v in ipairs(vals) do
      count = count + 1
      local got, want = run(literal, v), run(variable, v)
      if got ~= want then
        bad = bad + 1
        if first == "" then first = p .. " " .. q .. " gave " .. got .. ", want " .. want end
      end
    end
  end
end
return count, bad, first`

// TestDiff_StatementBeforeBooleanLiteral requires every chunk of
// statementBeforeBooleanLiteralSrc to agree with its reference, here and in lua5.1.
func TestDiff_StatementBeforeBooleanLiteral(t *testing.T) {
	const want = "816\t0\t"
	if oracle := findOracle(); oracle != "" {
		if got := strings.TrimSuffix(runOracle(t, oracle, wrapForOracle(statementBeforeBooleanLiteralSrc)), "\n"); got != want {
			t.Errorf("the recorded result is not lua5.1's:\n  recorded: %q\n  lua5.1:   %q", want, got)
		}
	}
	if got := strings.TrimSuffix(runWangshu(t, statementBeforeBooleanLiteralSrc), "\n"); got != want {
		t.Errorf("wangshu:\n  got:  %q\n  want: %q", got, want)
	}
}

// TestDiff_ConstructorBeforeBooleanLiteral builds a table whose last SETLIST carries batch
// number 539 in the word after it, a word that reads as a TESTSET, and follows the
// constructor with an and / or on a boolean literal, or with a statement whose whole condition
// is the literal false (#406). The table has to keep its last element.
func TestDiff_ConstructorBeforeBooleanLiteral(t *testing.T) {
	oracle := findOracle()
	for _, c := range []struct{ name, tail string }{
		{"false_and", "local r = false and 1"},
		{"true_or", "local r = true or 1"},
		{"in_a_condition", "if false and t then t = nil end"},
		{"while_false", "while false do t = nil break end"},
		{"if_false", "if false then t = nil end"},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := "local t = {" + strings.Repeat("7,", 26901) + "}\n" + c.tail + "\nreturn #t, t[26901]"
			const want = "26901\t7"
			if oracle != "" {
				if got := strings.TrimSuffix(runOracle(t, oracle, wrapForOracle(src)), "\n"); got != want {
					t.Errorf("the recorded result is not lua5.1's:\n  recorded: %q\n  lua5.1:   %q", want, got)
				}
			}
			if got := strings.TrimSuffix(runWangshu(t, src), "\n"); got != want {
				t.Errorf("wangshu:\n  got:  %q\n  want: %q", got, want)
			}
		})
	}
}
