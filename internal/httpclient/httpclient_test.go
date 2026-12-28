package httpclient

import (
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// newServer serves HTTP/2 over TLS and counts connections.
func newServer(t *testing.T, h http.HandlerFunc) (srv *httptest.Server, conns *atomic.Int32) {
	t.Helper()
	conns = &atomic.Int32{}
	srv = httptest.NewUnstartedServer(h)
	srv.EnableHTTP2 = true
	srv.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			conns.Add(1)
		}
	}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv, conns
}

// trusting returns New's client, trusting srv's certificate.
func trusting(srv *httptest.Server) *http.Client {
	c := New(0)
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	c.Transport.(*http.Transport).TLSClientConfig.RootCAs = roots
	return c
}

// get reads url, returning its TLS state.
func get(t *testing.T, c *http.Client, url string) *tls.ConnectionState {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Error(err)
		return nil
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.TLS
}

// Requests in flight together on a cold host share one connection.
func TestNewDialsOnce(t *testing.T) {
	const requests = 4
	var arrived sync.WaitGroup
	arrived.Add(requests)
	srv, conns := newServer(t, func(_ http.ResponseWriter, r *http.Request) {
		arrived.Done()
		arrived.Wait()
		if r.ProtoMajor != 2 {
			t.Errorf("request over %s, want HTTP/2", r.Proto)
		}
	})
	c := trusting(srv)
	var wg sync.WaitGroup
	for range requests {
		wg.Go(func() { get(t, c, srv.URL) })
	}
	wg.Wait()
	if n := conns.Load(); n != 1 {
		t.Errorf("%d requests opened %d connections, want 1", requests, n)
	}
}

// Every key exchange crypto/tls offers by default is offered still, but no
// P-384 key is made before a server asks for one.
func TestNewKeyExchanges(t *testing.T) {
	hello := func(config *tls.Config) (offered []tls.CurveID) {
		srv := httptest.NewUnstartedServer(http.NotFoundHandler())
		srv.TLS = &tls.Config{GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) {
			offered = h.SupportedCurves
			return nil, nil
		}}
		srv.StartTLS()
		defer srv.Close()
		conn, err := (&tls.Dialer{Config: config}).DialContext(t.Context(), "tcp", srv.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.Close()
		return offered
	}
	config := New(0).Transport.(*http.Transport).TLSClientConfig.Clone()
	config.InsecureSkipVerify = true
	if got, want := hello(config), hello(&tls.Config{InsecureSkipVerify: true}); !slices.Equal(got, want) {
		t.Errorf("offers %v, want crypto/tls's %v", got, want)
	}
}

func TestNewResumesTLS(t *testing.T) {
	srv, conns := newServer(t, func(http.ResponseWriter, *http.Request) {})
	c := trusting(srv)
	get(t, c, srv.URL)
	c.CloseIdleConnections()
	state := get(t, c, srv.URL)
	if state == nil {
		return
	}
	if n := conns.Load(); n != 2 {
		t.Fatalf("%d connections, want a second one", n)
	}
	if !state.DidResume {
		t.Error("the reconnect did a full TLS handshake, want the session resumed")
	}
}

// Requests follow the system's proxy, or the environment's when set.
func TestNewProxy(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://proxy.test:3128")
	tr := New(0).Transport.(*http.Transport)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://music.youtube.com/", nil)
	if err != nil {
		t.Fatal(err)
	}
	if u, err := tr.Proxy(req); err != nil || u == nil || u.Host != "proxy.test:3128" {
		t.Errorf("proxy %v, %v, want HTTPS_PROXY's", u, err)
	}
	req.URL.Host = "127.0.0.1:8080"
	if u, err := tr.Proxy(req); err != nil || u != nil {
		t.Errorf("loopback through %v, %v, want direct", u, err)
	}
}

func TestNewTimeout(t *testing.T) {
	if got := New(time.Second).Timeout; got != time.Second {
		t.Errorf("Timeout = %v, want 1s", got)
	}
	if got := New(0).Timeout; got != 0 {
		t.Errorf("Timeout = %v, want none", got)
	}
}

// A program that put another RoundTripper in http.DefaultTransport still
// gets a Transport of its own, with net/http's defaults.
func TestNewWithoutTheDefaultTransport(t *testing.T) {
	saved := http.DefaultTransport
	http.DefaultTransport = struct{ http.RoundTripper }{saved}
	t.Cleanup(func() { http.DefaultTransport = saved })
	tr, ok := New(0).Transport.(*http.Transport)
	if !ok {
		t.Fatal("no Transport of its own")
	}
	if tr.Proxy == nil || tr.DialContext == nil || !tr.ForceAttemptHTTP2 || tr.TLSHandshakeTimeout == 0 {
		t.Errorf("not net/http's defaults: %+v", tr)
	}
	if tr.MaxConnsPerHost != 1 || tr.IdleConnTimeout != idleTimeout {
		t.Errorf("not tuned: %d connections a host, idle %v", tr.MaxConnsPerHost, tr.IdleConnTimeout)
	}
}
