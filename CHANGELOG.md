# Changelog

What changes for users, by version ([Semantic Versioning](https://semver.org)). Add each change under Unreleased as it lands; `scripts/release.sh` turns that section into the release's, whose text the GitHub release shows.

## [Unreleased]

### Added

- Nine more themes, from well-known color schemes: Catppuccin (Frappé, Macchiato and Mocha), One Dark, Dracula, Nord, Gruvbox, Tokyo Night and Rosé Pine.
- On Windows, winget now has the app: `winget install xlanstar.YTMusicPlayer`.

### Changed

- The themes Midnight, Forest, Orchid and Studio are gone. The app shows Default in their place until you choose another; a theme file whose `base` names one needs another.

### Fixed

- In a terminal of 256 colors, `ytm`'s covers show strong pinks as pink; they were gray.

## [0.10.0] - 2026-12-29

### Added

- Search suggests as you type, in the app and in `ytm`: YouTube Music's suggestions show under the search field. Pick one with ↑ and ↓ and press enter, or click it, to search for it at once; Esc closes the list.

### Changed

- On macOS, playing takes the background player a third of the CPU it did, and paused it holds about 3 MB less memory.
- The app holds about 30 MB less memory on Home, and 25 MB less after a look around: it loads the covers near what you see, the others as you scroll to them.
- With the playing song's equalizer in view, the app takes half the CPU it did: the bars move 15 times a second rather than 30.
- On macOS, one song follows another without a gap: up to 10.7 ms of silence separated them.
- In tmux, `ytm`'s commands typed in a terminal answer in about half the time, 4 ms rather than 8, and the player in the terminal holds a little less memory.
- In Lyrics view, the button that closes it hides as the scroll bar does: it shows while the pointer is over the view, or when you reach it with Tab. Esc closes the view either way.

## [0.9.0] - 2026-12-27

### Added

- In `ytm`, the Lyrics tab, or `L`, shows the playing song's lyrics, in time with it: the line sung stays in the middle, also while another window has the focus. Click a line, or pick one with ↑ and ↓ and press enter, to play from there; esc goes back to the line sung.
- `ytm search` finds songs, albums and artists from the command line, with `--json` for scripts, and `ytm play` with words plays the first song found: `ytm play paper moons`.
- `ytm like` and `ytm unlike` like or unlike the current song, for key bindings and scripts, and `ytm lyrics` prints its lyrics, with their times as `--json`.
- *Save to library* on an album's or playlist's page now works: it saves it to your YouTube Music library, or removes it, and shows a check while it is saved. You need to be signed in.
- Explore's moods and genres open a page of their playlists, and Home's chips, now those YouTube Music offers you, show a mood's music in place of the feed; *All* brings the feed back.

### Changed

- Music comes from YouTube Music in the app's language, in the app and `ytm`: artists' names as they are known there (周杰倫, not Jay Chou), Home's shelves and chips, Explore's moods. It was always in English.
- The app no longer shows three controls that did nothing: the bell in the top bar, *Download* on albums and playlists, and *Recently added* in the Library, whose order is YouTube Music's.

### Fixed

- The play button over an album's or playlist's cover opened its page: it now plays it, and the page stays, as it does for *Play* on Home's banner. A click elsewhere on the card opens the page. Artists' cards, which only open, no longer show one.
- Play on an empty album or playlist, and the player bar's Previous, Play, Next and Like with an empty queue, looked ready but did nothing: they are now disabled.
- *New releases*, *Charts* and *Moods & genres* at the top of Explore did nothing: each now scrolls to its part of the page.
- The + beside *Playlists* in the app's sidebar did nothing: it now makes a new, empty playlist, private unless you choose Unlisted or Public. You need to be signed in.

## [0.8.0] - 2026-12-27

### Added

- Click an artist's name to open their page: under a song's title in lists, in the player bar, in the now-playing panel and in search's top result.
- `ytm watch --json` writes what is playing at every change, for status bars and scripts: they no longer need to run `ytm status --json` every second. The docs have examples for tmux and Waybar.
- Show the song playing on your Discord profile, with its cover, progress and a link to it, while Discord's desktop app is open, also with the player's window closed. Off by default: turn on *Show songs on Discord* in Settings, or run `ytm discord on`.

### Changed

- An album's page shows the artist's picture beside their name, instead of their initials.

### Fixed

- A song whose album YouTube Music doesn't say no longer shows a dot after its artist.

## [0.7.0] - 2026-12-21

### Added

- On Windows, the media keys play, pause and skip songs, and the media overlay and lock screen show the song playing, with its cover and progress, under the app's name, and control it.
- Songs play at an even loudness: one mastered louder than YouTube's level is turned down to it, as on YouTube, and a quieter one is left as it is. The volume you set stays the same.
- Drag the gap beside the now-playing panel to make it wider or narrower; the app remembers its width. Appearance's *Use the theme's* puts it back.
- Add songs to your playlists: *Add to playlist* in a song's menu, and in the now-playing panel's, lists the playlists you made; *New playlist…* there starts one with the song, private unless you choose Unlisted or Public. On one of your playlists' pages, *Remove from playlist* takes a song out. You need to be signed in.
- Artist pages: an artist's top songs, with Play, their albums, singles and EPs, and the artists their fans like. Open one from the Library's Artists, an album's artist, *Go to artist* in a song's menu, the home feed's artists, or search, which now finds artists too. In `ytm`, search lists artists, and enter on one shows their top songs, albums and singles.
- Simplified Chinese and Japanese: the app, its menus and `ytm` follow the system's language (or the app's, in System Settings on macOS).

### Changed

- A song that ends goes straight into the next, without the short silence while the next one loaded, longer on a slow network: the background player gets the next song ready in the last seconds of the one playing. Repeating one song works the same way.
- In `ytm`, a cover beside a song title in Chinese or Japanese is no longer drawn again every second while the song plays, so it no longer flickers in terminals that draw as they receive, such as over SSH. On Windows, `ytm` no longer checks for keys 100 times a second while it waits.
- The app needs macOS 13 Ventura or later, as 0.6.0 already did: its programs never ran on macOS 12, though the download page said they would.

### Fixed

- In a narrow window with the now-playing panel open, song tables on playlists and the Queue show every title and artist again; the Album column and, if still short, the covers give up their room, and Sign in no longer slips under the panel.
- Songs whose length YouTube Music doesn't say, as in the home feed's quick picks, no longer show 0:00.
- On Fedora 42 and other systems with an rpm older than 6, dnf can install and update the app from its package repository again: it refused the packages as unsigned.

## [0.6.0] - 2026-12-12

### Added

- On Linux, RPM packages for Fedora and others (`sudo dnf install ./YT-Music-Player-X.Y.Z-linux-amd64.rpm`); on Windows, `winget install xlanstar.YTMusicPlayer`.
- The Lyrics tab shows the playing song's lyrics from YouTube Music, in time with it: each line centered, the one sung lights up in the middle, and clicking a line plays from there.
- Cover view: click the cover in the player bar to fill the window with the playing song's cover, tinted by its colors, with its controls under it and Up next and Lyrics on the right. Esc, the arrow at the top-left or the cover again goes back.
- Lyrics view: the expand button beside the Lyrics tab's song fills the window with the lyrics alone, large, in time, over the cover's colors; in a layout without the panel, the player bar's Lyrics opens it. Esc or the arrow at the top-left goes back.

### Changed

- The player bar's cover opens Cover view, no longer the queue: Show queue does.
- Signing in no longer asks you to copy a `Cookie` header out of your browser: *Sign in* opens a window with Google's sign-in, which closes once you're on YouTube Music, signed in. `ytm login` opens the same window; a `Cookie` header piped to it still signs in, as over SSH. A brand account chosen there is the one signed in.
- On Linux, the packages now install WebKitGTK, which the sign-in window needs; on Windows, the window needs the Microsoft Edge WebView2 Runtime, which Windows 10 and 11 have. The Windows app is about 190 KB larger.
- On macOS, `ytm status` takes about a third less time, `ytm status --json` too.
- `ytm` takes less memory: about 11 MB rather than 14–15 in a 160×48 terminal, and under 12 after minutes of playing.
- The app collects unused memory sooner: loading a page of covers, it peaks at about a quarter less.
- On macOS, the app takes about 5 MB less memory idle and 8 MB less after browsing, and the background player about 1.5 MB less while playing.
- Once the queue has played through without repeat, its last song stays current, paused at its start, rather than the first: Previous goes back from it and Play plays it again; Next still goes on to the first.

### Fixed

- Signed in, the app no longer signs out after a few songs: a `Cookie` header copied from a browser whose YouTube tab stayed open stopped working once the tab replaced it. The sign-in window's session is the app's alone, copied once YouTube Music's page is gone; to pipe a header to `ytm login`, copy it from a private window and close it.
- `ytm login` with a session YouTube Music refuses says so, rather than that the background player ran into a problem.
- On Linux, the `.deb` and `.rpm` now update: installing them adds the app's package repository, from which apt and dnf update them, and removing them removes it. The `.deb` of 0.5.0 and older never updated: add the repository once with the commands in the README's Install section.
- A song whose stream fails partway goes silent at once, no longer playing on for a second while the next one loads.
- The app no longer keeps the covers of the pages you left in memory beyond its 32 MB cache of them: after a Home of about 90 covers, another page kept up to 30 MB more.
- `ytm` and the app no longer crash when the background player, newer than them, sends a message they have no words for.
- Signing out while a sign-in is under way, as from another window, ends that sign-in with a failure rather than leaving it waiting.
- `ytm login` with a block of request headers piped to it, as copied from a browser's developer tools or curl, uses its `X-Goog-AuthUser` account rather than the session's first, and no longer fails when `SAPISID` is the last cookie.
- Play on an album or playlist page queues all its songs, from the first, rather than only the first.
- Explore's Trending no longer shows made-up ▲ and ▼ trends beside the ranks: YouTube Music reports none.
- A theme file with a see-through `contrast.muted` or `contrast.faint` color is refused, as the docs say, rather than drawing High Contrast's text nearly invisible.
- An album that tells no year no longer shows "0" for it, on its page and in search results.
- A song at the end of the queue that can't play says playback stopped, no longer that it skipped to the next song.
- With Repeat one, a song whose stream is about to expire is fetched anew as it starts over, rather than replayed until the stream fails and goes silent for a moment.
- While a song buffers, the app and `ytm` show where it stopped, no longer jumping back to where it was at the last control; Previous goes by that too, restarting the song rather than going back one, and a stream failing partway picks up where it failed.
- The app, the background player and `ytm` are built with Go 1.27.5, which fixes flaws in Go's HTTP and JSON code (GO-2026-7038, GO-2026-7049, GO-2026-7051, GO-2026-7052).

## [0.5.0] - 2026-12-08

### Added

- On Linux, the desktop's player controls, notifications and lock screens show the playing song's cover (MPRIS `mpris:artUrl`).
- When the app closes on a crash, it writes why to `crash.log`: on macOS in `~/Library/Logs/YT Music Player/`, elsewhere in `YT Music Player/logs/` of the user's settings folder.

### Changed

- Disabled buttons show their tooltips too, as Back and Forward with nowhere to go.
- Space clicks a focused button as the key comes up, as the system's buttons do, rather than as it goes down.
- On Windows and Linux, tooltips write arrow keys as the menus do: Ctrl+Right rather than Ctrl+→.

### Fixed

- On Windows, Settings > Apps shows the version the app updated itself to, not the one first installed.

## [0.4.1] - 2026-12-02

### Added

- A Queue page (⌘4 / Ctrl+4) lists the whole queue: click a song to play it, drag one to another place, take one out with its × or Backspace, or clear what plays next. Rows glide to their places as the queue changes, and the page glides along with the song playing. Without the side panel, the player bar's queue button opens it.
- Screen readers name the lists of the Queue, playlists and albums, read each song row as its title and artist, and say which song is playing.
- Song rows, albums and playlists add their songs to the end of the queue, as `a` does in `ytm`.
- The More (⋯) buttons open menus: a song's, also on right-click or Shift+F10, plays it next, adds it to the queue, goes to its album, likes it or, on the Queue page, removes it; an album's or playlist's plays its songs next or adds them to the queue; the side panel's goes to the playing song's album or likes it.

### Changed

- A new app icon and mark: five queue rows that draw a play button, the song playing in the accent.
- The Default theme takes the new brand's amber on warm grays; Studio takes the coral Default had.
- A mouse wheel scrolls pages smoothly, as browsers do, rather than jumping a notch at a time; a touchpad still follows your fingers.
- The app checks for updates shortly after each launch, then once a day, so a version released since you last opened it shows at once.
- The window redraws only what changed, using less GPU while a song plays; on macOS it draws nothing while other windows cover it entirely.
- On Linux, the `.deb` no longer depends on WebKitGTK, and `install.sh` no longer warns about it: the app never used it.
- On Windows 11, the menus look like the system's own.
- On Windows, Settings > Apps names xlanstar as the app's publisher.
- On Windows, the app leaves out the WebView2 code it never used, which antivirus software could mistake for a warning sign, and is a little smaller.
- On macOS, swiping between pages on a touchpad, or with a mouse that sends swipes, goes back and forward.
- The background player keeps a quarter of a second of sound ready rather than 40 ms, so a song plays on while the system briefly holds it up; pausing and seeking are heard that much later.
- The app, the background player and `ytm` reach YouTube through the proxy set in the system's settings, setup scripts (PAC files) included, as browsers do; `HTTPS_PROXY` and the other proxy variables still win when set.
- The account menu is drawn in the app's theme, like the rest of the window, rather than as the system's menu.
- The Edit menu's Undo, Cut, Copy, Paste and Select All are enabled only when the focused field can do them.
- On macOS, an idle window no longer wakes the app over a hundred times a second, using less power.
- On Windows, the window opens fully drawn, without a white flash.
- On Linux, the window draws at the display's refresh rate rather than 60 Hz.

### Fixed

- Removing a song from the queue, or moving one, in `ytm` or the app always acts on the song you chose, even while the queue is still changing from another window or from a change made a moment before.
- A page opened before the background player first answers, such as Home at launch, loads once it does, rather than showing Retry.
- A song row that scrolls under the pointer highlights at once, without moving the pointer.
- On macOS, the window no longer shakes while you drag it by its top bar, and the app no longer starts the AutoFill helper, which used CPU and could stall scrolling.
- On macOS, an update keeps the app's single Dock tile, and one found in the background shows in front of the window, or once the app comes to the front.
- Quit (⌘Q on macOS) always closes the app.
- On Windows, a hidden or minimized window no longer stalls the app for a second each frame, and with accent colors on title bars no colored strip shows at the window's top.
- On Linux, a quick touchpad tap no longer leaves the pointer stuck pressed.
- On Windows, the window shows its background, not black, along its edges while it is resized; on Windows 11 at high scaling, menus no longer cut off their longest label.
- A right-button drag no longer moves the seek or volume slider or a song in the queue, and a quick drag ends where you let go.
- On Windows, the window reopens where it was on displays of different scales; on macOS, a closing window fades out with its content rather than as a blank frame.
- The app, the background player and `ytm` are built with Go 1.27.4, which fixes a flaw in Go's HTTP code (GO-2026-6859).

## [0.3.0] - 2026-10-23

### Changed

- The app and `ytm` show your library and liked songs as soon as they open, from a copy kept since last time, while fetching them anew. Signing out, or in to another account, deletes the copy.
- The app and `ytm` download covers as WebP, about a third smaller at the same sharpness, so pages fill sooner and the cover cache holds more.
- In `ytm`, iTerm2 3.7.5 and later show covers as Kitty's placeholders, text the terminal keeps, so covers are never redrawn and never vanish.
- The background player uses less memory: it no longer keeps your library and liked songs (1.3 MB with 5000 liked), which the app and `ytm` fetch through it, and, for each open window or `ytm`, keeps about 1.3 MB less once it showed a list of thousands of songs (the queue, Liked music, a playlist), and 1.1 MB less once it played one.
- After updating while the background player of 0.2.0 still runs (started at login, say), `ytm`'s commands, such as `ytm play` or `ytm status`, refuse to work, saying so, until the app or the `ytm` player opens or `ytm daemon restart` runs.

### Fixed

- Built with Go 1.27.3, which distrusts compromised intermediate certificates (GO-2026-6809) on every connection to YouTube.
- A seek from the system's media controls, such as Now Playing on macOS, is checked as the app's own are: one before the start plays from the start, and one with nothing queued or without a position is ignored, rather than leaving the background player at a position it can't save or send to the app.
- A media key pressed just as the app or `ytm` changed the song no longer starts the new song where the old one was.
- The app says songs of an hour or more as 1:15:12 rather than 75:12, and an album’s or playlist’s length in minutes rounded to the nearest, as `ytm` does.
- The background player's memory no longer grows with every song played: it kept about half a megabyte of each until it stopped.
- After an update, music keeps playing even while another window or `ytm` is slow to let go of the old background player.
- In `ytm`, covers in iTerm2, WezTerm and Sixel terminals no longer vanish beside wide characters, such as a Japanese song title, a moment after showing.
- In `ytm`, the search box types at the terminal's own cursor, so input methods (Chinese, Japanese) show their candidates beside it rather than elsewhere on the screen.
- An empty playlist or album no longer says the songs you like will show up there; only Liked music does.
- In `ytm`, rows whose titles hold emoji such as 👩‍💻, 👍🏽 or ❤️ no longer run past the window's edge or out of line with the others in terminals that count such emoji by character, such as Terminal or any over SSH.
- On Linux, the desktop's player controls can no longer seek past the end of a song: a position past its length does nothing, as MPRIS asks, and a seek forward stops at the end.

## [0.2.0] - 2026-10-19

### Added

- Traditional Chinese: the app, its menus and the update window follow the system's language (or the app's, in System Settings on macOS).
- Linux and Windows downloads, amd64 and arm64: `install.sh` or a Debian package on Linux, a setup on Windows (not code-signed yet, so SmartScreen warns). They update themselves; the Debian package updates through `apt`.
- Background playback: music plays on when the window closes or the app quits, in a small background player that sleeps while paused, and lets go of the song's memory a minute into a pause (playing again then takes a moment). Quit and Stop Playback, in the app menu, stops it.
- `ytm`, the player in a terminal (queue, search, your library, the mouse, and covers in terminals that show images: Kitty, Ghostty, iTerm2, WezTerm, Sixel, or colored blocks; `YTM_IMAGES=off` turns them off) and a command line: `ytm status`, `ytm play`, `ytm next`, `ytm volume 50`, `ytm login`, `ytm help` for the rest. Homebrew and the Linux packages put it on the `PATH`; on Windows, turn on Use ytm in a terminal in Settings. Backspace takes the selected song out of its queue. To select text in it, hold Shift (Option in iTerm2, Fn in Terminal) while dragging.
- Start background player at login, in Settings (off by default; or `ytm autostart on`): the media keys and `ytm` work before the app is opened. Deleting the app on macOS or Linux turns it off at the next login; on Windows, turn it off before uninstalling.

### Changed

- After upgrading on macOS, sign in once more: the background player can't read the sign-in the app kept in the Keychain.
- Songs play through the app's own audio engine instead of AVPlayer: YouTube's Opus streams (about 130 kbit/s, 256 where YouTube Music has them) rather than AAC at 128. It plays on Linux and Windows too, with media keys and the desktop's player controls on Linux (MPRIS).

### Fixed

- Pages, search and your library that failed to load while offline load again by themselves once the computer is back online.
- yt-dlp installed with Homebrew or pipx is found by the background player, so songs that need it play.
- A song is queued only once: adding one already queued adds nothing, playing it next moves it after the current song, and a playlist that lists a song twice plays it once.

## [0.1.0] - 2026-10-16

### Added

- First release: Home, Explore, search, albums, playlists, library and liked songs, signed in with a browser cookie kept in the Keychain.
- Playback through AVPlayer, with the queue, shuffle, repeat and volume, and yt-dlp as a fallback.
- Themes, and themes of your own.
- Signed with a Developer ID and notarized: macOS opens it without asking.
- Updates itself: a check once a day, and Check for Updates… in the app menu.
