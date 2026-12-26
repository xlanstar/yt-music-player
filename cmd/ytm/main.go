// Command ytm is YT Music Player in the terminal: without arguments the
// player (package tui), otherwise one command to ytmd (docs/daemon.md).
//
// A command connects once and never restarts an older daemon, so that a
// script's `ytm next` never interrupts the music. People read words from
// locales; scripts read status and watch --json, versions and paths, untranslated.
// ytm logs to its own file, never to the terminal, which the TUI owns.
//
// run reaches outside the process only through an env, so tests run
// commands against a fake daemon.
package main

import (
	"context"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"
	"yt-music-player/internal/autostart"
	"yt-music-player/internal/ipc"
	"yt-music-player/internal/logfile"
	"yt-music-player/internal/quiet"
	"yt-music-player/internal/remote"
	"yt-music-player/internal/version"
	"yt-music-player/locales"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"golang.org/x/term"
)

// The exit codes (docs/cli.md#exit-codes).
const (
	exitOK      = 0
	exitFailed  = 1
	exitUsage   = 2
	exitStopped = 3 // status, watch, `daemon status` and `discord status`: no daemon runs
)

// env is what run reads and changes outside itself: main's are the
// process's own, tests' are fakes.
type env struct {
	stdin          io.Reader
	stdout, stderr io.Writer
	// isTerminal reports stdin a terminal.
	isTerminal func() bool
	// signInWindow runs the Desktop's sign-in window and returns the
	// credentials it got (runSignInWindow).
	signInWindow func(ctx context.Context, started func()) (string, error)

	paths ipc.Paths
	// dialer reaches the daemon; its DialOrSpawn starts one through spawn.
	dialer remote.Dialer
	// spawn starts this ytm's own ytmd (`daemon restart`).
	spawn func() error
	// findDaemon returns the path of that ytmd (autostart).
	findDaemon func() (string, error)
	autostart  autostarter
	// version is this ytm's.
	version string
}

// autostarter is package autostart's switch, a fake's in tests.
type autostarter struct {
	enable  func(ytmd string) error
	disable func() error
	status  func() (enabled bool, err error)
	repair  func(ytmd string) error
}

// gcPercent is ytm's GOGC: playing in front, Update runs every second, so
// internal/quiet never frees and the heap sits at its goal
// (docs/performance.md).
const gcPercent = 50

// maxProcs caps ytm's GOMAXPROCS: on 16 cores, 14 more Ps and their
// threads cost ~1.2 MB of footprint; 2 keep Update and Bubble Tea's
// renderer apart (docs/performance.md).
const maxProcs = 2

func main() {
	quiet.Tune(gcPercent, maxProcs)
	os.Exit(mainCode())
}

// mainCode is main without os.Exit, so that deferred calls run.
func mainCode() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	paths, err := ipc.DefaultPaths(version.IsDev(version.Version))
	if err == nil {
		closeLog := startLog(paths)
		defer closeLog()
	} else {
		// Never on the terminal.
		zerolog.SetGlobalLevel(zerolog.Disabled)
	}
	useLanguage()
	if err != nil {
		writeLine(os.Stderr, locales.CliFailed(locales.CliNoPaths(), err.Error()))
		return exitFailed
	}
	return run(ctx, os.Args[1:], processEnv(paths))
}

// processEnv returns the env of this process.
func processEnv(paths ipc.Paths) *env {
	fd := int(os.Stdin.Fd())
	return &env{
		stdin:      os.Stdin,
		stdout:     os.Stdout,
		stderr:     os.Stderr,
		isTerminal: func() bool { return term.IsTerminal(fd) },
		signInWindow: func(ctx context.Context, started func()) (string, error) {
			return runSignInWindow(ctx, os.Stderr, started)
		},
		paths:      paths,
		dialer:     &ipc.Dialer{Socket: paths.Socket, Spawn: ipc.SpawnDaemon},
		spawn:      ipc.SpawnDaemon,
		findDaemon: ipc.FindDaemon,
		autostart: autostarter{
			enable:  autostart.Enable,
			disable: autostart.Disable,
			status:  autostart.Status,
			repair:  autostart.Repair,
		},
		version: version.Version,
	}
}

// startLog sends zerolog to ytm's log file at YT_LOG's level, and returns
// what closes the file.
func startLog(paths ipc.Paths) func() {
	level, levelErr := logfile.Level(os.Getenv("YT_LOG"))
	zerolog.SetGlobalLevel(level)
	w := logfile.New(paths.Log("ytm"))
	logTo(w)
	if levelErr != nil {
		log.Warn().Err(levelErr).Msg("YT_LOG")
	}
	return func() { _ = w.Close() }
}

// run runs the command of args and returns its exit code.
func run(ctx context.Context, args []string, e *env) int {
	if len(args) == 0 {
		defer waitRepair(e.repairAutostart())
		return runTUI(ctx, e)
	}
	name, rest := args[0], args[1:]
	cmd, isKnown := findCommand(name)
	if !cmd.isRepairSkipped {
		defer waitRepair(e.repairAutostart())
	}
	switch {
	case !isKnown:
		writeLine(e.stderr, locales.CliUnknownCommand(name))
		return exitUsage
	case !cmd.hasArgs && len(rest) > 0:
		return e.usage(cmd.name)
	}
	return cmd.run(e, ctx, rest)
}

// waitRepair waits for repaired at the command's end, at most repairWait.
func waitRepair(repaired <-chan struct{}) {
	select {
	case <-repaired:
	case <-time.After(repairWait):
	}
}

// writeLine writes s and a newline to w. A failed write, to a terminal or
// pipe gone, has nobody left to tell.
func writeLine(w io.Writer, s string) { _, _ = io.WriteString(w, s+"\n") }
