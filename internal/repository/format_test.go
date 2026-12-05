package repository

import "testing"

func TestHumanSize(t *testing.T) {
	cases := map[int64]string{0: "", 500: "500 B", 2048: "2 KB", 5 * 1024 * 1024: "5.0 MB"}
	for n, want := range cases {
		if got := humanSize(n); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", n, got, want)
		}
	}
}
