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
	"os"
	"strconv"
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

// TestIssue429_InitialArenaBytesAtTheLimit: the initial size is rounded up to
// a multiple of 8 and the limit down, so an initial size equal to a limit with
// a remainder used to be refused ("InitialBytes 100008 exceeds MaxBytes
// 100001"). It now starts the arena at the limit's multiple of 8, and the
// State works as far as that goes.
func TestIssue429_InitialArenaBytesAtTheLimit(t *testing.T) {
	small, err := wangshu.Compile([]byte(`return 1 + 1`), "i429")
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	for _, c := range []struct{ initial, limit, want uint32 }{
		{100001, 100001, 100000}, {100007, 100007, 100000}, {100009, 100015, 100008},
		{100000, 100001, 100000}, {100008, 100008, 100008}, {1 << 20, 1<<20 + 3, 1 << 20},
	} {
		st := wangshu.NewState(wangshu.Options{InitialArenaBytes: c.initial, MaxArenaBytes: c.limit})
		if got := st.ArenaCapKB() * 1024; got != float64(c.want) {
			t.Errorf("initial %d, limit %d: the arena starts with %.0f bytes, want %d", c.initial, c.limit, got, c.want)
		}
		res, err := small.Run(st)
		if err != nil || res[0].Display() != "2" {
			t.Errorf("initial %d, limit %d: 1 + 1 gave %v, %v", c.initial, c.limit, res, err)
		}
	}
}

// virtualBytes is the size of the address space of this process, 0 where
// /proc does not say (other systems than Linux).
func virtualBytes() uint64 {
	b, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return 0
	}
	pages, err := strconv.ParseUint(strings.Fields(string(b))[0], 10, 64)
	if err != nil {
		return 0
	}
	return pages * uint64(os.Getpagesize())
}

// TestIssue429_InitialArenaBytesAboveTheLimit: NewState refuses an initial size
// above the limit with the numbers it was given, in every build, before it has
// set anything up. Within 7 bytes of 4 GiB the rounding of the initial size
// used to wrap to 0: the default build made a State with an empty arena, and
// the Wasm tier's build asked for its linear memory first and failed there,
// leaving 4 GiB of address space behind with every call.
func TestIssue429_InitialArenaBytesAboveTheLimit(t *testing.T) {
	before := virtualBytes()
	for _, c := range []struct {
		initial, limit uint32
		want           string
	}{
		{0xFFFFFFFF, 0, "arena: InitialBytes 4294967295 exceeds MaxBytes 2147483648"},
		{0xFFFFFFF9, 0, "arena: InitialBytes 4294967289 exceeds MaxBytes 2147483648"},
		{0xFFFFFFF8, 0, "arena: InitialBytes 4294967288 exceeds MaxBytes 2147483648"},
		{1<<31 + 1, 0, "arena: InitialBytes 2147483649 exceeds MaxBytes 2147483648"},
		{0xFFFFFFFF, 1 << 20, "arena: InitialBytes 4294967295 exceeds MaxBytes 1048576"},
		{100002, 100001, "arena: InitialBytes 100002 exceeds MaxBytes 100001"},
	} {
		func() {
			defer func() {
				r := recover()
				if msg, _ := r.(string); msg != c.want {
					t.Errorf("initial %d, limit %d: NewState panicked with %v, want %q", c.initial, c.limit, r, c.want)
				}
			}()
			st := wangshu.NewState(wangshu.Options{InitialArenaBytes: c.initial, MaxArenaBytes: c.limit})
			t.Errorf("initial %d, limit %d: NewState returned a State with %.0f bytes of arena", c.initial, c.limit, st.ArenaCapKB()*1024)
		}()
		if after := virtualBytes(); after > before+1<<30 {
			t.Fatalf("initial %d, limit %d: the refused NewState left %d MiB of address space behind", c.initial, c.limit, (after-before)>>20)
		}
	}
}
