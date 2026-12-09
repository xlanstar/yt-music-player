package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"yt-music-player/internal/accountcache"
	"yt-music-player/internal/api"
	"yt-music-player/internal/catalog"
	"yt-music-player/locales"

	"github.com/rs/zerolog/log"
)

// maxCredentials caps what login reads: a session's cookies are a few KiB.
const maxCredentials = 64 << 10

// Why login read no credentials. None holds what was read.
var (
	errTooLong      = errors.New("ytm: credentials longer than 64 KiB")
	errNoInput      = errors.New("ytm: no credentials")
	errWindowClosed = errors.New("ytm: the sign-in window closed")
)

// login is `ytm login`: the daemon signs in with the Desktop's sign-in
// window's session or, piped in, a session's cookies (auth.Parse). No flag
// or variable takes them, which shell history, ps or the environment keep;
// no error or log holds them.
func (e *env) login(ctx context.Context) int {
	what := locales.NoticeSignInFailed()
	credentials, err := e.readCredentials(ctx)
	if err != nil {
		log.Debug().Err(err).Msg("ytm: reading credentials")
		switch {
		case errors.Is(err, errTooLong):
			writeLine(e.stderr, locales.CliFailed(what, locales.CliLoginTooLong()))
		case errors.Is(err, errNoInput):
			writeLine(e.stderr, locales.CliFailed(what, locales.CliLoginEmpty()))
		case errors.Is(err, errNoDesktop):
			writeLine(e.stderr, locales.CliFailed(what, locales.CliLoginNoDesktop()))
		case errors.Is(err, errWindowFailed):
			// The Desktop said why.
		case errors.Is(err, errWindowClosed), errors.Is(err, context.Canceled):
			writeLine(e.stderr, locales.CliFailed(what, locales.CliWhyCanceled()))
		default:
			// A read error says nothing of what was read.
			writeLine(e.stderr, locales.CliFailed(what, err.Error()))
		}
		return exitFailed
	}
	c, ok := e.open(ctx, what)
	if !ok {
		return exitFailed
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(ctx, signInTimeout)
	defer cancel()
	account, err := c.SignIn(ctx, credentials)
	switch {
	case errors.Is(err, catalog.ErrInvalidCredentials):
		log.Debug().Err(err).Msg("ytm: sign-in refused")
		if re, ok := errors.AsType[*api.Error](err); ok && re.Detail != "" {
			// Detail is the daemon's, safe to show.
			writeLine(e.stderr, locales.SignInFailedReason(re.Detail))
		}
		writeLine(e.stderr, locales.CliLoginInvalid())
		return exitFailed
	case err != nil:
		return e.fail(what, err)
	}
	e.removeAccountCache()
	writeLine(e.stdout, locales.SignedInAs(accountName(account.Name, account.Handle)))
	return exitOK
}

// removeAccountCache removes the front-ends' copy of the library and
// likes, no longer the signed-in account's, as an open one's session would.
func (e *env) removeAccountCache() {
	if err := accountcache.File(e.paths.AccountCache).Remove(); err != nil {
		log.Debug().Err(err).Msg("ytm: removing the account's cache")
	}
}

// readCredentials gets the credentials: on a terminal from the Desktop's
// sign-in window, from a pipe all of it.
func (e *env) readCredentials(ctx context.Context) (string, error) {
	if !e.isTerminal() {
		return readAll(e.stdin, maxCredentials)
	}
	return e.signInWindow(ctx, func() { writeLine(e.stderr, locales.CliLoginWindow()) })
}

// readAll reads r to its end, at most limit bytes.
func readAll(r io.Reader, limit int) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	switch {
	case err != nil:
		return "", fmt.Errorf("ytm: reading the credentials: %w", err)
	case len(data) > limit:
		return "", errTooLong
	case strings.TrimSpace(string(data)) == "":
		return "", errNoInput
	}
	return string(data), nil
}

// logout is `ytm logout`.
func (e *env) logout(ctx context.Context) int {
	what := locales.NoticeSignOutFailed()
	c, ok := e.open(ctx, what)
	if !ok {
		return exitFailed
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if _, err := c.Call(ctx, api.Call{Method: api.MethodSignOut}); err != nil {
		return e.fail(what, err)
	}
	e.removeAccountCache()
	writeLine(e.stdout, locales.NoticeSignedOut())
	return exitOK
}
