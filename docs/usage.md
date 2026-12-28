# Using the player

## Sign in

*Sign in* opens a window with Google's sign-in, which closes once you're signed in to YouTube Music. The session is kept in the macOS Keychain, or elsewhere in a private file in your config directory, and goes only to YouTube Music.

`ytm login` opens the same window from a terminal. Where no window can open, as over SSH, pipe in the `Cookie` header of a signed-in session instead:

1. In a private browser window, sign in to YouTube Music.
2. Copy the `Cookie` header of a request to it from the developer tools.
3. Close the window: a YouTube tab left open replaces the session's cookies within minutes, and the copy stops working.
4. Pipe the copy in: `pbpaste | ytm login` on macOS.

## Search

As you type, YouTube Music's suggestions show under the search field, in the app and in `ytm`: pick one with ↑ and ↓ and press enter, or click it. Enter with none picked searches for what you typed, and Esc closes the list.

## Songs that don't play

Some songs, such as those made for kids, play only with [yt-dlp](https://github.com/yt-dlp/yt-dlp) installed: with Homebrew, pipx, or on your `PATH`. Installed other than with Homebrew, it also needs [Deno](https://deno.com).

## `ytm` in a terminal

`ytm` alone opens the player; its commands, for scripts and status bars such as tmux's: [cli.md](cli.md). Where it is depends on how you installed the app:

| Installed with | `ytm` |
|---|---|
| Homebrew, `.deb`, `.rpm` | On your `PATH` |
| Linux `install.sh` | In `~/.local/bin`, which must be on your `PATH` |
| macOS `.dmg` | `/Applications/YT Music Player.app/Contents/Resources/ytm` |
| Windows setup | Turn on *Use ytm in a terminal* in Settings, then open a new terminal |

The Lyrics tab, or `L`, shows the playing song's lyrics in time with it: click a line, or pick one with ↑ and ↓ and press enter, to play from there. `?` lists every key.

Covers show as images where the terminal can, else as colored blocks; `YTM_IMAGES=off` turns them off.

## Background player

Songs play on when the window closes or the app quits. *Quit and Stop Playback* in the app menu, or `ytm daemon stop`, stops them.

*Start background player at login* in Settings, or `ytm autostart on`, has the media keys ready from login. On Windows, turn it off before uninstalling the app.

How it works: [daemon.md](daemon.md).

## Discord

Turn on *Show songs on Discord* in Settings, or run `ytm discord on`, and your Discord profile shows the song playing: its title, artist, album, cover and progress, and a link to it on YouTube Music. Whoever sees your profile sees them, so it is off until you turn it on.

Discord's desktop app must be open on the same computer; opened mid-song, it shows the next one. If nothing shows, check that Discord's own activity settings share your activity. Pausing clears it.
