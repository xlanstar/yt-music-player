# Commands

- `prek`: the only check needed; it must pass. It also runs `scripts/check-docs.sh` (links, anchors, `AGENTS.md`'s Documentation list, `roadmap/`'s headings), `scripts/check-prose.sh` (short comments and docs), `scripts/check-changelog.sh` and `scripts/check-logs.go`. Once `prek install`ed, it checks each commit, and its message with `scripts/check-commit-msg.sh`.
- `go run ./cmd/ytmd`, then `go run ./cmd/desktop` in another terminal: the Desktop on YouTube Music, signed in from ytmd's Keychain item, playing through the Go engine (`internal/audio`). Front-ends use the ytmd running, else start the one at `YTMD_PATH` or beside themselves; with none, the Desktop shows the banner.
- `-tags placeholder` on both: the offline fake, always signed in, playing silently on a clock; `YT_SOURCE_DELAY=800ms` on its ytmd shows loading states; release builds don't link it. ytmd outlives the front-end, and one already running serves the next run, old code and all: Ctrl+C, `ytm daemon stop` or the app menu's Quit and Stop Playback stops it.
- `YT_LOG=debug|info|warn|error` (default `warn`): `debug` tells why fetches, likes, sign-ins and streams failed.
- ytmd without a window: `go build -o build/dev/ ./cmd/ytmd ./cmd/ytm` once (`-tags placeholder -o build/dev-placeholder/` for the fake), then `build/dev/ytm …` (`help` lists them; none: the TUI), which starts the ytmd beside it; never mix the two directories. Development builds use their own `-dev` socket, state and log.
- `ytm login` on a terminal runs the app at `YT_DESKTOP_PATH` (`go build -o build/dev/desktop ./cmd/desktop`), else the one beside it, for its sign-in window.
- `go tool mygo generate .`: writes `locales/catalog_gen.go` (committed) from `locales/en.json` (the source, with descriptions) and its translations, `zh-Hant.json`, `zh-Hans.json` and `ja.json`, in ICU MessageFormat; `prek` checks it.
- `scripts/fetch-lucide-icons.sh <name>…`: fetches and compresses Lucide icons into `cmd/desktop/icons/`.
- `scripts/render-app-icon.sh`: renders the icon's one source, `assets/icon/icon.svg`, into `resources/icon.png` and `assets/icon/` (PNGs of every size, `.icns`, `.ico`); edit the SVG, never the renders. `scripts/brandkit.py` renders the identity's board and mark into `assets/brand/`; the mark is drawn in four places that change together ([brand.md](brand.md#mark)).
- `scripts/repo-images.sh [-readme] [-website] [-again]`: renders the social preview (uploaded by hand, not committed) and README's top image from `assets/repo-images/` and captures of the placeholder build and its `ytm` in kitty; `-readme` updates `docs/images/`, `-website` the website's images, `-again` reuses the last captures. Run it with `-readme -website` when the window's look changes.
- `cd website && bun run dev`: the website; building, testing and deploying it: [website.md](website.md).
- `scripts/build.sh [mygo build flags]`: the only way to build the app; a bare `go tool mygo build` ships old ytmd and ytm or none. `-skip-dmg` leaves out macOS' disk image, most of a rebuild's time (6 s, 2 without). `scripts/install.sh [-universal]` installs a build on macOS through the release's cask from a local Homebrew tap.
- `scripts/release.sh patch|minor|major` (`patch` on a branch `X.Y` patches an older version), then, after checking the draft, approve the Release workflow's `publish` job, which publishes it and updates Homebrew, winget, apt and dnf ([release.md](release.md)). The version lives only in `mygo.json`. The cask is `packaging/homebrew/yt-music-player.rb`; never edit it in the tap.

## Live checks

Never in CI.

- `go test ./internal/ytmusic/ -run Record -update -v` re-records `testdata/` (`Record/catalog`, `feeds`, `moods`, `lyrics`, `artist`, `suggestions` or `languages` for one part; `YTM_COOKIE=…` with `Record/library` for signed-in, writes nothing).
- `go test ./internal/stream/ -run Live -live -v`.
- `go test -tags audiolive -run Live -v ./internal/audio/` and `go test -tags audiolive -run LiveDaemon -v ./internal/daemon/` play sound.
- `scripts/footprint.sh -daemon` ([Performance](#performance)).
- `TestMPRIS` runs where there is a session bus (`dbus-run-session -- go test -run MPRIS ./internal/audio/`).
- `YTM_KEYCHAIN_TEST=1` for the Keychain.

## Performance

Why and how: [performance.md](performance.md); benchmarks and budgets: [benchmarks.md](benchmarks.md). Each compares with its committed `perf/*-baseline.txt`; a run writes `perf/*-latest.txt` (gitignored).

```sh
scripts/bench.sh [-against <rev>]    # benchmarks; before and after performance-sensitive changes
scripts/footprint.sh [-live]         # memory and frames of the real window (macOS, about 70 s)
scripts/footprint.sh -daemon         # ytmd's memory and wake-ups; a paused ytmd must wake nothing
scripts/binsize.sh [-against <rev>]  # the release binaries' sizes (about 10 s cached)
```
