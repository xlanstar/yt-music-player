# YT Music Player

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/readme-hero-dark.jpg">
  <img src="docs/images/readme-hero-light.jpg" alt="YT Music Player's home page, and ytm in a terminal beside it showing the same song and queue">
</picture>

A lightweight YouTube Music desktop player for macOS, Linux and Windows. Native, GPU-drawn UI in Go with [MyGo](https://mygo.egoist.dev): no Electron, no webview but the sign-in window, about 65 MB of memory, no frames drawn when idle.

- Home, Explore, search, albums, artists, playlists, your library and liked songs; add songs to your playlists, or start new ones
- Queue, shuffle, repeat, media keys
- Cover view: the song playing, its cover filling the window, with its lyrics and queue beside it
- Lyrics view: the song's lyrics alone, in time, filling the window
- Plays on in the background when the window closes; `ytm` plays and controls it from a terminal
- Themes, or [your own](docs/theme.md)

> Not affiliated with YouTube or Google.

## Install

| System | How |
|---|---|
| macOS 13+ | `brew install --cask xlanstar/tap/yt-music-player`, or the `.dmg` |
| Linux (amd64, arm64) | `curl -fsSL https://github.com/xlanstar/yt-music-player/releases/latest/download/install.sh \| sh`, the `.deb` or `.rpm` |
| Windows 10+ (x64, Arm) | `winget install xlanstar.YTMusicPlayer`, or the `-setup.exe` |

Downloads are on [Releases](../../releases). The app updates itself; apt and dnf update the `.deb` and `.rpm` from the package repository that installing them adds.

The `.deb` of 0.5.0 and older doesn't add the repository: add it once, which also installs the latest version.

```sh
# Debian, Ubuntu
sudo wget -qO /usr/share/keyrings/yt-music-player.asc https://xlanstar.github.io/packages/yt-music-player.asc
sudo wget -qO /etc/apt/sources.list.d/yt-music-player.sources https://xlanstar.github.io/packages/yt-music-player.sources
sudo apt update && sudo apt install yt-music-player
# Fedora
sudo curl -fsSLo /etc/pki/rpm-gpg/RPM-GPG-KEY-yt-music-player https://xlanstar.github.io/packages/yt-music-player.asc
sudo curl -fsSLo /etc/yum.repos.d/yt-music-player.repo https://xlanstar.github.io/packages/yt-music-player.repo
sudo dnf install yt-music-player
```

- **Linux** needs GTK 3, PulseAudio, PipeWire or ALSA for sound, and WebKitGTK (`webkit2gtk-4.1`) to sign in, which the packages install.
- **Windows** builds aren't code-signed: in SmartScreen, choose *More info → Run anyway*.

## Sign in

*Sign in* opens a window with Google's sign-in; once you're on YouTube Music there, the window closes and the app is signed in. Nothing to copy: the app keeps the window's session, which is kept in the macOS Keychain, or a private file in your config directory elsewhere, and goes only to YouTube Music. The window starts signed out and forgets everything when it closes. On Windows it needs the Microsoft Edge WebView2 Runtime, which Windows 10 and 11 have.

`ytm login` opens the same window from a terminal. Where no window can open, as over SSH, pipe in a signed-in session's `Cookie` header, copied from a browser's developer tools: `pbpaste | ytm login`. Copy it from a private window, then close the window: a YouTube tab that stays open replaces its session's cookies within minutes, and the copy stops working. After upgrading from 0.1 on macOS, sign in once more: the background player can't read the app's Keychain item.

If [yt-dlp](https://github.com/yt-dlp/yt-dlp) is installed (with Homebrew, pipx, or on your `PATH`), it plays songs the app can't play on its own, such as those made for kids. Installed other than with Homebrew, it also needs [Deno](https://deno.com).

## Background player and `ytm`

Songs play in a small background player, `ytmd`, which the app starts and which plays on when the window closes or the app quits; paused, it wakes nothing. *Quit and Stop Playback* in the app menu, or `ytm daemon stop`, stops it. *Start background player at login* in Settings (or `ytm autostart on`) has it ready for the media keys from login; deleting the app turns that off at the next login (on Windows, turn it off before uninstalling).

`ytm` is the player in a terminal, with covers where the terminal shows images (Kitty, Ghostty, iTerm2, WezTerm, Sixel, or colored blocks; `YTM_IMAGES=off` turns them off), and a command line for scripts: `ytm status [--json]`, `ytm play|pause|next|prev`, `ytm volume 50`, `ytm help` for the rest. Homebrew and the Linux packages put it on your `PATH`; on Windows, turn on *Use ytm in a terminal* in Settings. The macOS app has it at `/Applications/YT Music Player.app/Contents/Resources/ytm`. How it works: [docs/daemon.md](docs/daemon.md).

## Build from source

Requires Go 1.27+ and jq.

```sh
scripts/build.sh    # build for this system into build/
scripts/install.sh  # macOS: build and install with Homebrew, as the cask does
```

## Development

```sh
go run ./cmd/ytmd                                          # the background player; Ctrl+C stops it
go run ./cmd/desktop                                       # the app, in another terminal
go run ./cmd/ytm                                           # the terminal player, in another terminal
go run -tags placeholder ./cmd/ytmd                        # offline fake catalog, no audio (both with the tag)
YT_SOURCE_DELAY=800ms go run -tags placeholder ./cmd/ytmd  # with loading states
YT_LOG=debug go run ./cmd/ytmd                             # why fetches, sign-ins or streams failed; ytm logs shows where
prek run --all-files                                       # every check; must pass
```

Tools are pinned in `.tool-versions`; `prek install` adds the checks as pre-commit and commit-msg hooks. Project rules: [AGENTS.md](AGENTS.md); layout: [docs/architecture.md](docs/architecture.md). Releasing: [docs/release.md](docs/release.md). Performance: [docs/performance.md](docs/performance.md).

## License

[MIT](LICENSE)
