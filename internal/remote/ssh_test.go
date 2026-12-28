package remote

import "testing"

func TestShellQuoteDir(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", `"$HOME"`},
		{"~", `"$HOME"`},
		{"~/my app", `"$HOME"/'my app'`},
		{"/opt/work", `'/opt/work'`},
	}
	for _, tc := range cases {
		if got := shellQuoteDir(tc.in); got != tc.want {
			t.Errorf("shellQuoteDir(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
