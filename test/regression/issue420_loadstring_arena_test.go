// issue420_loadstring_arena_test.go — issue #420 regression: a State that
// loads chunk after chunk stays usable.
//
// Every LoadProgram used to replace the State's proto field cache by a segment
// one word longer than the one it freed, so n loads took about 4*n*n bytes of
// the arena: loadstring("return 0") hit the 2 GiB arena limit between 23000
// and 23200 loads with "internal VM panic: arena: cannot grow", an error pcall
// does not catch, and the State was of no use afterwards. lua5.1 runs the
// same loop in 29 KB.

package regression

import (
	"testing"

	"github.com/Liam0205/wangshu"
)

func TestIssue420_ManyLoadsOnOneState(t *testing.T) {
	const src = `
local sum = 0
for i = 1, 24000 do
  local f = loadstring("return " .. (i % 7))
  sum = sum + f()
end
return sum`
	prog, err := wangshu.Compile([]byte(src), "i420")
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	st := wangshu.NewState(wangshu.Options{})
	res, err := prog.Run(st)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	// 24000 = 7*3428 + 4: 3428 rounds of 0+1+...+6, then 1+2+3+4.
	if len(res) != 1 || res[0].Display() != "71998" {
		t.Fatalf("result = %v, want 71998", res)
	}
	// The State goes on working: another chunk loads and runs on it.
	again, err := wangshu.Compile([]byte(`return loadstring("return 1 + 1")()`), "i420-again")
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if res, err = again.Run(st); err != nil || len(res) != 1 || res[0].Display() != "2" {
		t.Fatalf("after the loads: result = %v, err = %v, want 2", res, err)
	}
}
