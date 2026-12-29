# Performance

The rules, why they are what they are, and how to measure.

## Rules

- Idle means no frames: no endless animations; animations while playing stop when unfocused or hidden ([Memory on macOS](#memory-on-macos)).
- No tickers (`time.NewTicker`, `time.Tick`; golangci's forbidigo): wait on an event, or arm a one-shot timer only while needed.
- Round images with `ui.Image(...).Radius()` ([Drawing](#drawing)).
- Hover motion is an `AnimatePose`, whose frames only paint, where nothing inside clips: no `Transform`/`Scale`/`AnimatePose` on, or inside a rounded `Clip` around, anything that clips (painted covers but dots and stripes: `cover.clips`).
- Key elements by string or int; box keys used every build once.
- Don't remake per build what changes rarely: memoize it in `a.memo`; never copy a playlist's songs per build.
- JSON keeps encoding/json/v2's defaults; an option only for a need a test or file format shows ([JSON](#json)).
- Run `scripts/bench.sh` before and after performance-sensitive changes (`-against <rev>` does both: [benchmarks.md](benchmarks.md#comparing-time)).
- Analyze binary size with `gsa` first: text or filtered JSON, not full symbol dumps or custom parsers ([benchmarks.md](benchmarks.md#attribution-with-gsa)).

## Measuring

- `go test -run '^$' -bench Pages ./cmd/desktop`: per-page time, view builds, bytes and allocs per frame, the heap a page retains, plus playing and 2000-song cases (`bench_test.go`). Add `-v` with `MYGO_FRAME_STATS=all` for build/layout/paint per frame; the same variable logs real frames in `go run ./cmd/desktop`.
- `go test -run '^$' -bench Interactions ./cmd/desktop`: hover, scroll, typing and tab switches. Its ns/op is mostly the Tester rasterizing damage in software, so compare allocs and builds. The Tester builds every frame, so builds/op don't show a pose's paint-only frames; its clock stands still between ops, so a motion settles its 20 frames at the input's instant.
- `go run -tags memprof ./cmd/desktop` (`harness_memprof.go`; add `placeholder` for the offline fake), with a ytmd of the same tags running (`go run [-tags placeholder] ./cmd/ytmd`), serves pprof on `127.0.0.1:6061`, ytmd left out; `YT_HARNESS=1` also drives every page. Two builds at once need their own `YT_PPROF_ADDR`, or one's harness drives the other's app.
- `go build -tags memprof -o build/dev/ ./cmd/ytmd ./cmd/ytm` (`cmd/ytmd/memprof.go`) makes a ytmd that serves pprof on `127.0.0.1:6062` (`YTMD_PPROF_ADDR`), and at `/debug/metrics` every `runtime/metrics` value, which split the runtime's own memory (stacks, GC metadata, fragmentation) where MemStats lumps it. `GODEBUG=memprofilerate=1` on it makes heap profiles exact rather than sampled every 512 KB. Release builds link no profiler (`TestDeps`).
- Memory: `footprint -p <pid>` (Activity Monitor's number). `scripts/footprint.sh` (`harness_footprint.go`, about 70 s) measures the next section's numbers in the real window, over a development ytmd it builds; `-live` uses the account. A phase the window was not right for (macOS keeps the focus with the app in front: click the window) is `invalid` and fails the run.
- `scripts/footprint.sh -daemon` measures ytmd alone in a home of its own, placeholder (`-live`: real, signed out): footprint, RSS and idle wake-ups idle, playing, in a song's last seconds (`ytmd-ending`), paused, paused past the stream's release a minute in (`ytmd-released`), and after a Desktop toured every page through it. A paused phase that wakes fails the run.
- Two forced GCs first (a `footprint` build's SIGUSR1) put the runtime's first collections (~1.6 MB) in every phase. Only `-live` holds a stream to release: the placeholder's engine is a fake on a clock, so its `ytmd-released` reads as paused.
- Placeholder runs of `scripts/footprint.sh [-daemon]` compare with `perf/footprint-baseline.txt` and `perf/footprint-daemon-baseline.txt`; `-update` replaces one.
- Benchmarks and allocation budgets: `docs/benchmarks.md`.
- No PGO (`default.pgo`): a CPU profile of three placeholder `YT_HARNESS=1` tours spends about 90% in Metal and other C calls. Built with it, Pages, Interactions and Memo moved +0.06% geomean (10 interleaved runs, M4 Max, Go 1.27.2): 1–2% faster on 8 of 19 pages, 0.5–3% slower on 5 other benchmarks, allocations unchanged, +49 KB of binary.

## Struct layout

- Group small fields and move trailing zero-size fields forward; verify savings with `unsafe.Sizeof`.
- Audit with `fieldalignment -json ./...`, including build tags and target platforms. Prefer size savings over pointer-prefix-only reordering.
- Preserve CLI JSON order and frozen old-peer types; gob reordering must still pass the bootstrap test.

## Memory on macOS

Numbers from `scripts/footprint.sh` (`perf/footprint-baseline.txt`: M4 Max, 1360×860 window, placeholder catalog), but for thumbnails.

- Any frame makes Metal hold ~270 MB for ~1 s ("Owned physical footprint (unmapped) (graphics)", ~250 MB of it): the GPU driver's, for any GPU work (a render pass ~230 MB, a blit ~160), in a bare Metal app too, whatever the layer's settings. So idle means no frames.
- Playing draws one frame per shown step, 15 a second while the playing song's equalizer shows (`eqStep`, focused only): ~350 MB focused, ~140 MB on average unfocused (5 s; the driver's memory goes ~1 s after a frame), ~75 MB out of sight; paused and idle draw none, ~65 MB.
- A frame that only paints costs ~3 ms of CPU, nine tenths of it Metal's, however little it draws: the equalizer at 30 frames a second took 90 ms a second and 2000 wake-ups, at 15 it takes 45 and 1000, without one playing takes 6 and 70.
- `MYGO_GPU=0`, MyGo's CPU renderer, plays in 88 MB but draws the whole window each frame on macOS: ~500 ms of CPU a second with the equalizer at 30 frames, ~25 without.
- While the Lyrics tab shows timed lyrics, playing also draws a frame as each line starts, unfocused too (the user reads them beside another window), then its motion: 24 frames a line in all. A line scrolled away asks for one frame, `lyricsResume` after the last scroll, to glide back.
- Cover view draws what the pages do: a frame per shown step, 24 a lyric line, a song change's color ease. The pages build hidden behind it, keeping their state, so a steady frame costs about what the page's does (`frameBudgets`: `Cover` over Home), and its cards' covers stay in `artwork`'s memory only within its budget.
- Lyrics view shows no position, so it draws no step: only a lyric line's 24 frames, none paused or for untimed lyrics. The pages build hidden behind it too, without the panel (`frameBudgets`: `LyricsView`).
- Lyrics come as songs play, about 5 KB of heap for 60 lines: the loader keeps the last 16 songs' (`keptLyrics`), not a day's ~2 MB.
- Steps longer than the hold cost more CPU: a frame after the release takes ~10 ms against ~1.
- Thumbnails' cost is mostly decoded pixels in the Go heap. `internal/artwork` keeps a 32 MB memory LRU (images shown in the last two frames stay) and a 128 MB disk cache.
- A card loads its cover near the view (`coverMargin`); farther, it shows one memory has (`Peek`), so a page gone back to draws its covers at once.
- So a real Home of ~70 covers keeps 5 MB of them, not 30: idle ~96 → 66 MB, after a tour of pages ~117 → 88. A mood's 300 cards would take 184 MB (`Mood/Feed`).
- Their pixels stay in the Go heap (no `Bitmap.ReleasePixels`): MyGo frees every texture 2 s after a frame, so the next would decode each cover shown again on the UI thread, every 5 s playing unfocused.
- MyGo's states keep the elements of up to 10 pages left (`Router`), bitmaps included: the Desktop empties each evicted cover's bitmap (`releaseBitmap`). Playlists after a Home of ~90 covers, all loaded, kept 45 MB, not 61–77.
- Covers memory evicted come back from the disk cache on artwork's workers: a page of 20 at 352 px in ~15 ms, 2.8 ms to decode each (`BenchmarkRevisit`). A List builds 2 rows past each edge, so a row's covers start loading before it scrolls in.
- `artwork` fetches Google's covers as WebP at the host's default quality, in the Desktop and ytm: sharper than their "l90" JPEG and 30–45% smaller up to 544 px, for 1.3–2.5× the decode time, off the UI thread. `Decode` expands x/image/webp's limited-range YCbCr, else ~8 levels washed out. Video stills stay JPEG: `vi_webp` saves ~17%, and signed crops can't change.
- `artwork` scales a cover from the decoder's pixels, a row at a time, with a box filter that counts every pixel once: a 1200 px JPEG shown at 352 allocates 2.7 MB, against 9.9 for a copy of it whole, halved, then bilinear (x/image/draw, 150 KB of binary).
- The Go heap grows by GOGC percent of what is live before a GC, and the scavenger returns free pages over minutes: `internal/quiet` runs `debug.FreeOSMemory` (0.6–5 ms, off the UI thread) after 3 s without a build, if the heap allocated 1 MB since. With thumbnails, idle ~96 → 77 MB, after every page ~121 → 96 MB.
- The Desktop's GOGC is 50 (`cmd/desktop/main.go`), as [ytmd's](#the-background-player): loading Home's feed and a library page, ~130 covers, the heap peaks at ~83 MB, not ~115, for twice the GCs (0.16 s of GC CPU, not 0.08) and the same frame times.
- Its GOMAXPROCS stays Go's: capped at 4, the covers' decoders starve, and the same loads take ~300 frames, not ~160.
- The app runs with libmalloc's `MallocSpaceEfficient=1` (`LSEnvironment` in `mygo.json`, which `go run` and a bare binary miss), against the system frameworks' ~6 MB of fragments in the default malloc zone: idle 70 → 66 MB, paused 70 → 64, after every page 78 → 70, the same frame times. ytmd gets it however started (`ipc.Spawn`, the LaunchAgent).

## The background player

Numbers from `scripts/footprint.sh -daemon` (`perf/footprint-daemon-baseline.txt`: M4 Max, a placeholder ytmd, whose engine is a fake on a clock).

- ytmd's footprint: ~6.4 MB idle (RSS ~12.0 MB), ~6.6 MB playing, ~6.9 in a song's last seconds, ~7.2 paused, ~8.0 after a Desktop toured every page (RSS ~13.9). A real engine adds what a stream holds (below) and the system's audio output, closed as a pause is heard. The window's numbers above hold no player.
- A real ytmd (`-daemon -live`): ~7.4 MB idle, ~13.9 MB playing, ~15.4 in a song's last seconds, the next prepared, ~13.7 paused, ~12.7 past the stream's release (RSS ~45 MB, ~32 MB of it frameworks' shared pages). The Go runtime holds about half the footprint ("Untagged"), CoreAudio's malloc and the frameworks' dirty data most of the rest.
- `MallocSpaceEfficient=1` ([above](#memory-on-macos)) packs that malloc: ~0.5 MB less idle and ~1.7 MB less playing and paused, for the same CPU; a placeholder ytmd 0.1–0.5 MB less.
- A front-end shows the library and likes it kept on disk (`accountcache`; 1.8 MB for 5000 liked) as soon as ytmd tells who is signed in, read in 4 ms off the UI thread, then the fetch's: 5000 liked take about 50 requests.
- ytmd keeps its queue's songs, never the library or likes, which each front-end fetches through it and keeps: 5000 liked cost ytmd nothing and a front-end 1.9 MB (`TestBudgetLiveLikes`, `daemon` and `session`).
- A queue replaced leaves the catalog and its index sized for the new songs, not both; the player's arrays too, for a list a quarter as long or less.
- A 5000-song queue takes ytmd 1.8 MB (`TestBudgetLiveQueue`, `TestBudgetLiveRestored`): its songs share each artist, artist ID, album and cover they repeat (`catalog.ShareStrings`, 0.5 MB), the player their IDs (`catalog.ShareIDs`); what subscribers were told of the queue is a count of the catalog's first songs (`Add` appends new ones), not sets of its IDs (0.4 MB).
- The resolver keeps each song's stream until an hour before its URL expires, about 5 hours: 1.6 KB a song, not 2.0, the URL most of it, as a client's songs share one Header (`TestBudgetLiveCache`).
- gob keeps a connection's buffer as large as the largest frame it sent, as long as the front-end stays, so lists go in frames of 256 items at most ([docs/daemon.md](daemon.md#protocol)): a connection keeps 155 KB, not 1.42 MB, after a snapshot of 5000 queued or a reply of 5000 songs (`TestBudgetLiveConn`, `TestBudgetLiveReply`).
- A call's songs go in parts too, gob's reader keeping the last frame it read until the next: after 5000 songs played, ytmd keeps 122 KB, not 1214, and the front-end 160, not 1427 (`TestBudgetLiveCall`).
- Idle, a connection's two ends keep about 145 KB, each gob decoder, which compiles the whole Frame, about 48 of it: socket buffers are 512 B (a State event is 39), and the frame queues grow with bursts rather than to their 128 up front, which took 185 (`TestBudgetLiveIdle`).
- Paused, ytmd wakes nothing (0 idle wake-ups over 10 s, a TUI connected): state goes out on changes; the save 2 s after a change, the stream's release a minute paused (`internal/playback`) and the heap's release 3 s after the last batch or that release are one-shot timers (`TestPausedWakesNothing`). Only Go's sysmon wakes it, about once a minute.
- ytmd's GOGC is 50 (`cmd/ytmd/main.go`): a song playing, `internal/quiet`, the loop asleep, never frees, so the heap stays at its goal, the live heap plus GOGC percent. On macOS, where playing allocates 0.2 KB/s, 25 and 15 keep no less.
- ytmd's GOMAXPROCS is at most 2 on macOS, 4 elsewhere (`maxProcs`), lowered only, the environment's winning. Each P costs memory and saves no CPU: 2 keep 0.3–0.9 MB less than 4, which kept ~0.7 less than 16.
- Eight goroutines decoding JSON at once leave the macOS output 540 ms ahead on 2 Ps. A loop writing every 10 ms, as MyGo's, falls 300 ms behind there, more than it mixes ahead, and 37 on 4.
- System frameworks stay: CoreFoundation's run loop serves Now Playing from start, and Security (the Keychain, read at start) links it anyway; MediaPlayer and AudioToolbox load as the first song plays, and Objective-C images never unload. Most of their pages are shared and clean (RSS, not footprint): CoreFoundation and MediaPlayer cost about 1 MB of footprint each.
- Front-ends never poll ytmd ([docs/daemon.md](daemon.md#health)); paused, the TUI wakes nothing either ([daemon.md](daemon.md#known-limitations)).

## The TUI

Numbers from `footprint -p` of a placeholder ytm in a 160×48 tmux pane (M4 Max), idle on the queue after 8 s.

- ytm's GOMAXPROCS is 1 (`cmd/ytm/main.go`, through `quiet.Tune` as ytmd's), the environment's winning: each P and its threads cost memory. On 16 cores 2 keep ~1.2 MB less than 16, and 1 another ~0.3 (idle ~10.0 MB). A key draws within ~2 ms, as with 2.
- Playing in a focused terminal, most of ytm's CPU is Bubble Tea's frame timer, ~15 more ticks after each second's frame: ~90 wake-ups a second, ~13 without them, for a quarter of the cycles. Only a lower `fps` shortens it, which scrolling would show.
- Two thirds of the live heap is Bubble Tea's two buffers of the screen's cells (1.7 MB at 160×48).
- go-runewidth's width table, 2.2 MB of memory filled at the first rune past U+02FF (the tab bar's rule), is 19 KB of constants (`third_party/go-runewidth`, [architecture.md](architecture.md#ytm-and-the-tui)): idle 13.0 → 10.6 MB. A rune's width takes 22–33% less (`BenchmarkRuneWidth`), the first 2 µs rather than 200.
- ytm's GOGC is 50 (`cmd/ytm/main.go`): playing in a focused terminal, Update runs every second, so `internal/quiet` never frees, and the progress's frames, ~8 KB/s, fill the heap to its goal in a few minutes. Over 12 minutes playing: ~12.5–13.0 → ~11.6 MB, for the same CPU (2.23 s against 2.21); 25 keeps no less.
- Playing, one timer waits for the next change shown (`untilTick`): the progress's next second in a focused terminal, and in the Lyrics tab the next line's start, unfocused too, as in the Desktop; a sooner one takes over the one pending. A frame of the lyrics takes a third of the queue's time (`BenchmarkView`).
- `internal/quiet` frees the heap 3 s after Update last ran, as it does after the Desktop's last build.

## The TUI's covers

- Detected off, nothing is made: no `artwork` loader, no HTTP client. The covers link `net/http`, TLS and the decoders into ytm (6.4 → ≈9.7 MB on darwin/arm64, built `-trimpath -ldflags='-s -w'`); fetching them in ytmd instead would save ytm 2 MB of binary but keep connections and a cache in the process that never quits.
- WebP's decoder costs ytm 100–130 KB (x/image/webp, which the Desktop links through MyGo's `ui` anyway); its covers, at 80–96 px, are ~40% smaller than JPEG.
- Covers are fetched at their cells' pixels (artwork's bucket: 80 for 4×2 Retina cells), 2 workers, keeping 64 KB of decoded pixels besides those shown (`artMemory`). They encode off the UI thread, once per cover and size; the scene composes their lines in their cells: a frame with a cover allocates as one without (`TestBudgetView`).
- Each protocol keeps what it needs again: Kitty's upload goes once, the terminal keeping the pixels under 8 recycled ids (from a random base, so two ytm in a terminal keep theirs); an overlay keeps its Sixel or JPEG for after a repaint, half blocks their lines. Covers off screen keep 64 KB of these, unsent uploads too (`offScreenBytes`).
- Sixel and iTerm2 images go again only after a frame that wrote over them: each of their lines carries a mark (a PM) in its first cell, which the renderer writes only with that cell, and `termOut` adds the images whose marks a frame carried before its end (`termimage.Splice`, 0 allocs). No timer: an idle screen writes nothing.
- A line with a wide character (a Japanese title) is repainted whole whenever it changes (ultraviolet's `lineHasDrift`), its image too: at a song's change, up to 30 times a second while scrolling; a tick writes only the time, beside it. At 80 pixels an image is 6.6 KB of Sixel or 2.1 of iTerm2, at 160 20.9 or 4.6.
- Without synchronized output (mode 2026, which Bubble Tea asks for neither over SSH nor in Apple's Terminal), such an image may flicker as its line repaints.
- The encoders are `termimage`'s, not x/ansi's, which box every pixel through `At` and, for Sixel, quantize with maps and pull in a bitset module. For 80 pixels: Sixel 3 allocs and ~40 µs (one pass per band), a Kitty upload 1, without zlib, whose state outweighs a cover, iTerm2's JPEG 8, image/jpeg's. `fill` keeps a cover already the size.
- ytm draws no Bubble Tea images (`tea.Image`, since 2.3): measured, they take more time and memory than `termimage`'s covers. Its renderer links their x/ansi encoders, PNG and zlib anyway, ~280 KB that no build tag drops.
- A render's scene keeps its spans from frame to frame: drawing allocates nothing, composing the screen's one string (`TestBudgetScene`).

## ytm commands

Numbers from `hyperfine -N` and `/usr/bin/time -l` of a release ytm against a playing ytmd (M4 Max, darwin/arm64).

- `ytm watch --json` holds ~6 MB (10 with 5000 songs queued) and wakes nothing between changes, playing or paused (`top`'s idlew and csw over 20 s, a placeholder ytmd). It leaves out `quiet`, whose free gave back ~0.1 MB of those 10.
- Status bars poll `ytm status --json` every second or so: ~5.3 ms and 5.9 MB of peak footprint (RSS ~13 MB), `ytm status` ~6.2 ms and 6.7 MB, against ~7.8 ms and ~8.9 ms before (7.2 MB). A Go program that writes a line takes ~2 ms and 3 MB, so that is the floor of any command.
- Most of it comes before `main`: crypto/x509, which the covers' TLS links, has macOS load Security and Core Foundation at launch, ~1.5 ms and 3 MB of RSS in a bare program too, and ytm's packages start in ~2 ms more. Connecting, the call and printing take ~1 ms.
- ytm links no Lip Gloss: its init detects the terminal's colors, and in tmux runs `tmux info` for it, so any command typed there took ~8.4 ms, not ~4.
- The language is read at the first message (`useLanguage`), so `--json` reads none; on macOS from AppleLanguages in `~/Library/Preferences/.GlobalPreferences.plist`, in ~0.1 ms. `CFLocaleCopyPreferredLanguages`, the fallback, asks cfprefsd: ~2 ms of every command.

## Audio

One engine on every system (`internal/audio`, [its formats](architecture.md#music)), here on YouTube's Opus in WebM: fetched in ranges, decoded in Go, played through an Audio Queue on macOS ([below](#the-output-on-macos)), MyGo's `audio` output elsewhere. Numbers on an M4 Max.

- Opus over AAC: pure-Go Opus decoders exist under MIT/BSD, AAC's only under the GPL or LGPL, and Opus is at 48 kHz, MyGo's output rate, so nothing resamples. `pion/opus` decodes about 1050× faster than real time (`BenchmarkOpusRead`), 0.1% of a core while a song plays; it matches libopus's sample count exactly and its samples to about 139 dB.
- AudioToolbox's own Opus decoder takes as many instructions (30 M for a second of audio), so macOS decodes in Go too. PGO changes `BenchmarkOpusRead` by nothing significant (8 interleaved runs).
- Per packet nothing allocates: `webm` reuses one block buffer (about 8 GB/s, `BenchmarkReadFrame`), the decoder its output. A seek makes the decoder's SILK state anew (5 allocs).
- The source keeps a window of 128 KiB chunks, 1 MiB ahead of the reader (a minute at 128 kbit/s) and 256 KiB behind, for short seeks back, refilling once half the read-ahead is left. Chunks leaving the window are reused: a song of any length takes about 1.5 MB once, nothing as it plays.
- Chunks are mapped outside the Go heap (`newChunk`; not on Windows), and unmapped as the source closes: the GC lets the heap grow by half of what it holds, and macOS keeps what Go returns ([below](#what-macos-keeps)).
- A seek out of the window costs one request, backwards as forwards. 1 MiB ahead is enough: the 15–30 s left when a request starts outlast a stalled response's 15 s timeout (`requestTimeout`); 2 MiB would halve the requests for 1 MB more heap.
- A stream held is about 2 MB (the window, a second of decoded samples, the decoder). A minute paused (an ended song pauses too), `internal/playback` releases it; Play loads it again where it was, its URL resolved anew if near expiry. The timer runs from the pause, not the loop's last batch, so browsing paused still releases it.
- The next song prepared in a song's last 20 s ([daemon.md](daemon.md#gapless)) holds ~1.5 MB more then, its read-ahead most of it, given back once the song before it closes.
- So prepared, the next song follows on macOS without a gap, elsewhere within one output buffer (≤10.7 ms). Not prepared, a kept connection to googlevideo still opens it in time (20–70 ms); behind a 400 ms first byte, macOS leaves 141 ms of silence, MyGo's output ~400 (`TestLiveGap`, `-tags audiolive`).
- MyGo frees a dropped player's decoder in a cleanup, a GC after the one that finds the player gone, and never if the decoder reaches the player: the source's and decoder's callbacks name their load by number (`TestEngineFreesWhatItDrops`). Until that second GC a dropped stream keeps MyGo's second of samples, 384 KB.
- The macOS output needs neither: closed, its decoder goes.
- Paused, the loop allocates far below `quiet`'s 1 MB, so a released stream stayed garbage: `playback` calls `quiet.Dropped`, whose free 3 s on runs regardless, after a GC and MyGo's cleanup (`awaitCleanups`: else FreeOSMemory's GC often ran first).
- `quiet` needs no hook while a song plays: nothing posts to the loop then, but chunks are reused and nothing per packet allocates, so streaming allocates about 100 KB per MB (requests, TLS, HTTP/2 frames), below the 1 MB a free waits for. What a song held goes at its end, with the loop's batch for the next.
- A song polls nothing: the output reports its end, ahead of its being heard, and a timer fires, the source 200 ms into waiting for the network, when the decoded lead runs out. Only a stall is polled (every 100 ms, until half a second is decoded).
- MyGo's output mixes 250 ms ahead (`audio.LatencyPlayback`), not 40 ms: a song plays on through the moments the system keeps ytmd waiting, and plays, pauses and seeks are heard that much later. `output.Position` is what is heard, so the decoded lead counts what the output holds.

### The output on macOS

`speaker` plays every song through one Audio Queue (`queue_darwin.go`), four buffers of 250 ms, which the songs' decoders fill directly. MyGo's output took most of ytmd's CPU: it wakes every 10.7 ms and interpolates every sample, though nothing resamples.

| Playing, a real ytmd | MyGo's output | `speaker` |
|---|---|---|
| CPU, ms a second | 14.8 | 4.6 |
| cycles, M a second | 38 | 12 |
| context switches a second | 800 | 160 |
| energy, mW | 15 | 7 |

- Decoding is most of what is left.
- `kAudioHardwarePowerHintFavorSavingPower` has the device ask for 85 ms of samples at a time, not 11, which takes 3 to 5 times less of the output's own CPU. The device then holds up to 340 ms: a song is heard ~270 ms after Play, a seek ~190 ms after, about MyGo's.
- Go waits on timers, never in C: a goroutine blocked in C keeps its P, and Go's sysmon polls every 20 µs meanwhile, ~59 wake-ups a wait. So MyGo's output with larger buffers alone woke more, 1100 times a second.
- The queue is open only while something is heard: paused, it closes 0.4 s later, as an open one, even paused, wakes ytmd and coreaudiod. Play decodes again from where the pause was heard.
- `AudioQueueStart` and `AudioQueueStop` take 5–130 ms, so a goroutine of the speaker's calls them, never ytmd's loop.
- Its clock tells what is heard, the device's latency included, but not across an underrun: a queue the device emptied is flushed before the next push, which then says when it plays.

### What macOS keeps

Go returns memory with `MADV_FREE_REUSABLE`. On macOS 27, measured in a bare program, 8 MB freed on the Go heap gave back 1.6–6 MB of footprint(1), a plain mapping all 8. What stays is in the heap's first 4 MB, which vmmap shows cut into small copy-on-write regions; the call reports success.

So what the heap once grew to stays: keep its peak low, and what is large and short-lived out of it.

## Network

One `httpclient` client per process; YouTube's hosts speak HTTP/2, one connection each. Measured on an M4 Max, ~15 ms from Google:

- A kept connection answers in ~16 ms, a new one in 50–75 ms.
- `MaxConnsPerHost` 1: the artwork's 4 workers on a cold host made 4 TLS handshakes, now 1, in no more time.
- YouTube keeps idle connections 1.5–5 minutes; Go's 90 s is now 2 minutes.
- Resuming a TLS session saves a reconnect 3–6 ms.
- `httpclient` names crypto/tls's key exchanges, all of them: left to its defaults, Go 1.27 makes a P-384 key for every handshake beside the one servers take, whose tables keep 250 KB of heap for good.
- Prefetching the next song probes its URL, so its stream starts on an open connection.
- Requests go through the system's proxy (`netproxy.Proxy`), whose answer for a host is kept 5 s: one lookup, not one a request; the proxy keys idle connections, so a changed setting opens new ones.

## Messages

- A message without arguments is a map lookup once said (MyGo keeps it by language): no allocation, so pages say theirs every build. Reading the language is one atomic load once the app knows it; tests set it the same way (`TestMain`), as MyGo's own path before `App.Run` allocates on each call.
- A message with arguments goes through ICU formatting, about ten allocations a call. Those said often with string arguments (rows' names, the seek bar's value, search's lines) are `phrase`s: formatted once per language with markers, then filled in with one allocation. Plural ones (song counts, lengths) stay ICU's, on memo misses only.
- Catalogs and CLDR's data for formatting add about 310 KB to the release binary.

## JSON

- encoding/json/v2 everywhere, with its defaults. Options only where a format needs them: theme files reject unknown names; `theme.Encode` and recorded fixtures sort keys; files people read are indented; InnerTube responses skip a string or number of another type (`lenient`), as maps did.
- InnerTube responses decode into structs naming only what the parsers read (`ytmusic/response.go`), the rest skipped: against `map[string]any`, a tenth of the bytes and an eighth of the allocations, about a third less time. `lenient` costs ~20%; a jsontext walk was no faster, and harder to read.
- Parsing a decoded page allocates little beside its results: `ytmusic`'s `meta` joins artist names as it reads them, so a song of one artist costs none (a playlist page: 101 allocations → 1, the slice).
- Responses decode as they are read (`innertube.Client.Call`'s decode, `stream.parsePlayer`): read whole first, they allocated another 2–2.5× their size.
- ytmd encodes `daemon.json` into its file: through bytes, a 2000-song queue's (172 KB) allocated 173 KB a save, now 1.2 KB.
- Request bodies we build are structs (`stream.playerRequest`, `innertube.requestContext`): maps took 31 of a player body's allocations and 8 of a call's context.
- No sonic: measured at about 2.5× v1's speed on arm64, but a 2 MB parser per decode once a GC empties its pools, more allocations on structs and small bodies, +1.25 MB of binary, and native only up to the Go its build tags name.

## Drawing

- `ui.Image(...).Radius()` is cut by the shader even when rotated; `Painter.Image` in a rounded `p.Clip`, or a rounded `Clip()` box, costs a mask texture under any transform.
- `Transform`/`Scale`/`AnimatePose` on, or inside a rounded `Clip` around, anything that clips (most painted covers do) makes MyGo draw the clip through a cached RGBA mask texture, even a square `p.Clip`.
- A value eased with `Animate` builds the view every frame of the motion; a pose's frames only paint (in a window, the play button's hover: 300 builds → 10).
- MyGo hashes string and integer keys as they are, other comparable keys through reflection (`maphash.Comparable`) and the rest through `fmt.Sprintf`, on every build (`pageHeaderKey` is an `int64`); a string passed as `any` allocates, hence boxed keys in `a.memo`.
- Each `Route.Match` splits its pattern, an allocation: `a.route` tries the pattern `a.path()` names first. A leaving page is built at its own location, so the others stay as a fallback, and `r.Query` stays.
- What a build shows per item is made once: a song row's key, label and "artist · album" (`a.rowText`, by song ID), cards' keys and lines (`cardText`), table positions (`numeral`).
- An artist's name in a song row or the top result is a link only while hovered (`artistName`): links and split lines in every row cost another of MyGo's chunks of 32 elements (about 72 KB), a `RichText` of both an allocation a row. The name is always its own width: narrowing it on hover measures it anew.
- Funcs handed to MyGo (shortcuts, `OnChange`, `Draw`) are made once too (`a.actions`, `a.paints`, `seekPaint`, `eqPainters`, a theme card's `choose` and `preview`): a closure or method value per build allocates. A list's `ItemKey` and `Rows` stay per build: MyGo calls them after the build, when a leaving page's list may be built too.
