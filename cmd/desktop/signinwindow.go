package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
	"yt-music-player/locales"

	"github.com/egoist/mygo"
	"github.com/rs/zerolog/log"
)

// The sign-in window shows Google's sign-in in a web view of its own,
// whose session's cookies, once on YouTube Music, are what ytmd signs in
// with (docs/architecture.md#the-desktop). As Metrolist and Echo sign in.
const (
	signInURL = "https://accounts.google.com/ServiceLogin?continue=https%3A%2F%2Fmusic.youtube.com"
	musicHost = "music.youtube.com"
)

// signInUserAgent is a browser's of the web view's engine: Google refuses
// to sign in a web view that names none.
var signInUserAgent = func() string {
	switch runtime.GOOS {
	case "darwin":
		return "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) " +
			"Version/26.0 Safari/605.1.15"
	case "windows":
		return "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) " +
			"Chrome/131.0.0.0 Safari/537.36"
	}
	return "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
}()

// errNoWebView is what opening the window fails with where the system has
// no web view: Linux without WebKitGTK, Windows without WebView2.
var errNoWebView = errors.New("desktop: no web view to sign in with")

// ytConfigScript reads what the YouTube Music page knows of its session.
const ytConfigScript = `(() => {
	const get = (k) => String(globalThis.ytcfg?.get?.(k) ?? globalThis.yt?.config_?.[k] ?? "");
	return {visitorData: get("VISITOR_DATA"), dataSyncId: get("DATASYNC_ID"), sessionIndex: get("SESSION_INDEX")};
})()`

// ytConfig is ytConfigScript's answer.
type ytConfig struct {
	VisitorData  string `json:"visitorData"`
	DataSyncID   string `json:"dataSyncId"`
	SessionIndex string `json:"sessionIndex"`
}

// harvestTimeout bounds reading a page that never answers.
const harvestTimeout = 10 * time.Second

// signInWindow opens the window, one at a time. Main thread only.
type signInWindow struct{ w *mygo.Window }

// open shows the window, or brings the open one forward. done gets the
// session's credentials once, off the main thread, then the window
// closes; it never runs when the user closes the window first.
func (s *signInWindow) open(done func(credentials string)) error {
	if s.w != nil {
		s.w.Show()
		s.w.Focus()
		return nil
	}
	w, err := newSignInWindow(done)
	if err != nil {
		return err
	}
	s.w = w
	w.OnClosed(func() { s.w = nil })
	return nil
}

func newSignInWindow(done func(credentials string)) (*mygo.Window, error) {
	if !mygo.WebViewAvailable() {
		return nil, errNoWebView
	}
	// Ephemeral: it starts with no one signed in, and its cookies go with
	// the window, which keeps no copy of the credentials ytmd stores.
	session := mygo.NewEphemeralSession()
	w := mygo.NewWindow(mygo.WindowOptions{
		Title: locales.SignInTitle(), URL: signInURL,
		Width: 480, Height: 680, MinWidth: 380, MinHeight: 520,
		Page: mygo.PageOptions{Session: session, UserAgent: signInUserAgent},
	})
	// Not the app's menu bar (Linux, Windows): its Quit would quit the app.
	w.SetMenu(mygo.NewMenu(nil))
	page := w.Page()
	page.OnPageTitleUpdated(func(e *mygo.TitleEvent) { e.PreventDefault() })
	page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		// Redirects and scripts go where they go; the user's own links
		// off the sign-in, which has no way back, open in the browser.
		if e.UserInitiated && !isSignInURL(e.URL) {
			e.PreventDefault()
			go openExternal(e.URL)
		}
	})
	page.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
		if isSignInURL(req.URL) {
			// Sign-in steps that open a window stay in this one.
			go func() { _ = page.LoadURL(req.URL) }()
		} else {
			go openExternal(req.URL)
		}
		return nil
	})
	var isDone atomic.Bool
	page.OnDidFinishLoad(func() {
		go func() {
			credentials, ok := harvest(page, session)
			if ok && isDone.CompareAndSwap(false, true) {
				done(credentials)
				w.Close()
			}
		}()
	})
	return w, nil
}

// harvest reads the page's session once it is signed in to YouTube Music.
func harvest(page *mygo.Page, session *mygo.Session) (string, bool) {
	if !isMusicURL(page.URL()) {
		return "", false
	}
	cookies, err := session.Cookies.List(mygo.CookieFilter{URL: "https://" + musicHost})
	if err != nil {
		log.Debug().Err(err).Msg("sign-in window: listing cookies")
		return "", false
	}
	if !isSignedIn(cookies) {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), harvestTimeout)
	defer cancel()
	var cfg ytConfig
	if v, err := page.EvalContext(ctx, ytConfigScript); err != nil {
		// The cookies sign in without it.
		log.Debug().Err(err).Msg("sign-in window: reading the page's config")
	} else if m, ok := v.(map[string]any); ok {
		cfg.VisitorData, _ = m["visitorData"].(string)
		cfg.DataSyncID, _ = m["dataSyncId"].(string)
		cfg.SessionIndex, _ = m["sessionIndex"].(string)
	}
	return signInCredentials(cookies, cfg), true
}

