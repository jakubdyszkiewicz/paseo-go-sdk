package integration

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	paseo "github.com/jakubdyszkiewicz/paseo-go-sdk"
	"github.com/jakubdyszkiewicz/paseo-go-sdk/protocol"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// The daemon under test: one started from the Dockerfile for the whole run,
// or the one PASEO_SDK_TEST_ENDPOINT names.
var (
	endpoint   = os.Getenv("PASEO_SDK_TEST_ENDPOINT")
	password   = os.Getenv("PASEO_SDK_TEST_PASSWORD")
	projectDir = os.Getenv("PASEO_SDK_TEST_PROJECT")
	external   = endpoint != ""
)

func TestMain(m *testing.M) {
	if projectDir == "" || !external {
		projectDir = "/test/project"
	}
	var container testcontainers.Container
	if !external {
		var err error
		container, endpoint, err = startDaemon(context.Background(), nil)
		if err != nil {
			log.Fatalf("start Paseo daemon: %v", err)
		}
	}
	code := m.Run()
	if container != nil {
		_ = container.Terminate(context.Background())
	}
	os.Exit(code)
}

// startDaemon builds the Dockerfile's image for protocol.PaseoVersion, runs it
// with env, and returns the daemon's endpoint on a random host port.
func startDaemon(ctx context.Context, env map[string]string) (testcontainers.Container, string, error) {
	dir, err := filepath.Abs(".")
	if err != nil {
		return nil, "", err
	}
	container, err := testcontainers.Run(ctx, "",
		testcontainers.WithDockerfile(testcontainers.FromDockerfile{
			Context:   dir,
			Repo:      "paseo-go-sdk-integration",
			Tag:       protocol.PaseoVersion,
			KeepImage: true,
			BuildArgs: map[string]*string{"PASEO_VERSION": paseo.Ptr(protocol.PaseoVersion)},
		}),
		testcontainers.WithEnv(env),
		testcontainers.WithExposedPorts("6767/tcp"),
		testcontainers.WithWaitStrategy(wait.ForLog("Listening on").WithStartupTimeout(time.Minute)),
	)
	if err != nil {
		if container != nil {
			_ = container.Terminate(ctx)
		}
		return nil, "", err
	}
	ep, err := container.PortEndpoint(ctx, "6767/tcp", "")
	if err != nil {
		_ = container.Terminate(ctx)
		return nil, "", err
	}
	return container, ep, nil
}

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return ctx
}

