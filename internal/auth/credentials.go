// Package auth signs InnerTube requests with the cookies of a session
// signed in to YouTube Music, as a front-end's sign-in window or a
// browser has them (ytmusicapi's browser auth), and keeps them across
// launches.
//
// Credentials are secrets: never log them or put them in an error.
package auth

import (
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // SAPISIDHASH is SHA-1, see SAPISIDHash
	"encoding/hex"
	"encoding/json/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
	"yt-music-player/internal/catalog"
)

// defaultOrigin signs SAPISIDHASH for requests without an Origin header.
const defaultOrigin = "https://music.youtube.com"

// ErrInvalid is returned for input that holds no usable session cookie. It
// wraps catalog.ErrInvalidCredentials, which processes without auth check.
var ErrInvalid error = invalidError{}

type invalidError struct{}

func (invalidError) Error() string {
	return "auth: no SAPISID cookie: the session is not signed in to YouTube Music"
}

func (invalidError) Unwrap() error { return catalog.ErrInvalidCredentials }

// The headers of credentials besides Cookie and X-Goog-AuthUser, which
// Parse finds as the others and older versions skip. A sign-in window's
// JSON (cmd/desktop, signInCredentials) names them so too.
const (
	// idHeader holds a sign-in's ID in Secret.
	idHeader = "Sign-In-ID"
	// visitorHeader is the session's visitorData, sent as is.
	visitorHeader = "X-Goog-Visitor-Id"
	// userHeader is the account the session chose, from its DATASYNC_ID,
	// for InnerTube's context.user.onBehalfOfUser.
	userHeader = "On-Behalf-Of-User"
)

// Credentials are a signed-in session's cookies. The zero value is none.
type Credentials struct {
	cookie  string
	sapisid string
	// authUser picks the account among those signed in to the session.
	authUser string
	// visitorID and user are the session's, "" when unknown.
	visitorID string
	user      string
	// id tells the sign-in from others (ID).
	id string
}

// fields are what Parse finds before checking it.
type fields struct {
	cookie, authUser, visitorID, user, id string
}

// Parse reads credentials leniently: a JSON object of headers (a sign-in
// window's, ytmusicapi's browser.json), a Cookie header, with its name or
// not, or devtools' block of request headers (or curl's "-H" arguments).
// Without X-Goog-AuthUser the session's first account is used.
func Parse(pasted string) (Credentials, error) {
	pasted = strings.TrimSpace(strings.TrimPrefix(pasted, "\ufeff"))
	f, found := fromJSON(pasted)
	if !found {
		f, found = fromHeaders(pasted)
	}
	if !found {
		f.cookie = unquote(pasted)
		if name, value, ok := strings.Cut(f.cookie, ":"); ok && strings.EqualFold(strings.TrimSpace(name), "cookie") {
			f.cookie = value
		}
	}
	c, err := newCredentials(f.cookie, f.authUser)
	if err != nil {
		return Credentials{}, err
	}
	c.visitorID, c.user, c.id = headerValue(f.visitorID), headerValue(f.user), headerValue(f.id)
	return c, nil
}

// headerValue is s trimmed, or "" when it would corrupt a header.
func headerValue(s string) string {
	s = strings.TrimSpace(s)
	if !validValue(s) {
		return ""
	}
	return s
}

func newCredentials(cookie, authUser string) (Credentials, error) {
	// One Builder: a string per pair, then their join, took about one
	// allocation a cookie (BenchmarkParse).
	var pairs strings.Builder
	pairs.Grow(len(cookie) + strings.Count(cookie, ";"))
	jar := map[string]string{}
	for part := range strings.SplitSeq(cookie, ";") {
		name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok || !validName(name) || !validValue(value) {
			continue
		}
		if _, isDup := jar[name]; isDup {
			continue
		}
		jar[name] = value
		if pairs.Len() > 0 {
			pairs.WriteString("; ")
		}
		pairs.WriteString(name)
		pairs.WriteByte('=')
		pairs.WriteString(value)
	}
	// ytmusicapi signs with __Secure-3PAPISID; browsers set both to the
	// same value, and either alone signs requests.
	sapisid := jar["__Secure-3PAPISID"]
	if sapisid == "" {
		sapisid = jar["SAPISID"]
	}
	if sapisid == "" {
		return Credentials{}, ErrInvalid
	}
	return Credentials{cookie: pairs.String(), sapisid: sapisid, authUser: cleanAuthUser(authUser)}, nil
}

