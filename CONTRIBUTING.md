# Contributing

Bug reports, fixes and translations are welcome. For a new feature or a change of behavior, open an issue first: the player stays small, and not every feature fits.

Report security problems [privately](SECURITY.md), not in an issue.

## Getting started

Install Go 1.27+, jq, [Bun](https://bun.sh) and [prek](https://prek.j178.dev), then:

```sh
prek install                            # check each commit and its message
go run -tags placeholder ./cmd/ytmd     # an offline catalog: no account, no sound
go run -tags placeholder ./cmd/desktop  # in another terminal
```

[docs/commands.md](docs/commands.md) has the other commands, and [docs/architecture.md](docs/architecture.md) shows where things are.

## Pull requests

- Keep to one change, and follow the [project rules](AGENTS.md#rules).
- `prek run --all-files --skip website/` passes; for the website, see [its checks](docs/website.md#checks). Text measures differently off macOS: if only layout tests or allocation budgets fail there, CI, which runs on macOS, decides.
- Add tests for what you fix or add ([docs/testing.md](docs/testing.md)).
- Changes to performance-sensitive code come with [measurements](docs/commands.md#performance).
- Say which systems you tried it on, and whether AI tools helped. You must have reviewed, and be able to explain, every line.

## Translations

Edit the language's file in `locales/`; `en.json` is the source and describes each message. Then run `go tool mygo generate .` and commit `locales/catalog_gen.go` with it. A new language also needs YouTube Music's code and words for it in `internal/ytmusic/language.go`; `TestEveryLanguageAsked` tells.

## Your account's data

Never commit or paste cookies, headers or anything else from your account, including in test data and logs.

By contributing, you agree to license your work under the [MIT License](LICENSE).
