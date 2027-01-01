# Architecture

Three programs: `ytmd` plays, the Desktop and `ytm` browse and control it. What each links and never links: [daemon.md](daemon.md#programs). Package docs hold the details (`go doc ./internal/<pkg>`).

## Overview

```mermaid
flowchart TB
    subgraph fronts["Front-ends"]
        desktop["Desktop<br/>cmd/desktop<br/>→ session, loader<br/>→ remote"]
        ytm["ytm<br/>tui<br/>→ session, loader<br/>→ remote"]
    end
    subgraph ytmd["ytmd"]
        daemon["daemon (its loop)<br/>player, account,<br/>saved state"]
        playback["playback"]
        source["ytmusic (catalog.Source)<br/>→ innertube"]
        stream["stream"]
        audio["audio (engine)"]
    end
    youtube[("YouTube Music")]
    speakers(["Speakers"])

    fronts <-->|"api over ipc"| ytmd
    daemon -->|"pages, account"| source
    daemon --> playback
    playback -->|"song ID → URL"| stream
    playback -->|"URL"| audio
    source & stream & audio <--> youtube
    audio --> speakers
```

- ytmd owns playback and the account; front-ends mirror them and fetch pages through it ([daemon.md](daemon.md#protocol)).
- Threads: ytmd's loop never waits on a socket; a front-end's posted funcs run on its UI thread ([daemon.md](daemon.md#threading)).

## From a click to sound

1. **Click.** A song row's `playSong` (the TUI's `activateOn`) calls `remote.Client.Play`, which sends `api.MethodPlay` with the song's ID and description. The front-end changes nothing itself: it waits for ytmd's events.
2. **Queue.** The connection's reader posts the request to ytmd's loop, where `daemon` has `player.Play` make the song current: jumped to when queued, else inserted after the current one. The song already current pauses or resumes instead.
3. **Resolve.** Once the loop's batch is done, `settle` calls `playback.Follow`, which stops the old song and takes the new one's stream if prefetched, else asks `stream` off the loop: its cache, InnerTube's player endpoint, then yt-dlp. Front-ends hear the new song, `Waiting`.
4. **Load.** The stream comes back to the loop, dropped if the song changed meanwhile. `playback` makes the engine if this is the first song, then calls its `Load` and `Play`.
5. **Sound.** Off the loop, `audio` downloads by HTTP ranges and picks the [format](#music): a song is always Opus in WebM, whose frames `webm` splits out and `audio` decodes. Its output, an Audio Queue on macOS and MyGo's elsewhere, plays them as soon as the header is read and the first frames are decoded.
6. **Shown.** The engine's `StreamReady` goes to the loop, and `settle` sends a state no longer `Waiting`: the front-ends' `Mirror` moves the position from there on its own clock.

A stream that fails once loaded is resolved anew, once; a song that cannot play is skipped, with a notice (`playFailed`). A song following another by itself skips most of this: [Gapless](daemon.md#gapless).

## Music

- `catalog`: music types by stable string ID; `Source` (plus `Accounts`, for signing in), the UI-side `Catalog` cache (UI thread only, `Gen()`), the placeholder; `catalogtest`: a `Source` tests answer by hand.
- `innertube`: InnerTube transport; knows nothing about music.
- `ytmusic`: `catalog.Source` over InnerTube, after ytmusicapi. Song = videoId, Album = `MPREb_…`, Playlist = playlistId without `VL`, Artist = channel ID (`UC…`), its page's carousels told apart by their titles. Responses decode into the structs of `response.go`. Tests are offline against `testdata/`.
- Music comes in the language of the front-end asking, which each Call carries ([daemon.md](daemon.md#protocol)) and the context hands on (`catalog.WithLanguage`): artists' names, shelves, moods. What pages tell only by words (kinds, counts, an artist's carousels) is matched in every language at once (`language.go`); `testdata/languages/` holds the same pages in each.
- Search suggestions are `music/get_search_suggestions`' words, in its order, signed in the past searches among them (`suggestions.go`); the results it adds are left out.
- The account's own playlists are editable: a library card whose menu offers to delete it, a page whose header is `musicEditablePlaylistDetailHeaderRenderer` (Liked music aside, whose songs are liked instead).
- Their songs carry their entries (`setVideoId`), which removing one needs. `playlist/create` and `browse/edit_playlist` (`ACTION_ADD_VIDEO` without duplicates, so an add not made is `catalog.ErrInPlaylist`; `ACTION_REMOVE_VIDEO`) edit them; a 403 there refuses the edit without signing out (`playlist_edit.go`).
- The library holds the playlists liked, and the albums whose audio playlist (`OLAK5uy_…`) is: saving one is `like/like` with that `playlistId`, taking it out `like/removelike`. An album's ID gives no such ID, but its page's tracks play from it, so each edit of an album asks for its page first (`library_edit.go`).
- Home and a mood's page are one parser's (`Client.shelves`: carousels or grids, and their continuations). A mood is a page's `params`: `FEmusic_home`'s for Home's chips, `FEmusic_moods_and_genres_category`'s for Explore's moods (`catalog.MoodPage`). The Podcasts chip, which leads to nothing the player opens, is left out by its number in the `params` (`isPodcasts`), as names change with the language.
- A song's lyrics are its `next` page's Lyrics tab (`MPLYt_…`), browsed signed out as the Android app (`ANDROID_MUSIC`), which alone gets them timed and is refused the web sign-in.
- `auth`: a signed-in session's credentials (its cookies, `visitorData` and the account its `DATASYNC_ID` names), which sign InnerTube calls, and their store (Keychain on macOS).
- `stream`: resolves a song's Opus stream and its loudness; `webm`: an audio track's frames out of WebM.
- `audio`: the engine (fetches, decodes in Go, plays through an Audio Queue on macOS, `speaker`, and MyGo's `audio` elsewhere; Now Playing on macOS, MPRIS on Linux, SystemMediaTransportControls on Windows) and `Fake`.
- A file's first bytes pick its format among those registered with MyGo's `audio`: Opus in WebM, by `internal/audio`, and WAV, by MyGo itself. A format's decoder is linked only once something imports it.
- Loudness, always on: a song louder than YouTube's target (the format's `loudnessDb`, else `audioConfig`'s) plays at `10^(-loudnessDb/20)` of the user's volume, set as the output's, so no sample costs more; a quieter one is never turned up, which could clip, as on YouTube's web player. Unknown (yt-dlp's) plays as is. Front-ends show the user's volume.
- `artwork`: thumbnail loader with memory and disk caches; `arturl`: cover URLs sized where the host allows, apart so ytmd sizes the media controls' cover without image decoders.
- `httpclient`: a process's HTTP client, tuned for YouTube's hosts, through the system's proxy (MyGo's `netproxy`).

## The background player

- `loop`: one goroutine's run queue, the daemon's `post`.
- `daemon`: ytmd's service (player, playback, account, engine and `daemon.json` on the loop; serves `api` over `ipc`).
- `player`: queue, shuffle, repeat, volume; `playback`: drives the engine from the player, on ytmd's loop.
- `discord`: the song playing on the user's Discord profile, through the Discord app's local socket ([daemon.md](daemon.md#discord)).
- `account`: ytmd's sign-in/out, fetching who is signed in, sending likes and the library's and playlists' edits; reports changes as plain values and holds no UI state, so a process without a window can own it.
- `api`: the protocol between ytmd and its front-ends (frames, methods, events, error codes), types and pure functions only.
- `ipc`: ytmd's paths, single-instance lock, listening, dialing and starting ytmd, and the frame stream whose sends never block.
- `version`: ytmd's and ytm's version (`-ldflags -X`, else `dev`); `logfile`: ytmd's and ytm's size-bounded log files.
- `autostart`: ytmd at login (LaunchAgent, systemd user unit, HKCU Run) and, on Windows, the app's folder on the Path.
- `quiet`: the heap back to the OS once builds (Desktop), Update (TUI) or the loop (ytmd) stop; each program's GOGC and GOMAXPROCS (`Tune`).

## Front-ends

- `remote`: a front-end's side of ytmd: `Client` (the pages' music for `loader`, the session's library and likes, controls, the mirror of playback), `Account` (what the session asks of ytmd's account, over the Client) and `Supervisor` (reconnects, versions, hand-off, the daemon's health).
- `session`: the account as pages read it (fetch states, the catalog, notices): who is signed in, from ytmd's `account` events, and the library and likes, which it fetches through ytmd and keeps.
- `session` asks ytmd's account through `remote.Account`; every like goes through `SetLiked`, shown at once and undone on failure, as a song removed from a playlist (`RemoveFromPlaylist`). The playlists' edits that went through come as events, which keep the library and the playlists fetched as edited (`playlists.go`).
- `SetSaved` saves an album or playlist, or takes it out, the same way (`library.go`), but one edit of each at a time: the last of quick clicks waits for the answer before it, as an album's lookup would let it overtake. Until the library is fetched, it does nothing.
- At a sign-in, `session` makes every playlist no one's and refetches the pages fetched: their entries were the old account's.
- `accountcache`: the library and likes on disk, which a front-end's session shows at start while fetching them.
- `loader`: page fetches (album, playlist, artist, feeds, the last `keptMoods` moods', search) for the page shown, and the lyrics shown (`ShowLyrics`), the last `keptLyrics` songs' kept; `FetchThen` fetches what a card's play badge or Home's banner plays, whatever page shows. `ForgetAll` refetches as the language changes.
- `loader` also completes the text typed in the search field (`Suggest`), after search's debounce: a list stays until the next text's comes, a late one is dropped, a failure suggests nothing. One taken is searched for at once (`SearchNow`).
- `fetchstate`: `Resource` and `Fetch` state; the `Registry` pages read (`a.fetches`).
- `job`: one piece of off-thread work whose `done` runs on the UI thread, dropped when stale.
- `notice`: messages for the user, made by ytmd, the session, playback, the settings and the front-ends' controls, as codes and arguments; `noticetext`: their words, which `tell` shows (`Render`).
- `duration`: lengths of time as the Desktop, the TUI and `ytm status` say them (`Clock`, `Minutes`); knows no UI.
- `theme`: design tokens, presets, derived palettes, theme files ([theme.md](theme.md)); `settings`: preferences and user themes on disk.

## Support

- `atomicfile`: files replaced whole (a temporary file renamed over them), for every file the programs replace.
- `budget`: allocation budgets for tests ([benchmarks.md](benchmarks.md#budgets)); `leakcheck`: fails a test binary that leaves goroutines blocked for good.

## The Desktop

`cmd/desktop` is `package main`, the MyGo app; `mygo.json`, `resources/` and `locales/` stay at the root, and `mygo.json`'s `main` names this package.

- `main.go` (the window, the menu bar, the updater plugin), `demo.go` (`demo_placeholder.go` under the `placeholder` tag starts with the placeholder's music), `post.go` (`a.post`, buffered until the window attaches).
- `network.go` (back online: ytmd and what failed are retried), `ytm_linux.go` (started as `ytm`, runs the `ytm` beside it).
- `daemon.go`: the remote client and its supervisor; routes notices to `tell`, the daemon's health to `banner.go` (Retry, Restart, View Log); Quit and Stop Playback.
- `discord.go`: the settings' switch for showing songs on Discord, ytmd's.
- `startup.go`: starting ytmd at login and, on Windows, ytm on the Path (package `autostart`, through `job.Job.Run`).
- `app.go`: state, `reconcile` before each build, root layout from `th.Layout` (`panelResizer`: the panel's width, dragged), `songTint` (the panel's and the full views' tint). `memo.go`: `a.memo`, what builds derive, made again when its inputs change.
- `fetch.go` (router → resource, `syncLoad`; `syncLyrics`: the song of the Lyrics tab or Lyrics view), `account.go` + `signin.go` (the session over ytmd, which gets the account's events, `tell`: the one path for every notice).
- `signinwindow.go`: the sign-in window, the only web page: Google's sign-in in an ephemeral session, other links in the browser. Signed in on `music.youtube.com`, it reads the page config, hides, and copies the cookies from `robots.txt`, where no script rotates them, for ytmd (`auth.Parse`). With `--sign-in` (`ytm login`), the Desktop is that window alone, writing the credentials to stdout.
- `playback.go`: what plays, from the mirror: the position's and the lyric lines' frames (timed here), the current song and those up next, controls, sliders held while dragged.
- `appearance.go`: the settings sheet.
- `routes.go`: `/home`, `/explore`, `/library?tab=`, `/queue`, `/album/{id}`, `/playlist/{id}`, `/artist/{id}`, `/mood/{params}?name=`, `/liked`, `/search?q=`.
- Pages: `home.go` (moods' pages too), `explore.go`, `library.go`, `queue.go` (the whole queue, and adding to it), `collection.go`, `artist.go` (a collection's head, then shelves), `search.go`. Chrome: `sidebar.go`, `topbar.go`, `playerbar.go`, `nowplaying.go` (the panel: up next, and the Lyrics tab). `lyrics.go`: the lyrics, the Lyrics tab's and Lyrics view's, each line centered, the one sung in the viewport's middle (`lyricsViewport`).
- `suggestions.go`: the searches suggested under `topbar.go`'s search field while it has the focus, which it keeps: its keys move in the list, and screen readers follow (`ActiveDescendant`).
- Full views fill the window with the song playing, hiding the chrome: `fullview.go` (`fullViews`: the view shown, the one each was entered from and leaves to, the control entering each, `opensFull`; `fullScreen`, `collapseBar`, `syncFull`), `cover.go` (Cover view) and `lyricsview.go` (Lyrics view: its bar shown on hover or focus). The pages build `Hidden` behind them, keeping their state.
- `rows.go` (the one song row), `access.go` (what screen readers read of a song row), `widgets.go` (`artistName`: a song's artist, a link to their page), `theme.go` (`th`), `art.go`, `phrase.go` (messages of string arguments in one allocation).
- `playlists.go`: the account's playlists from a song's menu (a row's, the panel's): Add to playlist, the New playlist dialog, which the sidebar's + opens for no song, and Remove from playlist on the page of one, for a song whose entry is known.
- `icons.go` + `icons/`: Lucide SVGs, embedded; `mygo.json` ships them too.

### Rules

- Never call a `Source` or touch `a.cat` from a goroutine: fetch off-thread with `job.Job.Run`, whose `done` runs on the UI thread through `post`, dropped when stale, and merges.
- Goroutines return plain values; loader, account, playback, artwork and settings change shared state only in posted funcs.
- Every color, font size, spacing and radius comes from `th`, never literals (circles' and skeletons' geometry aside).
- Pages read `a.fetches.Get`; failures show Retry, `Missing` shows `notFound`. Loading states are static (no shimmer).
- Every word the user reads comes from `locales` (`locales.Play()`); names from YouTube and keys stay as they are. Text kept between builds is dropped when the language changes (`syncLanguage`); a message of string arguments said often is a `phrase`.
- Icons only from Lucide, under Lucide's names, through `scripts/fetch-lucide-icons.sh`; a filled one is `mustFilledIcon`, never drawn by hand.
- Long lists are one `ui.List` with the header as row 0.
- A song table keeps `titleMinWidth` for its titles: where the fixed columns leave less, `tableColumns` drops the album, head and cells together, then the cover.

## ytm and the TUI

- `cmd/ytm`: the TUI without arguments, else one command to ytmd (`ytm help`; `commands.go`: one table dispatches, lists and says them), run against a fake daemon in tests; `testdata/` holds their JSON.
- `tui`: the player in the terminal (Bubble Tea); `Update` is the UI thread, where posted funcs run as one message.
- A render is `prepare` (`frame.go`; `layout.go` places the parts by the rows each declares) → `draw` (`view.go`, `rows.go`, `scene.go`) → `covers.sync` → `compose`.
- `draw` puts each part in its `region`'s own cells, never the screen's; spacing is `padX`/`gapX`.
- A part's cover is a rect and an image, whose protocol, size key and overlay are `covers.go`'s; screens are golden files in `testdata/` ([testing.md](testing.md#golden-files)).
- The Lyrics tab (`lyrics.go`): the lines wrapped once per lyrics and width, the one sung in the middle unless the user moved the cursor within `lyricsResume`.
- `suggestions.go`: the searches suggested while typing, rows of the search page's header, on half of the free rows at most; enter or a click takes one, and ends typing.
- `termimage`: images in a terminal (Kitty's Unicode placeholders, iTerm2, Sixel, half blocks): detection, encoders and the marks that splice overlays into frames, no I/O.
- The TUI's covers: `tui/probe.go` (detection), `tui/covers.go` (loads, encodes, the overlays' tables), `tui/termout.go` (the terminal Bubble Tea writes to).
- `third_party/go-runewidth` stands in for go-runewidth through go.mod's `replace`: only x/ansi links it, into ytm alone, and upstream fills a 1.1 MB table at the first rune past U+02FF. Ours is 19 KB of constants giving every rune upstream's width (`TestRuneWidths` holds their SHA-256), with only the API x/ansi uses.
- Its `go generate` rebuilds the table from upstream at the version go.mod requires, which `gen/go.mod` must name too: regenerate when x/ansi needs a newer one; `prek` checks it. Once upstream's table costs no memory, delete the `replace` and the directory; `TestRuneWidths` must still pass.

## ytmd

`cmd/ytmd`: the daemon's `main` (lock, state, socket, run loop, signals); `source.go` (`source_placeholder.go` under the tag: the fake, playing silently on a clock).
