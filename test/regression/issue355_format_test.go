package regression

import (
	"strings"
	"testing"

	"github.com/Liam0205/wangshu"
)

func TestIssue355_StringFieldBytes(t *testing.T) {
	p, err := wangshu.Compile([]byte(`local spec, s = ...; return string.format(spec, s)`), "field")
	if err != nil {
		t.Fatal(err)
	}
	st := wangshu.NewState(wangshu.Options{})
	long := "c\x00" + strings.Repeat("x", 98)
	for _, tc := range []struct{ spec, input, want string }{
		{"[%5s]", "c\x00d", "[    c]"},
		{"[%-5s]", "c\x00d", "[c    ]"},
		{"%05s", "\x00x", "     "},
		{"%10.2s", "c\x00d", "         c"},
		{"%5s", "\xc3\xa9", "   \xc3\xa9"},
		{"%.1s", "\xc3\xa9", "\xc3"},
		{"%-4.0s", "abc", "    "},
		{"%5s", long[:99], "    c"},
		{"%5s", long, long},
		{"%5.2s", long, "    c"},
	} {
		out, err := p.Run(st, wangshu.String(tc.spec), wangshu.String(tc.input))
		if err != nil || len(out) != 1 || !out[0].IsString() {
			t.Fatalf("%q: got %v, %v", tc.spec, out, err)
		}
		if got := out[0].Str(); got != tc.want {
			t.Errorf("%q with %q: got %q, want %q", tc.spec, tc.input, got, tc.want)
		}
	}
}