// cleanAuthUser returns authUser as a plain account index, "0" (the
// browser's first account) when it is not one.
func cleanAuthUser(authUser string) string {
	index, err := strconv.Atoi(strings.TrimSpace(authUser))
	if err != nil || index < 0 || index >= 100 {
		return "0"
	}
	return strconv.Itoa(index)
}

// fromJSON reads a JSON object of headers.
func fromJSON(s string) (f fields, ok bool) {
	if !strings.HasPrefix(s, "{") {
		return fields{}, false
	}
	var headers map[string]any
	if json.Unmarshal([]byte(s), &headers) != nil {
		return fields{}, false
	}
	for name, v := range headers {
		if n, isNumber := v.(float64); isNumber {
			v = strconv.Itoa(int(n))
		}
		value, _ := v.(string)
		f.set(name, value)
	}
	return f, f.cookie != ""
}

// set keeps value when name is a header of credentials.
func (f *fields) set(name, value string) {
	// EqualFold rather than ToLower, which copies every Title-Case name.
	switch {
	case strings.EqualFold(name, "cookie"):
		f.cookie = value
	case strings.EqualFold(name, "x-goog-authuser"):
		f.authUser = value
	case strings.EqualFold(name, visitorHeader):
		f.visitorID = value
	case strings.EqualFold(name, userHeader):
		f.user = value
	case strings.EqualFold(name, idHeader):
		f.id = value
	}
}

// fromHeaders finds the headers of credentials in a block of headers.
// Chrome may copy a name and its value on separate lines, with or without
// a colon after the name: pendingName holds the name until its value. A
// Cookie header wrapped over lines goes on at each line of cookies after it.
func fromHeaders(block string) (f fields, ok bool) {
	var pendingName string
	var isInCookie bool
	for line := range strings.Lines(block) {
		line = curlHeader(strings.TrimSpace(line))
		if line == "" {
			continue
		}
		name, value, hasColon := strings.Cut(line, ":")
		name = strings.TrimSpace(name)
		switch {
		case pendingName != "" && (!hasColon || !validName(name)):
			name, value, pendingName = pendingName, line, ""
		case isInCookie && isCookiePair(line):
			f.cookie += " " + line
			continue
		case hasColon && strings.TrimSpace(value) == "" && validName(name):
			pendingName = name
			continue
		case !hasColon && validName(line):
			pendingName = line
			continue
		case !hasColon || name == "":
			// HTTP/2 pseudo-headers (":authority: …") and other lines.
			pendingName = ""
			isInCookie = false
			continue
		default:
			pendingName = ""
		}
		f.set(name, strings.TrimSpace(value))
		isInCookie = strings.EqualFold(name, "cookie")
	}
	return f, f.cookie != ""
}

// isCookiePair reports whether line starts like a cookie, "name=value".
func isCookiePair(line string) bool {
	name, _, ok := strings.Cut(line, "=")
	return ok && validName(strings.TrimSpace(name))
}

// curlHeader turns a curl argument line ("-H 'cookie: …' \" or "-b '…'")
// into a header line; other lines come back unchanged.
func curlHeader(line string) string {
	line = strings.TrimSpace(strings.TrimSuffix(line, "\\"))
	for _, flag := range []string{"-H ", "--header "} {
		if rest, ok := strings.CutPrefix(line, flag); ok {
			return unquote(rest)
		}
	}
	for _, flag := range []string{"-b ", "--cookie "} {
		if rest, ok := strings.CutPrefix(line, flag); ok {
			return "cookie: " + unquote(rest)
		}
	}
	return line
}

// unquote strips one pair of shell quotes.
func unquote(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "$") // Chrome's Bash copy quotes as $'…'.
	if len(s) >= 2 && (s[0] == '\'' || s[0] == '"') && s[len(s)-1] == s[0] {
		s = s[1 : len(s)-1]
	}
	return s
}

// validName reports whether s is an HTTP token, as header and cookie names are.
func validName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r <= ' ' || r >= 0x7f || strings.ContainsRune(`"(),/:;<=>?@[\]{}`, r) {
			return false
		}
	}
	return true
}

// validValue rejects what would corrupt the Cookie header, like line
// breaks from a sloppy paste.
func validValue(s string) bool {
	for _, r := range s {
		if r < ' ' || r == 0x7f || r == ';' {
			return false
		}
	}
	return true
}

// IsZero reports whether c holds no credentials.
func (c Credentials) IsZero() bool { return c.sapisid == "" }

