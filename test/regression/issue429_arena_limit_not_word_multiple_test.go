// issue429_arena_limit_not_word_multiple_test.go — issue #429 regression: an
// arena limit that is not a multiple of 8.
//
// Options.MaxArenaBytes is a number of bytes and the arena's memory is a slice
// of 8-byte words. Growing to a limit with a remainder asked for a slice 1 to 7
// bytes short of it: the script failed with "arena: backing size mismatch" long
// before the arena was full, and the arena was left with a capacity larger than
// its memory, so a later run could fail with a Go index out of range.

package regression

import (
	"strings"
	"testing"

	"github.com/Liam0205/wangshu"
)

func TestIssue429_ArenaLimitNotAMultipleOfEight(t *testing.T) {
	compile := func(src string) *wangshu.Program {
		p, err := wangshu.Compile([]byte(src), "i429")
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		return p
	}
	// Keeps more strings than any of the limits below has room for.
	fill := compile(`
local keep = {}
for i = 1, 40000 do keep[i] = string.rep("x", 20) .. i end
return #keep`)
	// Allocates again on the same State, then reads what it allocated.
	more := compile(`
local t = {}
for i = 1, 300 do t[i] = "y" .. i end
return t[1] .. t[300] .. #t`)
	small := compile(`return 1 + 1`)

	for _, limit := range []uint32{100000, 100001, 100004, 100007, 100012, 262147, 300001} {
		st := wangshu.NewState(wangshu.Options{MaxArenaBytes: limit})
		// atLimit reports whether err is one of the two errors of an arena at
		// its limit; any other error fails the test.
		atLimit := func(name string, err error) bool {
			if err == nil {
				return false
			}
			if msg := err.Error(); !strings.Contains(msg, "arena: cannot grow") && !strings.Contains(msg, "exceeds max capacity") {
				t.Fatalf("limit %d: %s: %v", limit, name, err)
			}
			return true
		}
		if _, err := fill.Run(st); !atLimit("the script that fills the arena", err) {
			t.Fatalf("limit %d: the script that fills the arena succeeded", limit)
		}
		// The arena grew as far as the limit allows before it gave up: to the
		// multiple of 8 at or below it.
		if got, want := st.ArenaCapKB()*1024, float64(limit-limit%8); got != want {
			t.Errorf("limit %d: the arena holds %.0f bytes after it was filled, want %.0f", limit, got, want)
		}
		// The State is still usable for what fits, and fails cleanly for what
		// does not.
		for i := 0; i < 3; i++ {
			res, err := more.Run(st)
			if !atLimit("a later run that allocates", err) {
				if got := res[0].Display(); got != "y1y300300" {
					t.Fatalf("limit %d: a later run that allocates gave %q, want y1y300300", limit, got)
				}
			}
			res, err = small.Run(st)
			if !atLimit("a later run that does not allocate", err) {
				if got := res[0].Display(); got != "2" {
					t.Fatalf("limit %d: 1 + 1 gave %q", limit, got)
				}
			}
			st.Collect()
		}
	}
}
