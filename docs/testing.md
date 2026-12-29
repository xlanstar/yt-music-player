# Testing

The rules every test keeps, and how the Desktop's tests run. `prek` runs every test under the race detector, then the allocation budgets without it ([benchmarks.md](benchmarks.md#budgets)).

## Rules

- No window, no network, no disk cache, no config dir.
- Desktop tests sit on ytmd in the test's process ([Apps on ytmd](#apps-on-ytmd)) and show English; they wait for fetches and ytmd's round trips with `settleLoads`, `answer` or `src.Next` ([Waiting](#waiting)).
- Loader, account, session, playback, job and settings logic is tested in their packages.
- A package whose tests start goroutines checks for leaks ([Goroutine leaks](#goroutine-leaks)).

## Apps on ytmd

Apps sit on ytmd in the test's process (`ytmd_test.go`): a `daemon.Service` over `net.Pipe`, the placeholder's queue, no saved state.

- `testApp(t)`, `sourceApp(t, src)`: the placeholder, or a source of the test's.
- `idleApp(t)`: feeds preloaded.
- `anonApp(t)`: signed out, over `catalogtest.New`; `scriptedApp(t)`: an `anonApp` whose feeds are fetched, so only opened pages ask.
- `accountApp(t)`: over `catalogtest.Accounts`, so ytmd asks first for the account, library and likes.
- `playbackApp(t, res)`: ytmd plays on `audio.Fake`.
- `lookApp(t, prepare)`: settings in a `TempDir`.

Tests show English; `inLanguage(t, "zh-Hant")` switches.

## Waiting

- `newScreen`, `showApp` and `newTester` show an app on a Tester whose builds first run the Client's posts. Other views take `viewTester`, never `ui.NewTester`, and tests that look at pixels `wholeFrame` ([Race detector](#race-detector)).
- `settleLoads` and `busy` wait for fetches, thumbnails, the session and ytmd's round trips (`syncDaemon`, `settled`).
- `answer` waits until ytmd took the reply and the app has it.
- Scripted sources wait drawing frames: `src.Next(t, tt.Frame, …)`, `Take`, `None`. `catalogtest.New(t)` fails the requests still unanswered when `t` ends.
- Motions stand still on a Tester's clock: while one is unfinished, every input and `Frame` draws 20 frames, so `queueApp` lets the page change's motions end first (`settle`).

## Race detector

Every frame of a Tester is rasterized, which the race detector slows most. So under `-race` `viewTester` draws at a tenth of the scale (`raceScale`); layout, in DIPs, stays the same. `wholeFrame` draws the last frame again at scale 1, and later ones too: count builds before it.

The Desktop's tests also run on two Ps (`TestMain`): MyGo's rasterizer, a worker per P up to eight, checks a `sync.Once` for each pixel of an Oklab gradient, an atomic the race detector makes its workers contend on.

They share globals (the theme, the language), so none is parallel; the hook, `scripts/test-race.sh`, splits them between processes instead, one per two cores: about 1.5 min for every package on 16.

CI splits them into four jobs too: every fourth of the Desktop's tests each, the other packages in the first. A checkout's files take mtimes from their contents, so Go reuses main's test results for packages a change leaves alone.

Building MyGo without the detector (`-gcflags=…=-race=false`) runs the Desktop's tests in a third of the time, but reports races that are not: memory MyGo writes unseen keeps an earlier owner's accesses.

## Golden files

The TUI's screens are golden files in `internal/tui/testdata/`, and `cmd/ytm/testdata/` holds the commands' JSON: `status.json` (`ytm watch --json`'s first line too), `search.json` and `lyrics.json`. `-update` rewrites them (`go test ./internal/tui/ -update`).

## Goroutine leaks

A package whose tests start goroutines ends its `TestMain` with `os.Exit(leakcheck.Run(m))`: one left blocked for good (Go's `goroutineleak` profile) fails it.
