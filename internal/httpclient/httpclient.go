// Package httpclient makes a process's HTTP client, tuned for YouTube's
// hosts, which all speak HTTP/2 (docs/performance.md, Network), and sent
// through the proxy of the system's settings.
package httpclient

import (
	"crypto/tls"
	"net"
	"net/http"
	"time"

	"github.com/egoist/mygo/netproxy"
)

// idleTimeout: YouTube keeps idle connections 1.5–5 minutes, Go 90 s.
const idleTimeout = 2 * time.Minute

// curves are crypto/tls's own: naming them only stops each handshake from
// guessing a P-384 key too, whose tables keep 250 KB of heap for good
// (docs/performance.md#network).
var curves = []tls.CurveID{
	tls.X25519MLKEM768, tls.SecP256r1MLKEM768, tls.SecP384r1MLKEM1024,
	tls.X25519, tls.CurveP256, tls.CurveP384, tls.CurveP521,
}

// New returns a client over a Transport of its own; share one per process.
// A zero timeout means none, as streams need.
func New(timeout time.Duration) *http.Client {
	t := defaultTransport()
	// Apps opened from the Dock or at login get no HTTPS_PROXY; the system's
	// settings (PAC files too) apply, unless a variable is set.
	t.Proxy = netproxy.Proxy
	// Requests starting together on a new host would each dial, all but
	// one connection dropped once HTTP/2 is agreed.
	t.MaxConnsPerHost = 1
	t.IdleConnTimeout = idleTimeout
	t.TLSClientConfig = &tls.Config{
		// Go resumes no TLS sessions by default.
		ClientSessionCache: tls.NewLRUClientSessionCache(64),
		CurvePreferences:   curves,
	}
	return &http.Client{Transport: t, Timeout: timeout}
}

// defaultTransport copies http.DefaultTransport or, where a program put
// another RoundTripper there, makes one with net/http's defaults.
func defaultTransport() *http.Transport {
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		return t.Clone()
	}
	dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	return &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
}
