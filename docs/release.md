# Releasing

One command to release, one workflow on GitHub, one approval to publish to GitHub, Homebrew, winget, apt and dnf. Releases are for macOS (universal), Linux and Windows (amd64 and arm64 each), with ytmd and ytm. The macOS app is signed with a Developer ID and notarized; no certificate signs the Windows app, so SmartScreen warns at first run.

- **The minimum macOS** is `macos.minimumSystemVersion` in `mygo.json` (13.0, Ventura), which sets the app's `LSMinimumSystemVersion` and, through `scripts/build.sh`, the Helper's. It matches what the Go toolchain targets (Go 1.27: macOS 13), whose programs do not run on older systems. The README, the cask (`depends_on macos:`) and the website (`src/lib/site.ts`) state it too: raise them together.
- **The version** is `version` in `mygo.json`, the only place it is written: the app reads it, `mygo build` puts it in `Info.plist`, the disk image's name and the update manifest, `scripts/build.sh` in ytmd and ytm. `0.0.0` means never released.
- **A release** is an annotated tag `vX.Y.Z` on `main` or [a branch `X.Y`](#older-versions), made only by `scripts/release.sh`. Tags are never moved, deleted or reused.
- **Semantic Versioning**, before 1.0: `minor` for features and changes of behavior, `patch` for fixes only. From `0.0.0`, `minor` makes `v0.1.0`.
- **CHANGELOG.md**: each change users notice goes under `## [Unreleased]`, in the same change as the code. That section becomes the release's notes, on GitHub and in the app's update window.

## Making a release

```sh
scripts/release.sh minor        # or patch, major
```

From a clean `main` equal to `origin/main`, a non-empty Unreleased section and `updates` in `mygo.json`, it shows the next version and its notes and asks first. Then it runs `prek run --all-files`, moves Unreleased under `## [X.Y.Z] - <date>`, sets the version in `mygo.json`, commits `chore(release): vX.Y.Z`, tags, and pushes `main` and the tag at once (`--atomic`).

The tag starts `.github/workflows/release.yml` (`gh run watch` follows it):

1. **tag**: `scripts/release.sh check` refuses a tag that is not `vX.Y.Z`, differs from `mygo.json`, has no CHANGELOG section or is on neither `main` nor `X.Y`, and a `mygo.json` without `updates`.
2. **checks**: waits for the CI run of the tag's commit, which the push started, rather than checking twice; the builds run meanwhile, and only the draft waits for it.
3. **macos**, in the `release` environment: `scripts/build.sh -platform darwin/universal -sign <identity>` builds the helpers for both architectures into one app, signs it with the hardened runtime, notarizes and staples it and the disk image, and signs the update with `MYGO_UPDATER_PRIVATE_KEY`. It checks the signatures, the tickets and that ytmd and ytm are universal, and keeps `YT-Music-Player-X.Y.Z-macos-universal.dmg` and the update files.
4. **linux-windows**, a job per system on Ubuntu, in the `release` environment: `scripts/build.sh -platform linux/amd64,linux/arm64` (or `windows/…`) cross-compiles everything (MyGo needs no cgo) and signs the updates; NSIS makes the Windows installers; `scripts/subscribe-packages.sh` [subscribes](#the-package-repository) packages. It checks architectures, consoles (none for `ytmd.exe`) and the packages' files, and keeps the `.deb`s, `.rpm`s, `-setup.exe`s, Linux's `install.sh` and the update files.
5. **draft**: gathers the build jobs' files, refusing a name two of them made, writes `SHA256SUMS` of them all, attests their provenance (public repositories), then creates the **draft** release with the files and the notes.
6. **publish**, in the `publish` environment, waits for its reviewer's approval, then runs `scripts/release.sh publish X.Y.Z` (below) on macOS, for `brew style`.
7. **packages**, once `publish` made it the latest release, runs `scripts/release.sh packages X.Y.Z` on Ubuntu, in the `packages` environment ([the package repository](#the-package-repository)).
8. **website**, once `publish` made it the latest release, deploys the site at the tag ([website.md](website.md#deploying)).

Before approving, check the draft: download its files, `shasum -a 256 -c SHA256SUMS`, and on each system:

- **macOS:** the app opens without Gatekeeper asking (`spctl -a -vv` says `source=Notarized Developer ID`); sign in, play a song, close the window: the song plays on, Now Playing shows *YT Music Player Helper*, and `"/Applications/YT Music Player.app/Contents/Resources/ytm" status` shows it.
- **Linux:** `sh install.sh` the archive next to it, `sudo apt install ./YT-Music-Player-X.Y.Z-linux-amd64.deb`, or on Fedora `sudo dnf install ./YT-Music-Player-X.Y.Z-linux-amd64.rpm`, then `ytm version` and `ytm status` from the PATH (`~/.local/bin/ytm` or `/usr/bin/ytm`); the packages installed `/etc/apt/sources.list.d/yt-music-player.sources` or `/etc/yum.repos.d/yt-music-player.repo`.
- **Windows:** run the setup through SmartScreen's *More info → Run anyway*, then `"%LOCALAPPDATA%\Programs\YT Music Player\ytm.exe" status`.

Then approve: the run's page → *Review deployments* → `publish` → *Approve and deploy*. *Reject*, or no answer within 30 days, publishes nothing.

`scripts/release.sh publish X.Y.Z` checks that the draft has every platform's downloads and `update-<platform>.json`, that `SHA256SUMS` lists every file and matches it, and each manifest against the version and the files it links to; publishes the release as the latest; then runs `channels`: Homebrew, winget. **Publishing ships the update**: installed apps read the latest release's manifest, never a draft's.

## Older versions

`minor` and `major` also push a branch for the version they leave, `X.Y` at its last release: releasing `0.3.0` after `0.2.1` makes `0.2` at `v0.2.1`.

To patch it, cherry-pick fixes into `X.Y` (or open a pull request against it), note them under its Unreleased, then run `scripts/release.sh patch` on `X.Y`. The release is published but not marked latest, so installed apps, Homebrew and winget stay on the newer version.

## The helpers

`ytmd` and `ytm` ship as MyGo [platform resources](https://mygo.egoist.dev/docs/distribution.md#platform-resources): `scripts/build.sh` builds them into `resources/<platform>/` (ignored by git) as `mygo build` builds the app (no cgo, `-trimpath`, stripped, `mygo.json`'s version), then runs `mygo build`, which copies each target's directory into its app, signs it and merges `darwin/universal`'s two. A bare `mygo build` ships whatever an earlier run left there, or nothing.

- **macOS**: `Contents/Resources/YT Music Player Helper.app` (ytmd in a bundle of its own, `dev.lanstar.ytmusicplayer.daemon`, `LSUIElement`, the app's icon) and `Contents/Resources/ytm`. Now Playing shows the bundle's name, which is not the app's: LaunchServices registers nested apps too and would find two *YT Music Player*s.
- **Linux**: `ytmd`, `ytm` and `ytmd.service` (`packaging/linux/`, for the packages' `/opt/yt-music-player`; `ytm autostart on` writes the real one) beside the app. `mygo.json`'s `linux.command` links `ytm` on the PATH to the app, which runs the `ytm` beside it when started under that name.
- **Windows**: `ytmd.exe` (`-H=windowsgui`, no console) and `ytm.exe` beside the app. The media overlay shows the app's name and icon: ytmd's AppUserModelID is the app's path, its Start menu entry's. The installer can neither stop ytmd nor remove the login entry or the `Path` entry: before uninstalling, choose *Quit and Stop Playback* and turn both settings off.

`ytm login` runs the app beside it with `--sign-in` for its sign-in window ([architecture.md](architecture.md#the-desktop)): `Contents/MacOS/YT Music Player` on macOS, `yt-music-player` on Linux, `YT Music Player.exe` on Windows. The window is the app's only web page: the Windows app links WebView2, and `mygo.json`'s `linux.webview` has the Linux packages depend on WebKitGTK.

## Security

Only the workflow's `draft` and `publish` jobs can write to the repository; the others read only, checkouts keep no credentials, and actions are pinned by commit, which Dependabot (`.github/dependabot.yml`) bumps weekly with the Go modules. The signing secrets are in the `release` environment, which only `v*` tags can use, and only the steps that sign read them.

`TAP_TOKEN`, which writes only the tap, and `WINGET_TOKEN` are in the `publish` environment, whose job waits for approval. That job runs komac at a version pinned with its SHA-256, which Dependabot does not bump: change both in the workflow.

`PACKAGES_TOKEN` and `PACKAGES_GPG_KEY` are in the `packages` environment, without a reviewer, as a second job in `publish` would wait for a second approval. The workflow runs it only after `publish`, but any workflow of a `v*` tag may use it, as `release`: only those who may create `v*` tags can reach them.

## When something fails

| Where | What to do |
|---|---|
| `release.sh`, before the push | Nothing is pushed. A failed commit restores `mygo.json` and `CHANGELOG.md`; a failed push keeps the commit and tag local, push them again with the command it prints. |
| The workflow, something flaky | Re-run the failed jobs; for `checks`, CI's run first. A rerun replaces the files of its draft, never of a published release. |
| The workflow, signing | A secret is missing, expired or revoked: replace it ([signing](#signing-and-notarization), [updates](#updates)) and re-run the failed jobs. |
| The workflow, notarization | `Invalid`: the job's log has the submission ID, and `xcrun notarytool log <id> --keychain-profile notary` on your Mac says why. Fix on `main` and release the next patch. |
| The workflow, a real bug | Reject the publish job, delete the draft if there is one, fix on `main`, and release the next patch. The failed tag stays, unreleased. |
| `publish`, its checks | Nothing is published: a missing or wrong file is a real bug, as above. Without `TAP_TOKEN` or `WINGET_TOKEN`, add it and re-run the job. |
| `publish`, Homebrew or winget | The release is published; the log says which channel failed. Fix, then re-run the job, which then only runs `channels`, or run `scripts/release.sh tap\|winget X.Y.Z`. A winget pull request already open for the version is left as it is. The website deploys once the job passes. |
| `packages` | The release is published; the package repository keeps the last version. Without `PACKAGES_TOKEN` or `PACKAGES_GPG_KEY`, add it and re-run the job. A re-run runs the tag's code: for a fix on `main`, run `scripts/release.sh packages X.Y.Z` on Linux. A failed `publish` also skips it: re-run that job first. |
| `website` | The release is published. A re-run runs the tag's workflow: for a fix on `main`, run Website by hand from `main` ([website.md](website.md#deploying)). |
| apt or dnf, just after `packages` | *Hash Sum mismatch* or a missing file: GitHub Pages' cache mixes old and new files for minutes. Run the update again later. |
| `publish`, GitHub down | Re-run the job, or run `scripts/release.sh publish X.Y.Z` with a `gh` login that can write the repository. |
| A published release | Never replace its files. Fix on `main` and release the next patch, which installed apps update to; edit the old release's notes to point to it. |

## Once, on GitHub

- Push the repository with `main` as its default branch, **public**: apps read their updates from its latest release without credentials.
- Settings → Rules: protect `main` and branches `[0-9]*.[0-9]*` (require the CI check, no force pushes) and tags `v*` (no updates or deletions; restrict creations, yourself bypassing it).
- Settings → General → Releases: turn on release immutability, so that a published release's files and tag cannot change.
- Settings → Environments: `release`, its deployment branches and tags limited to the tag rule `v*`, with the secrets of [signing](#signing-and-notarization) and [updates](#updates).
- Settings → Environments: `publish`, limited to `v*` likewise, *Required reviewers* yourself, and the secrets:
  - `TAP_TOKEN`: a fine-grained token with *Contents: Read and write* on `xlanstar/homebrew-tap` only. Renew it before it expires.
  - `WINGET_TOKEN`: fork [microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs) to your account, where komac pushes its branches, and make a classic token with the `public_repo` scope, as komac asks. Renew it before it expires. Then submit [the first version](#winget) by hand.
- Settings → Environments: `packages`, limited to `v*`, with the secrets `PACKAGES_TOKEN` and `PACKAGES_GPG_KEY` of [the package repository](#the-package-repository), which needs the repository `xlanstar/packages` first.
- Settings → Environments: `website`, limited to `main` and `v*`, with the secrets `CLOUDFLARE_API_TOKEN` (an account API token from the *Edit Cloudflare Workers* template, limited to this account and the zone `lanstar.dev`) and `CLOUDFLARE_ACCOUNT_ID`.
- Anyone can check a download: `gh attestation verify YT-Music-Player-X.Y.Z-macos-universal.dmg --repo xlanstar/yt-music-player`.

## Signing and notarization

Releases are signed with `Developer ID Application: PENG HUAN CHENG (LJJN3L2PS6)` and notarized, so Gatekeeper opens them. Only the workflow signs: `mygo.json` has no signing settings, so `scripts/build.sh` signs ad hoc on any Mac and needs no credentials; the macos job passes `-sign` and adds `macos.notarize`, with its keychain, to its checkout's `mygo.json`.

The `release` environment's secrets:

```sh
# Keychain Access → My Certificates → Developer ID Application: … → Export, a .p12 with a password
base64 -i developer-id.p12 | gh secret set MACOS_CERTIFICATE --env release
rm developer-id.p12
gh secret set MACOS_CERTIFICATE_PASSWORD --env release
gh secret set APPLE_ID --env release             # the developer account's Apple ID
gh secret set APPLE_APP_PASSWORD --env release   # account.apple.com → Sign-In and Security → App-Specific Passwords
```

On your Mac, once, for `notarytool log` and to try a signed build (the password is the app-specific one):

```sh
xcrun notarytool store-credentials notary --apple-id <Apple ID> --team-id LJJN3L2PS6
scripts/build.sh -platform darwin/universal -sign "Developer ID Application: PENG HUAN CHENG (LJJN3L2PS6)"
xcrun notarytool submit build/darwin-universal/yt-music-player-X.Y.Z.dmg --keychain-profile notary --wait
```

The certificate expires after five years, and a revoked app-specific password fails notarization: replace its secret. A new certificate of the same team keeps the app's identity, so the Keychain still trusts it.

## Updates

The app updates itself ([MyGo's updates](https://mygo.egoist.dev/docs/updates.md)) from `mygo.json`'s `updates`: it reads `update-<platform>.json` of `updates.github`'s latest release, checks the archive's or delta's Ed25519 signature against `updates.publicKey`, and replaces itself. The relaunched app hands off to its own ytmd ([docs/daemon.md](daemon.md#versions-and-hand-off)).

It never replaces a package in `/opt`, which apt or dnf updates ([the package repository](#the-package-repository)), nor on Windows an app the setup did not install.

The build jobs sign the updates with the secret key:

```sh
go tool mygo keygen   # prints where it wrote mygo-update.key and mygo-update.pub
gh secret set MYGO_UPDATER_PRIVATE_KEY --env release < <dir>/mygo-update.key
```

- Keep `mygo-update.key` in a password manager too, never in the repository: installed apps accept only updates signed with it, so losing it strands them, and whoever has it can ship code to every user.
- Never change `updates.publicKey` alone: apps of the old key would refuse the next update.
- Without the secret key `mygo build` warns and writes no update; the build jobs then fail rather than release a version nothing updates to.
- Builds on your Mac, without the key, write no update files but Linux's archive.

## Homebrew

`brew install --cask xlanstar/tap/yt-music-player` installs from [xlanstar/homebrew-tap](https://github.com/xlanstar/homebrew-tap).

- `packaging/homebrew/yt-music-player.rb` is the cask's template. Its `Casks/yt-music-player.rb` in the tap is only written by `scripts/release.sh tap X.Y.Z`; change the template, never the tap.
- `tap` uses the disk image of the published release, as users download it, never a draft's; it refuses an older version than the tap's and commits nothing when nothing changed, so it can always run again, after a fix to the template too.
- `tap` clones and pushes the tap with `TAP_TOKEN` in the workflow, else with your `gh` login; `brew style` checks the cask first when Homebrew is installed.
- The app updates itself, also when brew installed it: the cask says `auto_updates true`, and brew, which compares the installed app's version, upgrades only an app that did not update (Homebrew 6 and later; older versions with `--greedy`).
- `scripts/install.sh [-universal]` installs this checkout through the same cask, from a local tap (`local/yt-music-player`) and the local disk image, its quarantine removed, as it is signed ad hoc. The app still updates itself to a newer release.
- The cask links `ytm` into Homebrew's `bin`, and `brew uninstall` (upgrades too) first stops the background player with it. The LaunchAgent stays, for upgrades; without the app it removes itself at the next login. `--zap` removes it at once and forgets the sign-in (the Keychain item `yt-music-player`), settings, themes, the player's state and caches.
- After a release: `brew update && brew outdated --cask` lists nothing for an app that updated itself, and `brew audit --cask --online xlanstar/tap/yt-music-player`.

## winget

Not in winget yet: [the first version's pull request](https://github.com/microsoft/winget-pkgs/pull/501644) waits for a moderator. Once it is merged, offer the command in README's Install and as Windows' `command` in `website/src/lib/site.ts`.

`winget install xlanstar.YTMusicPlayer` installs the setup for the machine's architecture, per user, as the downloads do; winget accepts it unsigned.

- `scripts/release.sh winget X.Y.Z` has [komac](https://github.com/russellbanks/Komac) open a pull request to [microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs) with the published setups, from the latest merged version's manifests: nothing when winget-pkgs has the version, and in the workflow nothing when a pull request for it exists already (elsewhere komac asks). winget-pkgs' checks and moderators then merge it.
- The app updates itself, also when winget installed it, and rewrites the version that Settings → Apps shows, which winget compares: `winget upgrade` updates only an app that did not.
- `komac update` needs a version in winget-pkgs: until the first is merged, `winget` only says so. Submit it once, by hand, for the latest release, and answer komac's questions (`Scope` is `user`):

```sh
url=https://github.com/xlanstar/yt-music-player/releases/download/vX.Y.Z/YT-Music-Player-X.Y.Z-windows
komac new xlanstar.YTMusicPlayer --version X.Y.Z --urls "$url-amd64-setup.exe" "$url-arm64-setup.exe" \
  --package-locale en-US --publisher xlanstar --package-name "YT Music Player" --moniker yt-music-player \
  --publisher-url https://github.com/xlanstar --package-url https://github.com/xlanstar/yt-music-player \
  --license MIT --license-url https://github.com/xlanstar/yt-music-player/blob/main/LICENSE \
  --short-description "A lightweight YouTube Music player" --submit   # with WINGET_TOKEN as the token it asks for
```

## The package repository

apt and dnf update the Debian and RPM packages from `xlanstar/packages`, which GitHub Pages serves at `https://xlanstar.github.io/packages/`: the latest two versions' packages for both architectures, in `apt/` (a flat repository, `InRelease` signed) and `rpm/` (packages and `repodata/repomd.xml` signed), and the files to subscribe by hand, as README does.

- The packages subscribe: they install `packaging/linux/yt-music-player.sources` in `/etc/apt/sources.list.d/` and the public key `packaging/linux/yt-music-player.asc` in `/usr/share/keyrings/`, or `yt-music-player.repo` in `/etc/yum.repos.d/` and the key in `/etc/pki/rpm-gpg/`, which dnf asks to import at the first update.
- `mygo.json` adds neither files outside `/opt` nor maintainer scripts: `scripts/subscribe-packages.sh` repacks them in the linux job, with dpkg-deb and rpmbuild. The sources are plain files, not conffiles: removing the package removes them, and each update rewrites them, edits and all.
- The `.deb` of 0.5.0 and older does not subscribe (the first `.rpm`, 0.6.0's, does): its users run README's commands once. They write the same files, which the next package then owns.
- `scripts/release.sh packages X.Y.Z` downloads the published packages, checks them against `SHA256SUMS`, signs the RPM packages (so their bytes differ from the release's) with rpm 6's signature and the v4 one rpm before 6 (Fedora 42) needs (`--rpmv4`; it fails without it), writes and signs the metadata with apt-ftparchive and createrepo_c, and force-pushes it all as one commit.
- The latest two versions: the one before stays for lists fetched before the push, as `apt update`'s long before `apt upgrade`. Older ones stay on GitHub Releases, to install by hand. `packages` refuses a version older than the repository's and does nothing when it has the version and the same setup files.
- Rerunning `packages` for the current version re-signs RPMs that lack the v4 signature, their signatures removed first: rpmsign skips a package its key signed already.
- It runs on Linux (on Ubuntu, `apt-utils createrepo-c rpm`), with `PACKAGES_TOKEN` and `PACKAGES_GPG_KEY` in the workflow, else with gh's login and the key in gpg's keyring.
- After a release: `sudo apt update && apt policy yt-music-player`, or `dnf check-update yt-music-player`, shows the new version.
- Keep the secret key in a password manager too: subscribers trust only it, and a new one reaches them only in a package signed with the old.

Once, before the first release with it: create the repository, its key and the `packages` environment's secrets, then commit the public key, without which `scripts/release.sh` releases nothing.

```sh
gh repo create xlanstar/packages --public --add-readme   # then its Settings → Pages: Deploy from a branch, main, / (root)
gpg --batch --passphrase '' --quick-gen-key 'YT Music Player packages' rsa4096 sign never
gpg --armor --export 'YT Music Player packages' > packaging/linux/yt-music-player.asc
gpg --armor --export-secret-keys 'YT Music Player packages' | gh secret set PACKAGES_GPG_KEY --env packages
gh secret set PACKAGES_TOKEN --env packages   # a fine-grained token, Contents: Read and write on xlanstar/packages only
```
