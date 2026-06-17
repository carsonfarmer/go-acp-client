package main

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	acp "github.com/carsonfarmer/go-acp-sdk"
	"github.com/carsonfarmer/go-acp-sdk/ws"
)

// simpleAgent implements a minimal ACP agent over WebSocket for integration tests.
type simpleAgent struct{}

func (a *simpleAgent) Initialize(_ context.Context, _ *acp.InitializeRequest) (*acp.InitializeResponse, error) {
	return &acp.InitializeResponse{
		ProtocolVersion: 1,
		AgentInfo:       &acp.Implementation{Name: "test-agent", Version: "1.0.0"},
		AgentCapabilities: &acp.AgentCapabilities{
			SessionCapabilities: acp.SessionCapabilities{
				List:  &acp.SessionListCapabilities{},
				Close: &acp.SessionCloseCapabilities{},
				Fork:  &acp.SessionForkCapabilities{},
			},
		},
	}, nil
}

func (a *simpleAgent) Authenticate(_ context.Context, _ *acp.AuthenticateRequest) (*acp.AuthenticateResponse, error) {
	return &acp.AuthenticateResponse{}, nil
}

func (a *simpleAgent) NewSession(_ context.Context, req *acp.NewSessionRequest, _ acp.Client) (*acp.NewSessionResponse, error) {
	return &acp.NewSessionResponse{SessionID: "s1", Modes: &acp.SessionModeState{CurrentModeID: "code"}}, nil
}

func (a *simpleAgent) Prompt(_ context.Context, req *acp.PromptRequest, client acp.Client) (*acp.PromptResponse, error) {
	for _, b := range req.Prompt {
		client.SessionUpdate(context.Background(), &acp.SessionNotification{
			SessionID: req.SessionID,
			Update: acp.SessionUpdate{
				AgentMessageChunk: &acp.SessionUpdateAgentMessageChunk{
					SessionUpdate: acp.UpdateTypeAgentMessageChunk,
					Content:       b,
				},
			},
		})
	}
	return &acp.PromptResponse{StopReason: acp.StopEndTurn}, nil
}

func (a *simpleAgent) Cancel(_ context.Context, _ *acp.CancelNotification) error { return nil }

func (a *simpleAgent) ListSessions(_ context.Context, _ *acp.ListSessionsRequest) (*acp.ListSessionsResponse, error) {
	return &acp.ListSessionsResponse{Sessions: []acp.SessionInfo{{SessionID: "s1", CWD: "/tmp"}}}, nil
}

func (a *simpleAgent) CloseSession(_ context.Context, _ *acp.CloseSessionRequest, _ acp.Client) (*acp.CloseSessionResponse, error) {
	return &acp.CloseSessionResponse{}, nil
}

func (a *simpleAgent) ForkSession(_ context.Context, _ *acp.ForkSessionRequest, _ acp.Client) (*acp.ForkSessionResponse, error) {
	return &acp.ForkSessionResponse{}, nil
}

var _ acp.Agent = (*simpleAgent)(nil)

// startWSServer starts a WebSocket ACP agent on a random port and returns its URL.
func startWSServer(t *testing.T) (string, func()) {
	t.Helper()

	handler := ws.NewHandler(&simpleAgent{})

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := &http.Server{Handler: handler}
	go srv.Serve(l)

	url := "ws://" + l.Addr().String() + "/"
	return url, func() { srv.Close(); l.Close() }
}

func TestDialAndClose(t *testing.T) {
	url, cleanup := startWSServer(t)
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	c, err := Dial(ctx, url)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}

	// NewSession should work.
	if err := c.NewSession(ctx, "/tmp"); err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	if c.SessionID() != "s1" {
		t.Errorf("SessionID = %q, want %q", c.SessionID(), "s1")
	}

	// ListSessions should work.
	sessions, err := c.ListSessions(ctx, "/tmp")
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(sessions) != 1 {
		t.Errorf("ListSessions: got %d, want 1", len(sessions))
	}

	// Dial reuses initialized connection — idle close should be clean.
	if err := c.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
}

func TestDialAndPrompt(t *testing.T) {
	url, cleanup := startWSServer(t)
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	c, err := Dial(ctx, url)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer c.Close()

	if err := c.NewSession(ctx, "/tmp"); err != nil {
		t.Fatalf("NewSession: %v", err)
	}

	_, err = c.Prompt(ctx, "hello")
	if err != nil {
		t.Fatalf("Prompt: %v", err)
	}
}
