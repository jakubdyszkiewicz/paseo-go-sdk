# Project instructions

This is a standalone Go module, `github.com/jakubdyszkiewicz/paseo-go-sdk`: a
client for the Paseo daemon's WebSocket protocol. Keep its dependencies few.

Use mise for development tasks. Run `mise install` for the configured tools
and `mise tasks` for the complete list:

- `mise run fmt` — format Go source.
- `mise run check` — check gofmt, run `go vet` and golangci-lint (`.golangci.yml`).
- `mise run test` — run `go test -race ./...`.
- `mise run schema` — install the exporter and export
  `protocol/schema/protocol.json` from `@getpaseo/protocol`.
- `mise run generate` — regenerate `protocol/protocol.gen.go` and
  `protocol/version.gen.go` from `protocol/schema/protocol.json`.

Run `mise run check` and `mise run test` before committing.

- `protocol/protocol.gen.go` is generated: never edit `*.gen.go` by hand.
  Change the Paseo version in `protocol/schema/export/package.json` (and its
  lock file) or `export.mjs`, then run `mise run schema`
  and `mise run generate`, and commit the regenerated files. A clean
  `git diff` after `mise run generate` means the generated code is current.
- `TestLiveDaemon` (`live_test.go`) needs a real, disposable Paseo daemon with
  the mock provider and a registered Git project; it is skipped unless
  `PASEO_SDK_TEST_ENDPOINT` is set (see `README.md`). Unit tests must use the
  `paseotest` fake daemon and never reach a real one.
- Update `README.md` when the public API, the method table or the tasks change.
- Versioning is SemVer on v0 (see `README.md`): a Paseo update or a breaking
  change is a minor release, a compatible change a patch release. Update the
  SDK/Paseo table in `README.md` when the Paseo version changes.