// String redacts the credentials so printing them by mistake leaks nothing.
func (c Credentials) String() string {
	if c.IsZero() {
		return "auth.Credentials{}"
	}
	return "auth.Credentials{redacted}"
}

// GoString redacts %#v too.
func (c Credentials) GoString() string { return c.String() }

// Secret encodes the credentials, and their ID, for a Store; Parse reads
// it back. Never log it.
func (c Credentials) Secret() string {
	if c.IsZero() {
		return ""
	}
	var b strings.Builder
	b.WriteString("X-Goog-AuthUser: " + c.authUser + "\nCookie: " + c.cookie + "\n")
	for _, h := range [...]struct{ name, value string }{
		{visitorHeader, c.visitorID}, {userHeader, c.user}, {idHeader, c.id},
	} {
		if h.value != "" {
			b.WriteString(h.name + ": " + h.value + "\n")
		}
	}
	return b.String()
}

// ID tells this sign-in from others, the same cookies' again too: random,
// never derived from them; "" for credentials stored before IDs.
func (c Credentials) ID() string { return c.id }

// OnBehalfOfUser is the account the session chose, for InnerTube's
// context.user.onBehalfOfUser; "" for the session's own.
func (c Credentials) OnBehalfOfUser() string { return c.user }

// WithNewID returns c with an ID of its own, for a sign-in.
func (c Credentials) WithNewID() Credentials {
	c.id = rand.Text()
	return c
}

// Decorator returns a request signer for innertube's Auth. now stamps
// SAPISIDHASH; nil means time.Now.
func (c Credentials) Decorator(now func() time.Time) func(*http.Request) error {
	if now == nil {
		now = time.Now
	}
	// Built once per sign-in, not per request; read-only after, so
	// concurrent requests may share it.
	userNames := cookieNames(c.cookie)
	return func(r *http.Request) error {
		if c.IsZero() {
			return ErrInvalid
		}
		origin := r.Header.Get("Origin")
		if origin == "" {
			origin = defaultOrigin
		}
		r.Header.Set("Cookie", mergeCookies(c.cookie, userNames, r.Header.Get("Cookie")))
		r.Header.Set("Authorization", SAPISIDHash(c.sapisid, origin, now()))
		r.Header.Set("X-Origin", origin)
		r.Header.Set("X-Goog-AuthUser", c.authUser)
		if c.visitorID != "" {
			r.Header.Set(visitorHeader, c.visitorID)
		}
		return nil
	}
}

// SAPISIDHash is the Authorization header Google's web apps send:
// "SAPISIDHASH <ts>_<sha1(ts SAPISID origin)>".
func SAPISIDHash(sapisid, origin string, now time.Time) string {
	// Every request signs: with stack buffers only the returned string
	// allocates, where concatenating made 5 (BenchmarkSAPISIDHash).
	var tsBuf [20]byte
	ts := strconv.AppendInt(tsBuf[:0], now.Unix(), 10)
	in := make([]byte, 0, 256)
	in = append(append(append(append(append(in, ts...), ' '), sapisid...), ' '), origin...)
	// SHA-1 because Google defines the hash so; it proves the request
	// knows SAPISID, it protects nothing.
	sum := sha1.Sum(in) //nolint:gosec // see above
	out := make([]byte, 0, len("SAPISIDHASH ")+len(tsBuf)+len("_")+2*sha1.Size)
	out = append(append(append(out, "SAPISIDHASH "...), ts...), '_')
	return string(hex.AppendEncode(out, sum[:]))
}

// mergeCookies keeps the transport's cookies (like the consent cookie)
// unless the user's session has one of the same name. userNames is
// cookieNames(user).
func mergeCookies(user string, userNames map[string]bool, existing string) string {
	if existing == "" {
		return user
	}
	// Grown at the first cookie kept, so keeping none allocates nothing.
	var merged strings.Builder
	for part := range strings.SplitSeq(existing, ";") {
		part = strings.TrimSpace(part)
		name, _, _ := strings.Cut(part, "=")
		if part == "" || userNames[name] {
			continue
		}
		if merged.Len() == 0 {
			merged.Grow(len(user) + len("; ") + len(existing))
			merged.WriteString(user)
		}
		merged.WriteString("; ")
		merged.WriteString(part)
	}
	if merged.Len() == 0 {
		return user
	}
	return merged.String()
}

func cookieNames(cookie string) map[string]bool {
	names := map[string]bool{}
	for part := range strings.SplitSeq(cookie, ";") {
		name, _, _ := strings.Cut(strings.TrimSpace(part), "=")
		names[name] = true
	}
	return names
}
