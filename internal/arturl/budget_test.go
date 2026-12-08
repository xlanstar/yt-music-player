package arturl

import (
	"testing"
	"yt-music-player/internal/budget"
)

func TestBudgetSized(t *testing.T) {
	for _, tc := range sizedURLs {
		t.Run(tc.name, func(t *testing.T) {
			budget.Allocs(t, tc.limit, 100, func() { sinkString = Sized(tc.url, coverPx, tc.f) })
		})
	}
}
