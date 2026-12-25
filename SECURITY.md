# Security

## Reporting a vulnerability

[Report it privately](https://github.com/xlanstar/yt-music-player/security/advisories/new), never in a public issue. Include the version (`ytm version`), your system, the steps to reproduce it and what an attacker gains.

**Never send your cookies or credentials.** If they leaked, sign out of that session in your [Google Account](https://myaccount.google.com/device-activity).

Expect an answer within 7 days. Once a fix is released, the advisory is published and credits you, unless you'd rather not be named.

## Supported versions

Only the [latest release](https://github.com/xlanstar/yt-music-player/releases/latest) gets security fixes.

## Scope

Of most interest:

- Credentials leaking to logs, other users or any server but YouTube Music's
- Getting an installed app to accept a forged update, or tampering with the release workflow or package repository
- Another user of the computer reaching ytmd's socket
- Code execution or file access through what the player reads: responses, audio, images, theme files

Not vulnerabilities here:

- Anything that needs code already running as you, or as an administrator. On Linux and Windows, the session is in a file only your user can read, not encrypted.
- The Windows setup not being code-signed, which is known
- Problems in YouTube, or in yt-dlp or Deno, which you install yourself: report them there
