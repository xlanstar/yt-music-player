package innertube

import (
	"net/http"
	"testing"
	"yt-music-player/internal/budget"
)

func TestBudgetPayload(t *testing.T) {
	c := benchClient()
	body := benchBodies[0].body
	// 7 allocs today: the encoding.
	budget.Allocs(t, 8, 100, func() { sinkBytes, _ = c.payload(body, nil) })
}

func TestBudgetContext(t *testing.T) {
	c := benchClient()
	// 0 allocs today: a pinned version.
	budget.Allocs(t, 0, 100, func() { sinkCtx = c.context(nil) })
}

func TestBudgetAuthSet(t *testing.T) {
	var a Auth
	sign := func(*http.Request) error { return nil }
	// 1 alloc today: the func's box.
	budget.Allocs(t, 1, 100, func() { a.Set(sign) })
}

func TestBudgetErrorMessage(t *testing.T) {
	body := []byte(`{"error":{"code":400,"message":"Request contains an invalid argument."}}`)
	// 1 alloc today: the message.
	budget.Allocs(t, 1, 100, func() { sinkString = errorMessage(body) })
}

func TestBudgetRetryAfter(t *testing.T) {
	// 0 allocs today.
	budget.Allocs(t, 0, 100, func() { sinkWait = retryAfter("5") })
}
