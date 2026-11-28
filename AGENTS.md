# Project instructions

This is a standalone Go module, `github.com/jakubdyszkiewicz/paseo-go-sdk`: a
client for the Paseo daemon's WebSocket protocol. Keep its dependencies few.

Use mise for development tasks. Run `mise install` for the configured tools
and `mise tasks` for the complete list:

- `mise run fmt` — format Go source.
- `mise run check` — check gofmt, run `go vet` and golangci-lint (`.golangci.yml`).
- `mise run test` — run `go test -race ./...`.
- `mise run test:integration` — run the integration tests against a Paseo
  daemon in Docker.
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
- Test the SDK mainly with the integration tests in `integration/` (its own
  module): they run against a real Paseo daemon that Testcontainers starts
  from `integration/Dockerfile` at `protocol.PaseoVersion`, and need Docker.
  Cover a new or changed operation there, and run `mise run test:integration`
  before committing a change to an operation, the client or the Paseo
  version. Point `PASEO_SDK_TEST_ENDPOINT` only at a disposable daemon (see
  `README.md`).
- Unit tests must never reach a real daemon. Use them, with the `paseotest`
  fake, only for what a real daemon cannot easily be made to do; do not
  assert request shapes against the fake.
- Update `README.md` when the public API, the method table or the tasks change.
- Versioning is SemVer on v0 (see `README.md`): a Paseo update or a breaking
  change is a minor release, a compatible change a patch release. Update the
  SDK/Paseo table in `README.md` when the Paseo version changes.