// signInArg runs the Desktop as `ytm login` does: the sign-in window
// alone, the credentials written to stdout, which ytm reads from a pipe.
const signInArg = "--sign-in"

// runSignIn is the Desktop run with signInArg. It exits 0 with nothing
// written when the user closes the window first.
func runSignIn() int {
	var code atomic.Int32
	var window signInWindow
	mygo.App.WhenReady(func() {
		err := window.open(func(credentials string) {
			if _, err := os.Stdout.WriteString(credentials); err != nil {
				code.Store(1)
			}
			mygo.App.Quit()
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, locales.CliFailed(locales.NoticeSignInFailed(), signInError(err)))
			code.Store(1)
			mygo.App.Quit()
			return
		}
		window.w.OnClosed(mygo.App.Quit)
		mygo.App.Focus()
	})
	if err := mygo.App.Run(); err != nil {
		log.Error().Err(err).Msg("run")
		return 1
	}
	return int(code.Load())
}

// signInError says why the window could not open, in the user's words.
func signInError(err error) string {
	if !errors.Is(err, errNoWebView) {
		return err.Error()
	}
	switch runtime.GOOS {
	case "windows":
		return locales.SignInNeedsWebView("Microsoft Edge WebView2")
	case "linux":
		return locales.SignInNeedsWebView("WebKitGTK (webkit2gtk-4.1)")
	}
	return locales.SignInNeedsWebView("WebKit")
}

func openExternal(rawURL string) {
	if err := mygo.Shell.OpenExternal(rawURL); err != nil {
		log.Debug().Err(err).Msg("sign-in window: opening a link in the browser")
	}
}

// isSignInURL reports an https URL of the sign-in: Google's accounts, in
// its countries' domains too (accounts.google.de, accounts.google.com.tw),
// and YouTube's.
func isSignInURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" {
		return false
	}
	host := u.Hostname()
	if host == "youtube.com" || strings.HasSuffix(host, ".youtube.com") {
		return true
	}
	country, ok := strings.CutPrefix(host, "accounts.google.")
	if !ok {
		return false
	}
	switch first, second, isTwo := strings.Cut(country, "."); {
	case !isTwo:
		return first == "com" || len(first) == 2
	default:
		return (first == "com" || first == "co") && len(second) == 2 && !strings.Contains(second, ".")
	}
}

func isMusicURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	return err == nil && u.Scheme == "https" && u.Hostname() == musicHost
}

// isSignedIn reports a cookie that signs requests (auth's SAPISID).
func isSignedIn(cookies []mygo.Cookie) bool {
	for _, c := range cookies {
		if (c.Name == "SAPISID" || c.Name == "__Secure-3PAPISID") && c.Value != "" {
			return true
		}
	}
	return false
}

// signInCredentials encodes a session as ytmd's sign-in reads it: a JSON
// object of headers, as ytmusicapi's browser.json (internal/auth, Parse).
func signInCredentials(cookies []mygo.Cookie, cfg ytConfig) string {
	var header strings.Builder
	seen := map[string]bool{}
	for _, c := range cookies {
		if c.Name == "" || seen[c.Name] {
			continue
		}
		seen[c.Name] = true
		if header.Len() > 0 {
			header.WriteString("; ")
		}
		header.WriteString(c.Name + "=" + c.Value)
	}
	data, _ := json.Marshal(struct {
		Cookie    string `json:"cookie"`
		AuthUser  string `json:"x-goog-authuser,omitzero"`
		VisitorID string `json:"x-goog-visitor-id,omitzero"`
		User      string `json:"on-behalf-of-user,omitzero"`
	}{header.String(), cfg.SessionIndex, cfg.VisitorData, onBehalfOfUser(cfg.DataSyncID)})
	return string(data)
}

// onBehalfOfUser is the account a DATASYNC_ID names: "<page>||<user>" for
// a brand account, "<user>||" for the account itself.
func onBehalfOfUser(dataSyncID string) string {
	id, rest, _ := strings.Cut(strings.TrimSpace(dataSyncID), "||")
	if id = strings.TrimSpace(id); id != "" {
		return id
	}
	return strings.TrimSpace(rest)
}
