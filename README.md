# Go Paseo SDK

`github.com/jakubdyszkiewicz/paseo-go-sdk` is a Go client for the
[Paseo](https://www.npmjs.com/package/@getpaseo/cli) daemon. It speaks the
daemon's WebSocket protocol directly, so an operation costs a round trip of a
millisecond or two instead of starting the Node.js `paseo` CLI (about half a
second and half a CPU-second per call).

This is an unofficial client: it is not developed or endorsed by the Paseo
authors. Report problems with it here, not to Paseo.

[Agency](https://github.com/jakubdyszkiewicz/agency) uses it for every Paseo
operation its server performs, and its integration specs use it to prepare and
inspect the daemon.

## Installation

```sh
go get github.com/jakubdyszkiewicz/paseo-go-sdk
```

Each SDK release is generated from one Paseo version, which
`protocol.PaseoVersion` reports:

| SDK | Paseo |
| --- | --- |
| `v0.1.x` | 0.18.1 |

The module needs Go 1.26 or later. Import the client as `paseo`, the generated
message types from `protocol`, and the fake daemon for tests from `paseotest`:

```go
import (
	paseo "github.com/jakubdyszkiewicz/paseo-go-sdk"
	"github.com/jakubdyszkiewicz/paseo-go-sdk/paseotest"
	"github.com/jakubdyszkiewicz/paseo-go-sdk/protocol"
)
```

## Usage

```go
c, err := paseo.Dial(ctx, paseo.Options{Endpoint: "127.0.0.1:6767", Password: password})
if err != nil {
	return err
}
defer c.Close()
fmt.Println("daemon", c.ServerID())

var req protocol.AgentCreateRequest
req.Config.Provider, req.Config.Cwd = "claude", "/path/to/workspace"
req.WorkspaceId = paseo.Ptr(workspaceID)
req.Labels = paseo.Ptr(map[string]string{"team": "docs"})
req.InitialPrompt = paseo.Ptr("Summarize the open issues.")
agent, err := c.CreateAgent(ctx, req)
```

`Endpoint` accepts what the CLI's `--host` accepts for direct connections: a
port, `host:port`, `tcp://host:port`, a `ws://` or `wss://` URL (a password may
come in the user info or `?password=`; `?ssl=true` selects `wss`), or a Unix
socket as `unix:///path`, `/path` or `~/path`. It does not discover a local
daemon through `PASEO_HOME`, SSH targets or pairing offers.

A `Client` is one connection. Its methods are safe for concurrent use; the
client matches responses to requests by request ID. When the connection fails,
pending and later calls return an error; dial again to reconnect.

| Method | Daemon message | CLI equivalent |
| --- | --- | --- |
| `Dial`, `ServerID` | `hello`, `server_info` | `paseo status` (server ID) |
| `ListProjects`, `AddProject`, `RemoveProject` | `project.list`, `project.add`, `project.remove` | `paseo project ls/create/delete` |
| `ListWorkspaces` | `fetch_workspaces_request` | `paseo workspace ls [--background]` |
| `CreateWorkspace` with `DirectorySource` or `WorktreeSource` | `workspace.create.request` | `paseo workspace create` |
| `ArchiveWorkspace` | `archive_workspace_request` | `paseo workspace archive` |
| `FetchAgent` | `fetch_agent_request` | `paseo inspect` |
| `ListAgents` | `fetch_agents_request` | `paseo ls --global [--label]` |
| `CreateAgent` | `agent.create.request` | `paseo run --no-wait` |
| `SendAgentMessage` | `send_agent_message_request` | `paseo send --no-wait` |
| `CancelAgent`, `ArchiveAgent` | `cancel_agent_request`, `archive_agent_request` | `paseo stop`, `paseo archive` |
| `FetchAgentTimeline` | `fetch_agent_timeline_request` | `paseo logs` |
| `CreateTerminal`, `SendTerminalInput`, `CaptureTerminal`, `KillTerminal` | terminal messages | `paseo terminal create/send-keys/capture/kill` |

`Call` and `Notify` send any other session message; `protocol` has a type
for every message the daemon accepts or sends. Errors the daemon reports
come back as `*RPCError`, a refused hello as `*HelloRejectedError`, and a
missing agent as `ErrNotFound`. `CreateWorkspace` and `CreateAgent` fill in a
random idempotency key unless the request has one; pass a stable key to make
retries safe.

## Protocol types

The `protocol` package holds Go types for every message of the daemon
protocol, generated from the Zod schemas Paseo publishes in
`@getpaseo/protocol`:

1. `protocol/schema/export/export.mjs` exports the members of Paseo's
   WebSocket and session message unions, and the status payloads, as OpenAPI
   components in `protocol/schema/protocol.json`. Every schema Paseo exports
   under a name (`AgentSnapshotPayloadSchema`) that they use becomes a
   component of that name (`AgentSnapshotPayload`), so the Go types carry
   Paseo's names; unnamed schemas are inlined, and their Go types are named
   after where they appear. The export uses each schema's Zod input, which is
   the JSON on the wire: fields with defaults are optional.
2. `go generate` runs `oapi-codegen`, which turns that document into
   `protocol/protocol.gen.go`, and `protocol/genversion.go`, which writes the
   document's Paseo version to `protocol/version.gen.go` as `PaseoVersion`.

All outputs are committed. The repository's [mise](https://mise.jdx.dev)
configuration installs Go and Node.js (`mise install`). To change the Paseo
version, set it in `protocol/schema/export/package.json` and update
`package-lock.json` (for example with `npm install` in that directory). Then
run:

```sh
mise run schema      # npm ci the exporter, then export protocol/schema/protocol.json
mise run generate    # go generate ./...: regenerate protocol/*.gen.go
```

Running both without changes reproduces the committed files exactly.
Generation can fail on colliding Go type names; name one of them in the
`goTypeNames` table in `export.mjs`.

## Testing

`paseotest` runs an in-process fake daemon for unit tests. It answers the hello
with `server_info`, records every request, and replies with whatever a test's
handler returns; requests without a handler get an `rpc_error`:

```go
daemon := paseotest.New(t)
daemon.ServerID = "host"
daemon.Handle("fetch_agent_request", paseotest.Reply("fetch_agent_response",
	map[string]any{"agent": map[string]any{"id": "a1", "cwd": "/w", "provider": "mock", "status": "idle"}}))
c, err := paseo.Dial(ctx, paseo.Options{Endpoint: daemon.Endpoint()})
```

### Running the tests

```sh
mise run test     # go test -race ./...
mise run check    # gofmt, go vet and golangci-lint
```

The unit tests use `paseotest` and need no Paseo installation.
`TestLiveDaemon` in `live_test.go` drives every operation against a real
daemon instead. It is skipped unless `PASEO_SDK_TEST_ENDPOINT` is set. Point it
only at a disposable daemon: the test creates a worktree workspace and a mock
agent, then archives both. The daemon needs the `mock`
provider enabled and a registered Git project with a `main` branch.

| Variable | Meaning |
| --- | --- |
| `PASEO_SDK_TEST_ENDPOINT` | Daemon endpoint, in any form `Options.Endpoint` accepts. Required; the test is skipped without it. |
| `PASEO_SDK_TEST_PASSWORD` | Daemon password, if it has one. |
| `PASEO_SDK_TEST_PROJECT` | Root path of the registered Git project (default `/test/project`). |
| `PASEO_SDK_TEST_NEW_PROJECT` | Optional path of a Git repository to add as a project and remove again. |

```sh
PASEO_SDK_TEST_ENDPOINT=127.0.0.1:6767 PASEO_SDK_TEST_PROJECT=/path/to/repo \
  go test -race -run TestLiveDaemon -v .
```

## Versioning

Releases are Git tags following [Semantic Versioning](https://semver.org),
independent of Paseo's version numbers. While Paseo is 0.x the SDK stays on
v0, because the generated `protocol` types change with Paseo's schemas:

- a minor release (`v0.2.0`) updates Paseo or breaks the API;
- a patch release (`v0.1.1`) fixes bugs or adds API compatibly.

v1 will follow once Paseo's protocol is stable. The table under
[Installation](#installation) lists the Paseo version of each release.

## License

Licensed under the [Apache License, Version 2.0](LICENSE). The generated
protocol types derive from Paseo's Apache-2.0 schemas; see [NOTICE](NOTICE).
