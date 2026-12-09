package quiet

import "testing"

func TestProcs(t *testing.T) {
	for _, tc := range []struct {
		name     string
		env      string
		current  int
		maxProcs int
		want     int
	}{
		{"many cores", "", 16, 4, 4},
		{"one more", "", 5, 4, 4},
		{"as many", "", 4, 4, 0},
		{"fewer, never raised", "", 2, 4, 0},
		{"environment wins", "16", 16, 4, 0},
		{"environment lower", "2", 2, 4, 0},
		{"no cap", "", 16, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := procs(tc.env, tc.current, tc.maxProcs); got != tc.want {
				t.Errorf("procs(%q, %d, %d) = %d, want %d", tc.env, tc.current, tc.maxProcs, got, tc.want)
			}
		})
	}
}
