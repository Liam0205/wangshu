// issue420_loadstring_arena_test.go — issue #420 regression: a State that
// loads chunk after chunk stays usable.
//
// Every LoadProgram used to replace the State's proto field cache by a segment
// one word longer than the one it freed, so n loads took about 4*n*n bytes of
// the arena: loadstring("return 0") hit the 2 GiB arena limit between 23000
// and 23200 loads with "internal VM panic: arena: cannot grow", an error pcall
// does not catch, and the State could not load another chunk afterwards.
// The memory lua5.1 uses for the same loop does not grow with the number of
// loads: 29 KB after a full collection.

package regression

import (
	"strings"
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
	// The limit keeps the test small when the growth is back: without the fix the
	// loop fails here after 0.1 s; with the default 2 GiB limit it takes 4 s and
	// more than 4 GB before it does.
	st := wangshu.NewState(wangshu.Options{MaxArenaBytes: 64 << 20})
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

// TestIssue420_StateAfterTheArenaLimitIsReachedByLoading: a State whose arena
// reached its limit is used again; what ran before goes on running. The cache
// of proto fields is the largest single allocation of a load, so the limit is
// often reached exactly where that cache moves to a larger segment. A State
// that then still recorded the segment it had freed freed it again on the next
// load, over whatever had been allocated there since: a string read back with
// length 0, and the next collection did not return.
//
// Each step below either fails with the arena's error or gives the right
// values: a string that was made reads back whole, one that was not is nil.
func TestIssue420_StateAfterTheArenaLimitIsReachedByLoading(t *testing.T) {
	compile := func(src string) *wangshu.Program {
		p, err := wangshu.Compile([]byte(src), "i420-limit")
		if err != nil {
			t.Fatalf("compile %q: %v", src, err)
		}
		return p
	}
	// Whether a segment freed twice does harm here depends on the limit: the
	// string made anew has to be given that segment. Under each of these three
	// limits it is, on all three builds.
	for _, limit := range []uint32{256 << 10, 384 << 10, 448 << 10} {
		st := wangshu.NewState(wangshu.Options{MaxArenaBytes: limit})
		makeA := compile(`A = string.rep("a", 60000) return #A`)
		readA := compile(`return A and #A, A and A:sub(1, 4), A and A:sub(-4)`)
		makeB := compile(`B = string.rep("b", 60000) return #B`)
		readB := compile(`return B and #B, B and B:sub(1, 4), B and B:sub(-4)`)
		clear := compile(`A, B = nil, nil collectgarbage() return 0`)
		for _, p := range []*wangshu.Program{makeA, readA, makeB, readB, clear} {
			if _, err := p.Run(st); err != nil {
				t.Fatalf("limit %d: before the loads: %v", limit, err)
			}
		}
		if _, err := compile(`for i = 1, 1e9 do loadstring("return 0") end`).Run(st); err == nil {
			t.Fatalf("limit %d: a billion loads did not reach the arena limit", limit)
		}
		// step runs p and returns what it gave, or "" when the arena was full.
		step := func(name string, p *wangshu.Program) string {
			res, err := p.Run(st)
			if err != nil {
				// The two errors of an arena at its limit. Any other error of
				// the arena means its memory is damaged.
				if msg := err.Error(); !strings.Contains(msg, "arena: cannot grow") && !strings.Contains(msg, "exceeds max capacity") {
					t.Fatalf("limit %d: %s: %v", limit, name, err)
				}
				return ""
			}
			out := ""
			for _, v := range res {
				out += v.Display() + " "
			}
			return out
		}
		// made runs a program that makes a string and reports whether it did.
		made := func(name string, p *wangshu.Program) bool {
			got := step(name, p)
			if got != "" && got != "60000 " {
				t.Fatalf("limit %d: %s gave %q, want 60000", limit, name, got)
			}
			return got != ""
		}
		// read runs a program that reads a string: it gives want when the
		// string was made and three nils when it was not.
		read := func(name string, p *wangshu.Program, wasMade bool, want string) {
			if !wasMade {
				want = "nil nil nil "
			}
			if got := step(name, p); got != "" && got != want {
				t.Fatalf("limit %d: %s gave %q, want %q", limit, name, got, want)
			}
		}
		const a, b = "60000 aaaa aaaa ", "60000 bbbb bbbb "
		hasA := made("make A", makeA)
		read("read A", readA, hasA, a)
		// A chunk that was never loaded: the load that fails once more.
		step("load another chunk", compile(`return 1`))
		read("read A after the failed load", readA, hasA, a)
		hasB := made("make B", makeB)
		read("read A after B", readA, hasA, a)
		read("read B", readB, hasB, b)
		step("another failed load", compile(`return 2`))
		read("read A at the end", readA, hasA, a)
		read("read B at the end", readB, hasB, b)
	}
}