func dial(t *testing.T) *paseo.Client {
	t.Helper()
	c, err := paseo.Dial(testContext(t), paseo.Options{Endpoint: endpoint, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// addProject registers the test repository and removes it when the test ends.
func addProject(t *testing.T, c *paseo.Client) string {
	t.Helper()
	project, err := c.AddProject(testContext(t), projectDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.RemoveProject(context.Background(), project.ProjectId) })
	return project.ProjectId
}

// uniqueName returns a name no other test run uses, for branches and labels.
func uniqueName(t *testing.T) string {
	return fmt.Sprintf("sdk-%s-%d", strings.ToLower(t.Name()), time.Now().UnixNano())
}

// addWorktree creates a worktree workspace on a new branch off main and
// archives it when the test ends.
func addWorktree(t *testing.T, c *paseo.Client, projectID string) *protocol.WorkspaceDescriptorPayload {
	t.Helper()
	workspace, err := c.CreateWorkspace(testContext(t), protocol.WorkspaceCreateRequest{
		Title:  paseo.Ptr("SDK integration test"),
		Source: paseo.WorktreeSource(projectDir, projectID, "main", uniqueName(t)),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.ArchiveWorkspace(context.Background(), workspace.Id) })
	return workspace
}

// createAgent starts a mock agent in workspace with labels.
func createAgent(t *testing.T, c *paseo.Client, workspace *protocol.WorkspaceDescriptorPayload, labels map[string]string) *protocol.AgentSnapshotPayload {
	t.Helper()
	var req protocol.AgentCreateRequest
	req.Config.Provider, req.Config.Cwd = "mock", paseo.Value(workspace.WorkspaceDirectory)
	req.Config.Model, req.Config.ModeId, req.Config.Title = paseo.Ptr("e2e-fast-stream"), paseo.Ptr("load-test"), paseo.Ptr("SDK agent")
	req.WorkspaceId = paseo.Ptr(workspace.Id)
	if labels != nil {
		req.Labels = paseo.Ptr(labels) // the daemon rejects "labels": null
	}
	req.InitialPrompt = paseo.Ptr("Hello from the SDK")
	agent, err := c.CreateAgent(testContext(t), req)
	if err != nil {
		t.Fatal(err)
	}
	return agent
}

func TestHello(t *testing.T) {
	c := dial(t)
	info := c.ServerInfo()
	if c.ServerID() == "" || info.ServerId != c.ServerID() {
		t.Fatalf("server info: %+v", info)
	}
	if fmt.Sprint(info.Version) != protocol.PaseoVersion {
		t.Errorf("daemon version %v, SDK generated from %s", info.Version, protocol.PaseoVersion)
	}
	if paseo.Value(info.ProtocolVersion) != paseo.ProtocolVersion {
		t.Errorf("daemon protocol version %d, client speaks %d", paseo.Value(info.ProtocolVersion), paseo.ProtocolVersion)
	}
}

func TestPassword(t *testing.T) {
	if external {
		t.Skip("needs a daemon of its own")
	}
	ctx := testContext(t)
	container, ep, err := startDaemon(ctx, map[string]string{"PASEO_PASSWORD": "secret"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })

	for given, reason := range map[string]string{
		"":      paseo.HelloRejectedPasswordRequired,
		"wrong": paseo.HelloRejectedIncorrectPassword,
	} {
		_, err := paseo.Dial(ctx, paseo.Options{Endpoint: ep, Password: given})
		var rejected *paseo.HelloRejectedError
		if !errors.As(err, &rejected) || rejected.Reason != reason {
			t.Errorf("password %q: %v, want %s", given, err, reason)
		}
	}
	for name, opts := range map[string]paseo.Options{
		"option":   {Endpoint: ep, Password: "secret"},
		"endpoint": {Endpoint: "ws://:secret@" + ep, Password: "wrong"}, // the endpoint's password wins
	} {
		c, err := paseo.Dial(ctx, opts)
		if err != nil {
			t.Errorf("password in %s: %v", name, err)
			continue
		}
		_ = c.Close()
	}

	// A remote daemon, such as one on a Tailscale address: the Host and
	// Origin headers name a non-loopback address, which Paseo 0.19 stopped
	// treating as interchangeable with localhost, and the password is the
	// only credential Paseo 0.21 accepts from a non-loopback peer.
	t.Run("non-loopback address", func(t *testing.T) {
		ip, err := container.ContainerIP(ctx)
		if err != nil || ip == "" {
			t.Skipf("no container IP: %v", err)
		}
		remote := net.JoinHostPort(ip, "6767")
		if conn, err := net.DialTimeout("tcp", remote, 2*time.Second); err != nil {
			t.Skipf("container IP not reachable from the host (Docker Desktop?): %v", err)
		} else {
			_ = conn.Close()
		}
		_, err = paseo.Dial(ctx, paseo.Options{Endpoint: remote, Password: "wrong"})
		var rejected *paseo.HelloRejectedError
		if !errors.As(err, &rejected) || rejected.Reason != paseo.HelloRejectedIncorrectPassword {
			t.Errorf("wrong password: %v, want %s", err, paseo.HelloRejectedIncorrectPassword)
		}
		c, err := paseo.Dial(ctx, paseo.Options{Endpoint: remote, Password: "secret"})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = c.Close() }()
		if _, err := c.ListProjects(ctx); err != nil {
			t.Errorf("list projects: %v", err)
		}
	})
}

func TestProjects(t *testing.T) {
	c := dial(t)
	ctx := testContext(t)
	projectID := addProject(t, c)
	again, err := c.AddProject(ctx, projectDir)
	if err != nil || again.ProjectId != projectID {
		t.Fatalf("adding the project again: %+v %v", again, err)
	}
	projects, err := c.ListProjects(ctx)
	if err != nil || !containsProject(projects, projectID) {
		t.Fatalf("project %s not listed: %+v %v", projectID, projects, err)
	}
	var rpc *paseo.RPCError
	if _, err := c.AddProject(ctx, "/does/not/exist"); !errors.As(err, &rpc) || rpc.RequestType != "project.add.request" {
		t.Fatalf("adding a missing directory: %v", err)
	}
	if err := c.RemoveProject(ctx, projectID); err != nil {
		t.Fatal(err)
	}
	if projects, err := c.ListProjects(ctx); err != nil || containsProject(projects, projectID) {
		t.Fatalf("project %s still listed: %+v %v", projectID, projects, err)
	}
}

func TestWorkspaces(t *testing.T) {
	c := dial(t)
	ctx := testContext(t)
	projectID := addProject(t, c)

	worktree := addWorktree(t, c, projectID)
	if dir := paseo.Value(worktree.WorkspaceDirectory); !strings.HasPrefix(dir, "/") || dir == projectDir {
		t.Fatalf("worktree directory: %+v", worktree)
	}
	checkout, err := c.CreateWorkspace(ctx, protocol.WorkspaceCreateRequest{Source: paseo.DirectorySource(projectDir, projectID)})
	if err != nil || paseo.Value(checkout.WorkspaceDirectory) != projectDir {
		t.Fatalf("checkout workspace: %+v %v", checkout, err)
	}
	t.Cleanup(func() { _ = c.ArchiveWorkspace(context.Background(), checkout.Id) })

	workspaces, err := c.ListWorkspaces(ctx, paseo.WorkspaceFilter{IncludeBackground: true, ProjectID: projectID})
	if err != nil || !containsWorkspace(workspaces, worktree.Id) || !containsWorkspace(workspaces, checkout.Id) {
		t.Fatalf("list workspaces: %+v %v", workspaces, err)
	}
	if err := c.ArchiveWorkspace(ctx, worktree.Id); err != nil {
		t.Fatal(err)
	}
	if workspaces, err := c.ListWorkspaces(ctx, paseo.WorkspaceFilter{IncludeBackground: true, ProjectID: projectID}); err != nil || containsWorkspace(workspaces, worktree.Id) {
		t.Fatalf("archived workspace still listed: %+v %v", workspaces, err)
	}
	var rpc *paseo.RPCError
	if err := c.ArchiveWorkspace(ctx, "missing"); !errors.As(err, &rpc) || rpc.RequestType != "archive_workspace_request" {
		t.Fatalf("archiving a missing workspace: %v", err)
	}
}

func TestAgents(t *testing.T) {
	c := dial(t)
	ctx := testContext(t)
	workspace := addWorktree(t, c, addProject(t, c))
	label := uniqueName(t)
	agent := createAgent(t, c, workspace, map[string]string{"sdk-test": label})

	fetched, err := c.FetchAgent(ctx, agent.Id)
	if err != nil || fetched.Cwd != paseo.Value(workspace.WorkspaceDirectory) || paseo.Value(fetched.Labels)["sdk-test"] != label {
		t.Fatalf("fetch agent: %+v %v", fetched, err)
	}
	if _, err := c.FetchAgent(ctx, "00000000-0000-0000-0000-000000000000"); !errors.Is(err, paseo.ErrNotFound) {
		t.Fatalf("fetching a missing agent: %v", err)
	}
	listed, err := c.ListAgents(ctx, paseo.AgentFilter{Labels: map[string]string{"sdk-test": label}})
	if err != nil || len(listed) != 1 || listed[0].Id != agent.Id {
		t.Fatalf("list agents by label: %+v %v", listed, err)
	}

	if err := c.SendAgentMessage(ctx, agent.Id, "A follow-up", protocol.AgentActiveTurnBehaviorSteer); err != nil {
		t.Fatal(err)
	}
	timeline, err := c.FetchAgentTimeline(ctx, protocol.FetchAgentTimelineRequestMessage{
		AgentId: agent.Id, Direction: paseo.Ptr(protocol.FetchAgentTimelineRequestMessageDirectionTail), Limit: paseo.Ptr(0),
		Projection: paseo.Ptr(protocol.FetchAgentTimelineRequestMessageProjectionProjected),
	})
	if err != nil || timeline.Payload.AgentId != agent.Id {
		t.Fatalf("timeline: %+v %v", timeline, err)
	}

	if err := c.CancelAgent(ctx, agent.Id); err != nil {
		t.Fatal(err)
	}
	if err := c.ArchiveAgent(ctx, agent.Id); err != nil {
		t.Fatal(err)
	}
	if archived, err := c.FetchAgent(ctx, agent.Id); err != nil || archived.ArchivedAt == nil {
		t.Fatalf("archived agent: %+v %v", archived, err)
	}
	if listed, err := c.ListAgents(ctx, paseo.AgentFilter{Labels: map[string]string{"sdk-test": label}}); err != nil || len(listed) != 0 {
		t.Fatalf("archived agent still listed: %+v %v", listed, err)
	}
	var rpc *paseo.RPCError
	if err := c.CancelAgent(ctx, "missing"); !errors.As(err, &rpc) || rpc.RequestType != "cancel_agent_request" {
		t.Fatalf("cancelling a missing agent: %v", err)
	}
}

func TestCreateAgentIdempotencyKey(t *testing.T) {
	c := dial(t)
	ctx := testContext(t)
	workspace := addWorktree(t, c, addProject(t, c))
	var req protocol.AgentCreateRequest
	req.Config.Provider, req.Config.Cwd = "mock", paseo.Value(workspace.WorkspaceDirectory)
	req.Config.Model, req.Config.ModeId = paseo.Ptr("e2e-fast-stream"), paseo.Ptr("load-test")
	req.WorkspaceId = paseo.Ptr(workspace.Id)

	first, err := c.CreateAgent(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.CreateAgent(ctx, req)
	if err != nil || second.Id == first.Id {
		t.Fatalf("without a key, a second request must create another agent: %+v %v", second, err)
	}
	req.IdempotencyKey = paseo.Ptr(uniqueName(t))
	keyed, err := c.CreateAgent(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	retried, err := c.CreateAgent(ctx, req)
	if err != nil || retried.Id != keyed.Id {
		t.Fatalf("a retry with the same key must return the same agent: %+v %v", retried, err)
	}
}

// Responses arrive in any order; each call must get the response to its own
// request.
func TestConcurrentCalls(t *testing.T) {
	c := dial(t)
	workspace := addWorktree(t, c, addProject(t, c))
	var agents []string
	for range 3 {
		agents = append(agents, createAgent(t, c, workspace, nil).Id)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 60)
	for i := range 60 {
		wg.Go(func() {
			ctx := testContext(t)
			if i%4 == 3 {
				if _, err := c.FetchAgent(ctx, fmt.Sprintf("00000000-0000-0000-0000-%012d", i)); !errors.Is(err, paseo.ErrNotFound) {
					errs <- fmt.Errorf("missing agent %d: %v", i, err)
				}
				return
			}
			id := agents[i%4]
			if a, err := c.FetchAgent(ctx, id); err != nil || a.Id != id {
				errs <- fmt.Errorf("agent %s: got %+v %v", id, a, err)
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestTerminals(t *testing.T) {
	c := dial(t)
	ctx := testContext(t)
	workspace := addWorktree(t, c, addProject(t, c))
	terminal, err := c.CreateTerminal(ctx, workspace.Id, paseo.Value(workspace.WorkspaceDirectory), "sdk-check")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SendTerminalInput(terminal.ID, "echo SDK_$((6*7))\n"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		capture, err := c.CaptureTerminal(ctx, terminal.ID, 0)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.Join(capture.Lines, "\n"), "SDK_42") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("terminal output: %q", capture.Lines)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := c.KillTerminal(ctx, terminal.ID); err != nil {
		t.Fatal(err)
	}
}

func TestClosedClient(t *testing.T) {
	c := dial(t)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ListProjects(testContext(t)); err == nil {
		t.Fatal("call on a closed client succeeded")
	}
}

func containsProject(projects []protocol.WorkspaceProjectDescriptorPayload, id string) bool {
	for _, p := range projects {
		if p.ProjectId == id {
			return true
		}
	}
	return false
}

func containsWorkspace(workspaces []protocol.WorkspaceDescriptorPayload, id string) bool {
	for _, w := range workspaces {
		if w.Id == id {
			return true
		}
	}
	return false
}
