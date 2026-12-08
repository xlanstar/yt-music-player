package arturl

import "testing"

var sinkString string

// coverPx is a cover's size in the Desktop's grid.
const coverPx = 352

// sizedURLs are thumbnail URLs as YouTube Music gives them.
var sizedURLs = []struct {
	name, url string
	f         Format
	limit     float64
}{
	// 2 allocs today: url.Parse, and the Builder's.
	{"google", "https://lh3.googleusercontent.com/abc_DEF-123=w544-h544-l90-rj", WebP, 2},
	{"google_jpeg", "https://lh3.googleusercontent.com/abc_DEF-123=w120-h120-l90-rj", JPEG, 2}, // 2 allocs today.
	{"ytimg", "https://i.ytimg.com/vi/ZXhwXhv37Ps/hqdefault.jpg", WebP, 2},                     // 2 allocs today.
	// 1 alloc today: url.Parse's.
	{"ytimg_signed", "https://i.ytimg.com/vi/ZXhwXhv37Ps/hqdefault.jpg?sqp=-oaymwEj&rs=AOn4CLB", WebP, 1},
	{"other", "https://example.com/cover.png", WebP, 1}, // 1 alloc today, as ytimg_signed.
}

func BenchmarkSized(b *testing.B) {
	for _, tc := range sizedURLs {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				sinkString = Sized(tc.url, coverPx, tc.f)
			}
		})
	}
}
