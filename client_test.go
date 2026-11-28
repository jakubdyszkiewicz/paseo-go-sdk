package paseo_test

// The SDK is tested against a real Paseo daemon in ../integration. These unit
// tests cover what a real daemon cannot easily be made to do.

import (
	"context"
	"errors"
	"testing"
	"time"

	paseo "github.com/jakubdyszkiewicz/paseo-go-sdk"
	"github.com/jakubdyszkiewicz/paseo-go-sdk/paseotest"
)

func dial(t *testing.T, s *paseotest.Server) *paseo.Client {
	t.Helper()
	c, err := paseo.Dial(ctx(t), paseo.Options{Endpoint: s.Endpoint()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func ctx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return c
}

func TestDialFailsFast(t *testing.T) {
	short, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := paseo.Dial(short, paseo.Options{Endpoint: "127.0.0.1:1"}); err == nil {
		t.Fatal("dialed a closed port")
	}
}

// A request the daemon never answers ends with its context.
func TestUnansweredCallEndsWithContext(t *testing.T) {
	s := paseotest.New(t)
	s.Handle("kill_terminal_request", paseotest.NoReply)
	c := dial(t, s)
	short, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := c.KillTerminal(short, "t"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unanswered request: %v", err)
	}
}

// Following pages needs more workspaces than a page holds (200), too many to
// create on a real daemon in a test.
func TestListWorkspacesFollowsPages(t *testing.T) {
	s := paseotest.New(t)
	s.Handle("fetch_workspaces_request", func(r paseotest.Request) paseotest.Response {
		page := r.Field("page").(map[string]any)
		if page["cursor"] == nil {
			return paseotest.Response{Type: "fetch_workspaces_response", Payload: map[string]any{"entries": []any{map[string]any{"id": "w1"}}, "pageInfo": map[string]any{"hasMore": true, "nextCursor": "c2"}}}
		}
		if page["cursor"] != "c2" {
			return paseotest.Response{Type: "rpc_error", Payload: map[string]any{"error": "unexpected cursor", "requestType": r.Type}}
		}
		return paseotest.Response{Type: "fetch_workspaces_response", Payload: map[string]any{"entries": []any{map[string]any{"id": "w2"}}, "pageInfo": map[string]any{"hasMore": false}}}
	})
	c := dial(t, s)
	got, err := c.ListWorkspaces(ctx(t), paseo.WorkspaceFilter{})
	if err != nil || len(got) != 2 || got[0].Id != "w1" || got[1].Id != "w2" {
		t.Fatalf("pages: %+v %v", got, err)
	}
}
