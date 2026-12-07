package arena

import "testing"

// TestOptionsSizes: the initial capacity and the ceiling an arena starts with.
// Both are multiples of 8, the ceiling rounded down and the initial capacity
// rounded up but never past the ceiling; an initial size above the given
// ceiling panics with the numbers the caller passed. Within 7 bytes of 4 GiB
// the rounding of the initial size used to wrap to 0, and an initial size
// equal to a ceiling with a remainder used to be turned away.
func TestOptionsSizes(t *testing.T) {
	for _, c := range []struct {
		initial, limit   uint32
		wantCap, wantMax uint32
		wantPanic        string
	}{
		{0, 0, 64 * 1024, MaxBytes, ""},
		{1, 0, 8, MaxBytes, ""},
		{100001, 0, 100008, MaxBytes, ""},
		{100000, 100001, 100000, 100000, ""},
		{100001, 100001, 100000, 100000, ""},
		{100007, 100007, 100000, 100000, ""},
		{100008, 100008, 100008, 100008, ""},
		{100001, 100008, 100008, 100008, ""},
		{100009, 100015, 100008, 100008, ""},
		{9, 15, 8, 8, ""},
		{MaxBytes, 0, MaxBytes, MaxBytes, ""},
		{MaxBytes - 7, 0, MaxBytes, MaxBytes, ""},
		{0xFFFFFFF9, 0xFFFFFFFF, 0xFFFFFFF8, 0xFFFFFFF8, ""},
		{100002, 100001, 0, 0, "arena: InitialBytes 100002 exceeds MaxBytes 100001"},
		{100009, 100008, 0, 0, "arena: InitialBytes 100009 exceeds MaxBytes 100008"},
		{0, 4096, 0, 0, "arena: InitialBytes 65536 exceeds MaxBytes 4096"},
		{MaxBytes + 1, 0, 0, 0, "arena: InitialBytes 2147483649 exceeds MaxBytes 2147483648"},
		{0xFFFFFFF8, 0, 0, 0, "arena: InitialBytes 4294967288 exceeds MaxBytes 2147483648"},
		{0xFFFFFFF9, 0, 0, 0, "arena: InitialBytes 4294967289 exceeds MaxBytes 2147483648"},
		{0xFFFFFFFF, 0, 0, 0, "arena: InitialBytes 4294967295 exceeds MaxBytes 2147483648"},
		{0xFFFFFFFF, 1 << 20, 0, 0, "arena: InitialBytes 4294967295 exceeds MaxBytes 1048576"},
		{1, 7, 0, 0, "arena: MaxBytes 7 is less than a word"},
		{8, 1, 0, 0, "arena: MaxBytes 1 is less than a word"},
	} {
		var gotCap, gotMax uint32
		msg := panicText(func() { gotCap, gotMax = Options{InitialBytes: c.initial, MaxBytes: c.limit}.Sizes() })
		if msg != c.wantPanic {
			t.Errorf("initial %d, limit %d: panic %q, want %q", c.initial, c.limit, msg, c.wantPanic)
			continue
		}
		if msg == "" && (gotCap != c.wantCap || gotMax != c.wantMax) {
			t.Errorf("initial %d, limit %d: starts with %d bytes under a ceiling of %d, want %d and %d",
				c.initial, c.limit, gotCap, gotMax, c.wantCap, c.wantMax)
		}
	}
}
