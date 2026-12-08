package artwork

import "testing"

func TestBucket(t *testing.T) {
	for _, tc := range []struct{ px, want int }{
		{1, 64}, {64, 64}, {65, 80}, {80, 80}, {96, 96}, {112, 112}, {208, 224}, {336, 352}, {600, 640}, {5000, 1024},
	} {
		if got := Bucket(tc.px); got != tc.want {
			t.Errorf("Bucket(%d) = %d, want %d", tc.px, got, tc.want)
		}
	}
}
