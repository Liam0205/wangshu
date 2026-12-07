package arena

import (
	"fmt"
	"strings"
	"testing"
)

// panicText runs fn and returns the text of its panic, "" when it returns.
func panicText(fn func()) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = fmt.Sprint(r)
		}
	}()
	fn()
	return ""
}

// TestNew_MaxBytesRoundedDownToWords: a ceiling that is not a multiple of 8
// counts as the multiple below it. The arena grows to exactly that many bytes,
// and the allocation that does not fit is turned away as one over the limit
// (issue #429: grow64 asked for the ceiling itself, got a backing 1 to 7 bytes
// short, and reported a backing size mismatch with the capacity already set).
func TestNew_MaxBytesRoundedDownToWords(t *testing.T) {
	for _, c := range []struct{ limit, want uint32 }{
		{100000, 100000}, {100001, 100000}, {100004, 100000}, {100007, 100000},
		{100008, 100008}, {100012, 100008}, {100015, 100008},
		{262147, 262144}, {300001, 300000},
	} {
		limit, want := c.limit, c.want
		a := New(Options{MaxBytes: limit})
		var msg string
		for i := 0; i < 1<<20 && msg == ""; i++ {
			msg = panicText(func() { a.AllocWords(16) })
		}
		if !strings.Contains(msg, "arena: cannot grow") {
			t.Errorf("limit %d: filling the arena ended with %q, want the cannot-grow panic", limit, msg)
		}
		if a.Cap() != want {
			t.Errorf("limit %d: capacity %d after filling, want %d", limit, a.Cap(), want)
		}
		if got := uint32(len(a.words)) * 8; got != a.Cap() {
			t.Errorf("limit %d: backing holds %d bytes, capacity says %d", limit, got, a.Cap())
		}
		// What is left below the capacity is still handed out, word by word.
		for a.Bump() < a.Cap() {
			a.SetWordAt(a.AllocWords(1), 1)
		}
		if msg := panicText(func() { a.AllocWords(1) }); !strings.Contains(msg, "arena: cannot grow") {
			t.Errorf("limit %d: one word past a full arena: %q, want the cannot-grow panic", limit, msg)
		}
	}
}

// TestGrow_BackingTooShortLeavesTheArenaAlone: when the backing factory hands
// back less than it was asked for, the grow panics and the arena is as it was:
// the capacity still describes the old backing, so later allocations are
// checked against the memory that is really there.
func TestGrow_BackingTooShortLeavesTheArenaAlone(t *testing.T) {
	short := false
	a := New(Options{InitialBytes: 64, NewBacking: func(words uint32) []uint64 {
		if short {
			return make([]uint64, words-1)
		}
		return make([]uint64, words)
	}})
	first := a.AllocWords(2)
	a.SetWordAt(first, 7)
	short = true
	var msg string
	for i := 0; i < 64 && msg == ""; i++ {
		msg = panicText(func() { a.AllocWords(1) })
	}
	if !strings.Contains(msg, "backing size mismatch") {
		t.Fatalf("growing into a short backing: %q, want the backing size mismatch panic", msg)
	}
	if a.Cap() != 64 || len(a.words) != 8 {
		t.Fatalf("after the failed grow: capacity %d, backing of %d words, want 64 and 8", a.Cap(), len(a.words))
	}
	if got := a.WordAt(first); got != 7 {
		t.Errorf("a word written before the failed grow reads %d, want 7", got)
	}
	// The next allocation that needs room fails the same way, in the arena.
	if msg := panicText(func() { a.AllocWords(1) }); !strings.Contains(msg, "backing size mismatch") {
		t.Errorf("the allocation after the failed grow: %q, want the backing size mismatch panic again", msg)
	}
	short = false
	r := a.AllocWords(1)
	a.SetWordAt(r, 9)
	if a.Cap() != 128 || a.WordAt(r) != 9 || a.WordAt(first) != 7 {
		t.Errorf("after a grow that worked: capacity %d, words %d and %d, want 128, 9 and 7", a.Cap(), a.WordAt(r), a.WordAt(first))
	}
}

// TestNew_StartsWithTheSizesOfItsOptions: New asks the backing factory for the
// initial capacity Sizes gives and starts with it, and turns the same options
// away without asking for a backing at all.
func TestNew_StartsWithTheSizesOfItsOptions(t *testing.T) {
	var asked []uint32
	bf := func(words uint32) []uint64 {
		asked = append(asked, words)
		return make([]uint64, words)
	}
	a := New(Options{InitialBytes: 100001, MaxBytes: 100001, NewBacking: bf})
	if a.Cap() != 100000 || len(a.words) != 12500 || len(asked) != 1 || asked[0] != 12500 {
		t.Errorf("initial and limit of 100001: capacity %d, backing of %d words, factory asked for %v; want 100000, 12500 and [12500]",
			a.Cap(), len(a.words), asked)
	}
	// The arena is full from the start but for what the null reserve leaves.
	for a.Bump() < a.Cap() {
		a.SetWordAt(a.AllocWords(1), 1)
	}
	if msg := panicText(func() { a.AllocWords(1) }); !strings.Contains(msg, "arena: cannot grow") {
		t.Errorf("one word past the arena that started at its limit: %q, want the cannot-grow panic", msg)
	}

	asked = nil
	for _, o := range []Options{
		{InitialBytes: 0xFFFFFFFF, NewBacking: bf},
		{InitialBytes: 0xFFFFFFF9, NewBacking: bf},
		{InitialBytes: 100002, MaxBytes: 100001, NewBacking: bf},
		{MaxBytes: 5, NewBacking: bf},
	} {
		if msg := panicText(func() { New(o) }); msg == "" {
			t.Errorf("New(initial %d, limit %d) returned an arena", o.InitialBytes, o.MaxBytes)
		}
	}
	if len(asked) != 0 {
		t.Errorf("options New turns away: the backing factory was asked for %v words", asked)
	}
}

// TestSetBacking_BackingLongerThanTheCeiling: a backing longer than it was
// asked for is taken as it is while it stays under the ceiling, and one above
// the ceiling is refused with a message that says so; either way the arena is
// as it was.
func TestSetBacking_BackingLongerThanTheCeiling(t *testing.T) {
	extra := uint32(0)
	a := New(Options{InitialBytes: 64, MaxBytes: 256, NewBacking: func(words uint32) []uint64 {
		return make([]uint64, words+extra)
	}})
	extra = 4
	for a.Cap() == 64 {
		a.AllocWords(1)
	}
	if a.Cap() != 128 || len(a.words) != 20 {
		t.Fatalf("a backing 4 words longer than asked for: capacity %d, backing of %d words, want 128 and 20", a.Cap(), len(a.words))
	}
	extra = 1
	var msg string
	for i := 0; i < 64 && msg == ""; i++ {
		msg = panicText(func() { a.AllocWords(1) })
	}
	if want := "arena: backing of 264 bytes exceeds max capacity 256"; msg != want {
		t.Fatalf("a backing one word above the ceiling: %q, want %q", msg, want)
	}
	if a.Cap() != 128 || len(a.words) != 20 {
		t.Errorf("after the refused backing: capacity %d, backing of %d words, want 128 and 20", a.Cap(), len(a.words))
	}
}
