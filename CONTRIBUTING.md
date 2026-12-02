# Contributing

Thanks for helping! Issues and pull requests in English or Chinese are both fine.

## Before you start

- For anything bigger than a small fix, open an issue first so we can agree on the approach.
- Keep pull requests focused: one change per PR.

## Server (`server/`)

- Go 1.26+ (`GOTOOLCHAIN=auto` works if your local Go is older).
- `go test ./...` must pass. Storage changes must keep the Memory and MySQL stores in sync; the contract tests in `internal/store/contract_test.go` run against both (`XALFRED_TEST_DSN=... go test ./internal/store/` for MySQL).
- Schema changes go in a new file under `internal/store/migrations/` — never edit a migration that has already shipped.
- Run `gofmt` on the files you touch.

## App (`app/`)

- `project.yml` is the source of truth; run `xcodegen generate` after adding or removing files. Don't hand-edit `XAlfred.xcodeproj`.
- User-facing strings live in `l10n/strings.py` (English, Simplified Chinese, Italian). Run `python3 l10n/strings.py` to regenerate the `.strings` files.
- `(cd XAlfredKit && swift test)` must pass, and the app must build for the simulator with `CODE_SIGNING_ALLOWED=NO`.

## License

By contributing you agree that your contributions are licensed under the [AGPL-3.0](LICENSE).
