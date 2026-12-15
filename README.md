# Go Paseo SDK

`github.com/jakubdyszkiewicz/paseo-go-sdk` is a Go client for the
[Paseo](https://www.npmjs.com/package/@getpaseo/cli) daemon. It speaks the
daemon's WebSocket protocol directly, so an operation costs a round trip of a
millisecond or two instead of starting the Node.js `paseo` CLI (about half a
second and half a CPU-second per call).

This is an unofficial client: it is not developed or endorsed by the Paseo
authors. Report problems with it here, not to Paseo.

## Installation

```sh
go get github.com/jakubdyszkiewicz/paseo-go-sdk
```

Each SDK release is generated from one Paseo version, which
`protocol.PaseoVersion` reports:

| SDK | Paseo |
| --- | --- |
| `v0.1.x` | 0.18.1 |
| `v0.2.x` | 0.21.5 |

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

To reach a daemon on another host, for example over Tailscale, give its
address and, if it has one, its password: the SDK authenticates only with the
password, never with Paseo's local credential, which daemons accept only over
loopback and local IPC. The client sends the daemon's own address as the
WebSocket `Origin`, which the daemon accepts as same-origin. It does not
negotiate the compressed frames of Paseo 0.20 and later, so the daemon sends
it plain JSON.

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
missing agent as `ErrNotFound`. A `HelloRejectedError`'s `Reason` is one of
the `HelloRejected*` constants (such as `HelloRejectedIncorrectPassword`) or a
reason a newer daemon added, with the daemon's explanation in `Message`.
`CreateWorkspace` and `CreateAgent` fill in a random idempotency key unless
the request has one; pass a stable key to make retries safe.
`ArchiveWorkspace` leaves a worktree with uncommitted changes on disk; to
remove it anyway, send a `protocol.ArchiveWorkspaceRequest` with `Force` set
through `Call`.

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
mise run test:integration   # the integration tests against a Paseo daemon in Docker
mise run test               # go test -race ./...: the unit tests
mise run check              # gofmt, go vet and golangci-lint
```

The SDK is tested mainly against a real daemon. The integration tests in
`integration/` use [Testcontainers](https://golang.testcontainers.org) to build
`integration/Dockerfile`, a daemon of `protocol.PaseoVersion` with the `mock`
provider and a Git repository at `/test/project`, and run it on a random port,
so they need Docker. They cover every operation, password handling (also over
a non-loopback address, as a remote daemon is reached), errors and concurrent
calls. `integration` is a separate module, which keeps
Testcontainers out of the SDK's dependencies. The unit tests use `paseotest`
only for what a real daemon cannot easily be made to do, such as never
answering or returning many pages.

To run the integration tests against a daemon of your own instead, set
`PASEO_SDK_TEST_ENDPOINT`. Use only a disposable daemon: the tests register a
project, create worktree workspaces, mock agents and terminals, then archive
them and remove the project. The daemon needs the `mock` provider (it runs
with `PASEO_NODE_ENV=development`) and a Git repository with a `main` branch.
`TestPassword` needs a daemon of its own and is skipped.

| Variable | Meaning |
| --- | --- |
| `PASEO_SDK_TEST_ENDPOINT` | Daemon endpoint, in any form `Options.Endpoint` accepts. Without it, the tests start a daemon in Docker. |
| `PASEO_SDK_TEST_PASSWORD` | Daemon password, if it has one. |
| `PASEO_SDK_TEST_PROJECT` | Path of the Git repository on the daemon's host (default `/test/project`). |

```sh
PASEO_SDK_TEST_ENDPOINT=127.0.0.1:6767 PASEO_SDK_TEST_PROJECT=/path/to/repo mise run test:integration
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
