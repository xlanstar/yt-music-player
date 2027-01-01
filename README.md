<div align="center">

<img src="assets/icon/png/icon-256.png" width="96" alt="">

<h1>YT Music Player</h1>

**A lightweight, native YouTube Music player for macOS, Linux and Windows.**

[![Release](https://img.shields.io/github/v/release/xlanstar/yt-music-player?style=flat-square&label=release&labelColor=1D1B18&color=FFA630)](https://github.com/xlanstar/yt-music-player/releases/latest)
[![CI](https://img.shields.io/github/actions/workflow/status/xlanstar/yt-music-player/ci.yml?branch=main&style=flat-square&label=ci&labelColor=1D1B18)](https://github.com/xlanstar/yt-music-player/actions/workflows/ci.yml)
[![License](https://img.shields.io/github/license/xlanstar/yt-music-player?style=flat-square&label=license&labelColor=1D1B18&color=6F7A88)](LICENSE)

[Website](https://yt-music-player.lanstar.dev) · [Install](#install) · [Usage](docs/usage.md) · [Themes](docs/theme.md) · [Changelog](CHANGELOG.md)

</div>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/readme-hero-dark.jpg">
  <img src="docs/images/readme-hero-light.jpg" alt="YT Music Player's home page with the playing song's lyrics, and ytm in a terminal beside it at the same line">
</picture>

## Features

- **Light**: idle, about 65 MB of memory for the app and 7 MB for the background player, and no frames drawn.
- **Native**: a GPU-drawn UI in Go with [MyGo](https://mygo.egoist.dev). No Electron, and no webview but the sign-in window.
- **Your music**: Home, Explore, search, albums, artists, your library, liked songs, and playlists to make and fill.
- **Plays on**: close the window and the music stays, with the queue, shuffle, repeat and media keys.
- **Cover and lyrics views**: the cover, or the lyrics in time, filling the window.
- **In the terminal**: [`ytm`](docs/usage.md#ytm-in-a-terminal) plays and controls the same queue.
- **Themes**: pick one, or [write your own](docs/theme.md).

## How it works

Measured on an M4 Max; each link has the details.

- **Idle does nothing.** Paused, the app draws 0 frames and the background player wakes 0 times in 10 seconds. A script measures both, and memory, against [committed baselines](docs/performance.md#measuring).
- **The player is its own process.** `ytmd` takes about 7 MB idle and 14 MB [playing a song](docs/performance.md#the-background-player), with no window or UI toolkit in it.
- **Windows come and go.** The app and `ytm` are clients on a local socket: either can quit, crash or reconnect while the song plays. After an update, the new `ytmd` [takes over the queue](docs/daemon.md#versions-and-hand-off) and plays on.
- **Sound is decoded in Go.** YouTube's Opus goes through the project's own WebM parser and a pure-Go decoder, about 1050× faster than real time: [0.1% of a core](docs/performance.md#audio) while a song plays.
- **The next song is already open.** It is prepared in the last 20 seconds of the one playing, so [no silence](docs/daemon.md#gapless) separates them on macOS, at most 10.7 ms elsewhere.
- **Covers in the terminal.** `ytm` draws them with Kitty graphics, iTerm2 images, Sixel or half blocks, [whichever the terminal shows](docs/daemon.md#known-limitations). A small cover becomes Sixel in [about 40 µs](docs/performance.md#the-tuis-covers).

## Install

The app updates itself; apt and dnf update the `.deb` and `.rpm`.

### macOS

macOS 13 or later.

```sh
brew install --cask xlanstar/tap/yt-music-player
```

Or download the `.dmg` from [Releases](../../releases/latest).

### Linux

amd64 or arm64, with GTK 3, WebKitGTK (`webkit2gtk-4.1`) to sign in, and PulseAudio, PipeWire or ALSA.

```sh
curl -fsSL https://github.com/xlanstar/yt-music-player/releases/latest/download/install.sh | sh
```

Or download the `.deb` or `.rpm` from [Releases](../../releases/latest), which install what they need.

<details>
<summary>Updating the <code>.deb</code> from 0.5.0 or older</summary>

<br>

That package doesn't add the repository that apt updates from. Add it once, which also installs the latest version.

```sh
sudo wget -qO /usr/share/keyrings/yt-music-player.asc https://xlanstar.github.io/packages/yt-music-player.asc
sudo wget -qO /etc/apt/sources.list.d/yt-music-player.sources https://xlanstar.github.io/packages/yt-music-player.sources
sudo apt update && sudo apt install yt-music-player
```

</details>

### Windows

Windows 10 or later, x64 or Arm.

```powershell
winget install xlanstar.YTMusicPlayer
```

Or download the `-setup.exe` from [Releases](../../releases/latest).

> [!NOTE]
> The setup isn't code-signed: in SmartScreen, choose *More info → Run anyway*.

## Development

Requires Go 1.27+ and jq.

```sh
scripts/build.sh      # build the app into build/
go run ./cmd/ytmd     # run the background player
go run ./cmd/desktop  # run the app, in another terminal
prek run --all-files  # every check; must pass
```

Add `-tags placeholder` to both `go run` commands for an offline catalog, without an account or sound.

To contribute, start with [CONTRIBUTING.md](CONTRIBUTING.md); report vulnerabilities as [SECURITY.md](SECURITY.md) says.

More in the docs: [commands](docs/commands.md) · [architecture](docs/architecture.md) · [background player](docs/daemon.md) · [performance](docs/performance.md) · [releasing](docs/release.md) · [project rules](AGENTS.md)

## License

[MIT](LICENSE). Not affiliated with YouTube or Google.
