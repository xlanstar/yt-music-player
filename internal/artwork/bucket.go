package artwork

// buckets are the pixel sizes images are fetched and kept at, so a grid
// resized by a pixel, or one cover at slightly different sizes, shares an
// image. Steps of at most an eighth keep images at most a quarter larger
// than shown.
var buckets = [...]int{64, 80, 96, 112, 128, 160, 192, 224, 256, 288, 320, 352, 384, 448, 512, 576, 640, 768, 896, 1024}

// Bucket returns the size in pixels to fetch an image shown px pixels
// wide at: the next bucket up, or the largest.
func Bucket(px int) int {
	for _, b := range buckets {
		if px <= b {
			return b
		}
	}
	return buckets[len(buckets)-1]
}
