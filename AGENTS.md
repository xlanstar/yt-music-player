# YT Music Player

An efficient, lightweight YouTube Music desktop player with a modern UI, written in Go 1.27 with MyGo native UI. Songs play in a background player, `ytmd`, which the Desktop and `ytm` (terminal player and command line) control.

## Rules

- Read the relevant [docs](#documentations) and [skills](.agents/skills/) first.
- `prek` must pass.
- Idle does nothing: no frames, no wake-ups; wait on events, never poll or tick.
- Back performance changes with measurements: budgets, benchmarks, footprint.
- Reuse code wherever possible.
- Readable code over comments: comment only the deciding why; measurements and history go in the commit body.
- Extensible and maintainable, but build no more than asked.
- Every change updates the docs, in place. Docs and comments stay concise and cite rather than repeat, so nothing drifts: one fact in one place, code cites `docs/<page>.md#anchor`. `docs/` holds only what is built; what is not goes in `roadmap/`.
- Every change users can see gets an entry under `## [Unreleased]` in `CHANGELOG.md`.
- Commit subjects are imperative (`feat(player): add shuffle`).
- One word for one thing: ytmd, the Desktop, `ytm`, a front-end (the Desktop or `ytm`); sign in to the account, log in only to the OS.
- Log at debug, only on failure paths: IDs and errors, never credentials, cookies, headers, visitorData or stream URLs.

## Documentations

- `README.md`: what the player is, installing, building from source
- `CONTRIBUTING.md`: for contributors: getting started, pull requests, translations
- `SECURITY.md`: reporting vulnerabilities, and what counts as one
- `docs/usage.md`: for users: signing in, songs that need yt-dlp, `ytm`, the background player
- `docs/cli.md`: for users: `ytm`'s commands, exit codes, `status --json`, `watch --json`, examples for tmux, Waybar and others
- `docs/commands.md`: running, building, live checks, assets, releasing, measuring
- `docs/architecture.md`: every package, the data flow, the Desktop's files and rules
- `docs/daemon.md`: ytmd: what each binary links, threading, protocol, saved state
- `docs/testing.md`: test rules, the Desktop's test apps, golden files
- `docs/performance.md`: performance rules and why, measuring, memory
- `docs/benchmarks.md`: benchmark and budget rules, binary size
- `docs/theme.md`: themes and theme files
- `docs/brand.md`: the identity
- `docs/release.md`: releasing, signing, updates, Homebrew, winget, the package repository
- `docs/website.md`: the website: its pages, look, hosting, checks and deploying
- `roadmap/daemon.md`: what ytmd still needs checked on real installs
- `CHANGELOG.md`: changes users notice, by version
