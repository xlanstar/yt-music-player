package arturl

import "testing"

func TestSized(t *testing.T) {
	const lh3 = "https://lh3.googleusercontent.com/abc_DEF-123"
	const yt3 = "https://yt3.ggpht.com/xyz"
	const vi = "https://i.ytimg.com/vi/ZXhwXhv37Ps/"
	for _, tc := range []struct {
		in   string
		px   int
		want string
	}{
		// The format and quality give way to the host's WebP.
		{lh3 + "=w544-h544-l90-rj", 192, lh3 + "=w192-h192-rw"},
		{lh3 + "=w60-h60-l90-rj", 1024, lh3 + "=w1024-h1024-rw"},
		{lh3 + "=w120-h120-p-l90-rj", 352, lh3 + "=w352-h352-p-rw"},
		{lh3 + "=w60-h60", 96, lh3 + "=w96-h96-rw"},
		{yt3 + "=s120-c-k-c0x00ffffff-no-rj", 256, yt3 + "=w256-h256-c-k-c0x00ffffff-no-rw"},
		{yt3 + "=s48-c-k-c0x00000000-no-cc-rj-rp", 96, yt3 + "=w96-h96-c-k-c0x00000000-no-cc-rw"},
		{lh3 + "=w60-h60-l90-rj?x=1", 96, lh3 + "=w96-h96-rw?x=1"},
		// Nothing to resize: an options part without a size, or none.
		{lh3 + "=l90-rj", 96, lh3 + "=l90-rj"},
		{lh3, 96, lh3},
		{"https://lh3.googleusercontent.com/a=b/c", 96, "https://lh3.googleusercontent.com/a=b/c"},
		// Video thumbnails: the smallest that covers the size, never one
		// that may not exist.
		{vi + "hqdefault.jpg", 96, vi + "mqdefault.jpg"},
		{vi + "hqdefault.jpg", 256, vi + "hqdefault.jpg"},
		{vi + "hqdefault.jpg", 640, vi + "hqdefault.jpg"},
		{vi + "default.jpg", 640, vi + "hqdefault.jpg"},
		{vi + "maxresdefault.jpg", 640, vi + "maxresdefault.jpg"},
		{vi + "maxresdefault.jpg", 320, vi + "sddefault.jpg"},
		{vi + "sddefault.jpg", 128, vi + "mqdefault.jpg"},
		{"https://i.ytimg.com/vi_webp/ZXhwXhv37Ps/hqdefault.webp", 96, "https://i.ytimg.com/vi_webp/ZXhwXhv37Ps/mqdefault.webp"},
		// default's still is 68 px high once its bars are trimmed (90 - 2·11).
		{vi + "default.jpg", 64, vi + "default.jpg"},
		{vi + "default.jpg", 68, vi + "default.jpg"},
		{vi + "default.jpg", 69, vi + "mqdefault.jpg"},
		{vi + "default.jpg", 80, vi + "mqdefault.jpg"},
		{vi + "hqdefault.jpg", 64, vi + "default.jpg"},
		// hq720 is maxresdefault's size, and as rare.
		{vi + "hq720.jpg", 96, vi + "mqdefault.jpg"},
		{vi + "hq720.jpg", 320, vi + "sddefault.jpg"},
		{vi + "hq720.jpg", 640, vi + "hq720.jpg"},
		{vi + "hq720.jpg", 1024, vi + "hq720.jpg"},
		{vi + "maxresdefault.jpg", 448, vi + "maxresdefault.jpg"},
		// Signed crops give way to a still every video has, else stay.
		{vi + "hqdefault.jpg?sqp=-oaym&rs=AMz", 96, vi + "mqdefault.jpg"},
		{vi + "hqdefault.jpg?sqp=-oaym&rs=AMz", 256, vi + "hqdefault.jpg"},
		{vi + "hqdefault.jpg?sqp=-oaym&rs=AMz", 352, vi + "hqdefault.jpg?sqp=-oaym&rs=AMz"},
		{vi + "hq720.jpg?sqp=-oaym&rs=AMz", 192, vi + "hqdefault.jpg"},
		{vi + "hq720.jpg?sqp=-oaym&rs=AMz", 640, vi + "hq720.jpg?sqp=-oaym&rs=AMz"},
		{vi + "frame0.jpg?sqp=-oaym&rs=AMz", 96, vi + "frame0.jpg?sqp=-oaym&rs=AMz"},
		{vi + "frame0.jpg", 96, vi + "frame0.jpg"},
		{"https://example.com/a=w60-h60", 96, "https://example.com/a=w60-h60"},
		{"neon-tide", 96, "neon-tide"},
	} {
		if got := Sized(tc.in, tc.px, WebP); got != tc.want {
			t.Errorf("Sized(%q, %d, WebP)\n got %q\nwant %q", tc.in, tc.px, got, tc.want)
		}
	}
}

func TestSizedJPEG(t *testing.T) {
	const lh3 = "https://lh3.googleusercontent.com/abc_DEF-123"
	const vi = "https://i.ytimg.com/vi/ZXhwXhv37Ps/"
	for _, tc := range []struct {
		in   string
		px   int
		want string
	}{
		{lh3 + "=w120-h120-l90-rj", 544, lh3 + "=w544-h544-rj"},
		{lh3 + "=w60-h60-p-rw", 544, lh3 + "=w544-h544-p-rj"},
		{lh3 + "=l90-rj", 544, lh3 + "=l90-rj"},
		{vi + "hqdefault.jpg?sqp=-oaym&rs=AMz", 544, vi + "hqdefault.jpg?sqp=-oaym&rs=AMz"},
	} {
		if got := Sized(tc.in, tc.px, JPEG); got != tc.want {
			t.Errorf("Sized(%q, %d, JPEG)\n got %q\nwant %q", tc.in, tc.px, got, tc.want)
		}
	}
}
