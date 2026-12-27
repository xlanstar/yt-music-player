# The `ytm` command line

`ytm` with a command does one thing and exits, for scripts, key bindings and status bars; without one it opens the player, where `?` lists the keys. Getting `ytm` on your `PATH`: [usage.md](usage.md#ytm-in-a-terminal).

## Commands

| Command | What it does |
|---|---|
| `ytm status [--json]` | Shows the song, volume, repeat, shuffle and account; [`--json`](#status---json) for scripts |
| `ytm watch --json` | Writes what `status --json` does, now and [at every change](#watch---json) |
| `ytm search <words...> [--json]` | Finds songs, albums and artists; [`--json`](#search---json) for scripts |
| `ytm play [words...]` | Plays; with words, plays the first song `search` finds for them |
| `ytm pause`, `toggle` | Pauses, or switches between playing and pausing |
| `ytm next` | Skips to the next song, from the last to the first |
| `ytm prev` | Goes back a song; more than 3 seconds in, restarts this one |
| `ytm seek <sec\|+sec\|-sec>` | Goes to a time in the song, or forward or back, in seconds: `90`, `+10`, `-10`, not `1:30` |
| `ytm volume <0-100\|+n\|-n>` | Sets the volume, or turns it up or down; unmutes too |
| `ytm like`, `unlike` | Likes the current song, or takes the like back; you need to be signed in |
| `ytm lyrics [--json]` | Shows the current song's lyrics and who wrote them down; [`--json`](#lyrics---json) for scripts |
| `ytm login` | Signs in through a window, or with [a `Cookie` header piped in](usage.md#sign-in) |
| `ytm logout` | Signs out |
| `ytm daemon start\|stop\|restart\|status` | Controls ytmd, the [background player](usage.md#background-player); `stop` stops the music, `restart` plays on if it was playing |
| `ytm autostart on\|off\|status` | Whether ytmd starts when you log in; changes nothing now |
| `ytm discord on\|off\|status` | Whether your Discord profile [shows the song playing](usage.md#discord) |
| `ytm logs` | Prints the paths of the log files, ytmd's first |
| `ytm version` | Prints the versions of `ytm` and of the ytmd running |
| `ytm help` | Lists the commands |

- `search`, `play`, `pause`, `toggle`, `next`, `prev`, `seek`, `volume`, `like`, `unlike`, `login`, `logout`, `discord on`, `discord off`, `daemon start` and `daemon restart` start ytmd when it isn't running; the others never do.
- The playback commands print nothing when they succeed, but for `play` with words, which says the song it found. With an empty queue, they succeed too, and nothing plays.
- The words to search for need no quotes. One starting with `-` is taken for an option, but for a lone `-`, unless it comes after `--`: `ytm play -- -Infinity`.
- `like`, `unlike` and `lyrics` take the current song, playing or paused. Liking a song already liked succeeds too, as does unliking one that isn't.
- Text follows the system's language, so scripts should read `--json` and exit codes instead. `LC_ALL=C` gives English.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Done: ytmd took the command. A song that then fails to load doesn't change it |
| 1 | Failed; stderr says why. Also when `search` finds nothing, `play` no song or `lyrics` none, and when `like`, `unlike` or `lyrics` has no current song |
| 2 | Unknown command or wrong arguments; stderr says how it is used |
| 3 | ytmd isn't running: `status`, `watch`, `lyrics`, `daemon status` and `discord status` only |

`daemon stop` exits 0 when ytmd wasn't running, and `autostart status` whether it is on or off.

An older ytmd still running after an update gets a warning on stderr; `ytm daemon restart` replaces it. When the two can't understand each other, `status`, `watch`, `lyrics` and the commands that control ytmd exit 1, and stderr says which to update.

## `status --json`

One line of JSON, here spread out by `jq`:

```json
{
  "running": true,
  "version": "0.7.0",
  "proto": 2,
  "compatible": true,
  "state": "playing",
  "position": 81.5,
  "duration": 213,
  "volume": 70,
  "muted": false,
  "repeat": "off",
  "shuffle": false,
  "song": {
    "id": "dQw4w9WgXcQ",
    "title": "Paper Moons",
    "artists": ["Ivy Calder"],
    "album": "Night Swim"
  },
  "queue": { "index": 3, "length": 42 },
  "account": { "signedIn": true, "name": "Lan" }
}
```

| Field | Type | Value |
|---|---|---|
| `running` | boolean | Whether ytmd runs |
| `version` | string | ytmd's version |
| `proto` | number | The version of the protocol ytmd speaks |
| `compatible` | boolean | Whether this `ytm` speaks it too |
| `state` | string | `playing` (also while the song loads), `paused`, or `idle` when the queue is empty |
| `position` | number | Seconds into the song, with a fraction |
| `duration` | number | The song's length in seconds; 0 when unknown |
| `volume` | number | 0 to 100; kept while muted |
| `muted` | boolean | Whether the sound is muted |
| `repeat` | string | `off`, `all` or `one` |
| `shuffle` | boolean | Whether shuffle is on |
| `song` | object or null | The current song; null when `idle` |
| `song.id` | string | Its YouTube video ID |
| `song.title` | string | Its title |
| `song.artists` | array of strings | All its artists in one string, as YouTube Music shows them; empty when unknown |
| `song.album` | string | Its album; `""` when unknown |
| `queue.index` | number | The song's place in the queue, from 0 |
| `queue.length` | number | How many songs the queue has |
| `account.signedIn` | boolean | Whether you're signed in |
| `account.name` | string | The account's name; can be `""` |

Fields can be missing, so check `song` or `running` first:

| When | Output | Exit code |
|---|---|---|
| ytmd isn't running | `{"running":false}` | 3 |
| ytmd and `ytm` can't understand each other | Only `running`, `version`, `proto` and `compatible`, which is false | 1 |
| Any other failure | Nothing | 1 |

## `watch --json`

Writes a line at once, then one whenever anything in it changes: a song, a pause, a seek, the volume, the queue's length, the account. Each line is whole, with the fields of [`status --json`](#status---json), so only the last one matters. Between changes it writes nothing and [uses no CPU](performance.md#ytm-commands).

- `position` is the one when the line was written, and its moving on writes no line: to show the time, count on from it while `state` is `playing`.
- Changes in quick succession may come as one line, and a line may repeat the one before but for `position`.
- It never starts ytmd. When ytmd isn't running, stops or restarts, the last line is `{"running":false}` and the exit code 3: run it again to go on, as status bars do.
- Ctrl+C and SIGTERM end it with exit code 0. Once nothing reads its output, it ends at the next change.

## `search --json`

One line of JSON, here spread out by `jq`, each list in YouTube Music's order:

```json
{
  "songs": [
    {
      "id": "dQw4w9WgXcQ",
      "title": "Paper Moons",
      "artist": "Ivy Calder",
      "album": "Night Swim",
      "seconds": 213
    }
  ],
  "albums": [
    { "id": "MPREb_x", "title": "Night Swim", "artist": "Ivy Calder", "year": 2024 }
  ],
  "artists": [{ "id": "UCx", "name": "Ivy Calder" }]
}
```

| Field | Type | Value |
|---|---|---|
| `songs`, `albums`, `artists` | arrays of objects | What was found; empty when nothing was, never null |
| `id` | string | A song's YouTube video ID, as `status --json`'s `song.id`; an album's or artist's ID on YouTube Music, `""` when unknown |
| `title`, `name` | string | The song's or album's title; the artist's name |
| `artist` | string | All its artists, as YouTube Music shows them; `""` when unknown |
| `album` | string | The song's album; `""` when unknown |
| `seconds` | number | The song's length; 0 when unknown |
| `year` | number | The album's year; 0 when unknown |

When all three are empty, the exit code is 1. Any other failure writes nothing on stdout.

## `lyrics --json`

One line of JSON, here spread out by `jq`:

```json
{
  "songId": "dQw4w9WgXcQ",
  "timed": true,
  "source": "Source: LyricFind",
  "lines": [
    { "text": "Paper moons above the bay", "start": 12.5, "end": 16.25 },
    { "text": "♪", "start": 16.25, "end": 30 }
  ]
}
```

| Field | Type | Value |
|---|---|---|
| `songId` | string | The current song's YouTube video ID, as `status --json`'s `song.id` |
| `timed` | boolean | Whether the lines have their times |
| `source` | string | Who wrote them down, as YouTube Music credits it; `""` when unknown |
| `lines` | array of objects | The lines; empty when the song has no lyrics, never null |
| `lines[].text` | string | The line: `""` parts verses, `♪` marks music without words |
| `lines[].start`, `lines[].end` | number | Seconds into the song, as `status --json`'s `position`; 0 when not `timed` |

When `lines` is empty, the exit code is 1. Any other failure, such as no current song or ytmd not running, writes nothing on stdout.

## Examples

These need [jq](https://jqlang.org). Bars that read a running command's lines take `watch --json`, with jq's `--unbuffered`; for others, `status --json` every second or so is [cheap](performance.md#ytm-commands) too. Neither starts ytmd. If a bar shows nothing, `ytm` may not be on the `PATH` it was started with: write its full path.

### Shell

```sh
# The song playing or paused, else nothing
ytm status --json | jq -r 'select(.song) | .song | [.title] + .artists | join(" – ")'

# A link to it
ytm status --json | jq -r 'select(.song) | "https://music.youtube.com/watch?v=" + .song.id'

# A link to the first song found
ytm search paper moons --json | jq -r '.songs[:1][] | "https://music.youtube.com/watch?v=" + .id'

# Pause in 30 minutes, without starting ytmd if it's gone by then
sleep 1800; ytm daemon status >/dev/null && ytm pause

# Pause while the Mac speaks, and play on only if a song was playing
if ytm status --json | jq -e '.state == "playing"' >/dev/null; then
  ytm pause; say "Time for a break"; ytm play
fi
```

### tmux

Save as `~/.config/tmux/ytm.sh` and make it executable (`chmod +x`). Doubling each `#` keeps tmux from reading a title's as its own formatting.

```sh
#!/bin/sh
ytm watch --json | jq --unbuffered -r '
  if .song then
    (if .state == "playing" then "▶ " else "⏸ " end)
    + (.song | [.title] + .artists | join(" – "))
    | gsub("#"; "##")
  else "" end'
```

tmux shows the script's last line and, once ytmd stops, runs it again every `status-interval`. In `~/.tmux.conf`, with the prefix then `P` to play or pause and `N` for the next song:

```tmux
set -g status-interval 2
set -g status-right-length 60
set -g status-right "#(~/.config/tmux/ytm.sh)"

bind P run-shell -b "ytm toggle"
bind N run-shell -b "ytm next"
```

### Waybar

Save as `~/.config/waybar/ytm.sh` and make it executable. Without a song its text is empty, which hides the module.

```sh
#!/bin/sh
ytm watch --json | jq --unbuffered -c '
  if .song then
    {
      text: (.song | [.title] + .artists | join(" – ")),
      tooltip: .song.album,
      alt: .state,
      class: .state
    }
  else { text: "" } end'
```

In `~/.config/waybar/config.jsonc`, with `"custom/ytm"` added to one of the `modules-` lists; `restart-interval` looks for ytmd again after it stopped, and `escape` is for titles with `&` or `<`:

```jsonc
"custom/ytm": {
  "exec": "~/.config/waybar/ytm.sh",
  "return-type": "json",
  "restart-interval": 2,
  "escape": true,
  "format": "{icon} {text}",
  "format-icons": { "playing": "▶", "paused": "⏸" },
  "max-length": 50,
  "on-click": "ytm toggle",
  "on-click-right": "ytm next",
  "on-scroll-up": "ytm volume +5",
  "on-scroll-down": "ytm volume -5"
}
```

In `~/.config/waybar/style.css`:

```css
#custom-ytm.paused { opacity: 0.6; }
```

### Sway and i3

Both leave the media keys to you, in `~/.config/sway/config` or `~/.config/i3/config`:

```
bindsym XF86AudioPlay exec ytm toggle
bindsym XF86AudioNext exec ytm next
bindsym XF86AudioPrev exec ytm prev
bindsym $mod+XF86AudioNext exec ytm seek +10
bindsym $mod+XF86AudioPrev exec ytm seek -10
```
