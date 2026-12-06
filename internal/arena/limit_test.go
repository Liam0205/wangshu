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
