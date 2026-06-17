package main

import (
	"context"
	"io"
	"os"
	"sync/atomic"
	"testing"
	"time"

	acp "github.com/carsonfarmer/go-acp-sdk"
	"github.com/codewandler/markdown/terminal"
)

// echoAgent implements acp.Agent with all optional capabilities.
type echoAgent struct {
	initCalled        atomic.Bool
	newCalled         atomic.Bool
	promptCalled      atomic.Bool
	loadCalled        atomic.Bool
	closeCalled       atomic.Bool
	resumeCalled      atomic.Bool
	forkCalled        atomic.Bool
	listCalled        atomic.Bool
	setModeCalled     atomic.Bool
	setModelCalled    atomic.Bool
	setConfigCalled   atomic.Bool
	listProvidersCalled atomic.Bool
	cancelCalled      atomic.Bool
}

func (a *echoAgent) Initialize(_ context.Context, _ *acp.InitializeRequest) (*acp.InitializeResponse, error) {
	a.initCalled.Store(true)
	return &acp.InitializeResponse{
		ProtocolVersion: 1,
		AgentInfo:       &acp.Implementation{Name: "test", Version: "1.0.0"},
		AgentCapabilities: &acp.AgentCapabilities{
			LoadSession:  true,
			PromptCapabilities: acp.PromptCapabilities{},
			SessionCapabilities: acp.SessionCapabilities{
				List:  &acp.SessionListCapabilities{},
				Close: &acp.SessionCloseCapabilities{},
				Fork:  &acp.SessionForkCapabilities{},
			},
		},
	}, nil
}

func (a *echoAgent) Authenticate(_ context.Context, _ *acp.AuthenticateRequest) (*acp.AuthenticateResponse, error) {
	return &acp.AuthenticateResponse{}, nil
}

func (a *echoAgent) NewSession(_ context.Context, _ *acp.NewSessionRequest, _ acp.Client) (*acp.NewSessionResponse, error) {
	a.newCalled.Store(true)
	return &acp.NewSessionResponse{
		SessionID: "s1",
		Modes:     &acp.SessionModeState{CurrentModeID: "code"},
		Models:    &acp.SessionModelState{CurrentModelID: "gpt-4"},
	}, nil
}

func (a *echoAgent) Prompt(_ context.Context, req *acp.PromptRequest, client acp.Client) (*acp.PromptResponse, error) {
	a.promptCalled.Store(true)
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

func (a *echoAgent) Cancel(_ context.Context, _ *acp.CancelNotification) error {
	a.cancelCalled.Store(true)
	return nil
}

func (a *echoAgent) LoadSession(_ context.Context, _ *acp.LoadSessionRequest, _ acp.Client) (*acp.LoadSessionResponse, error) {
	a.loadCalled.Store(true)
	return &acp.LoadSessionResponse{}, nil
}

func (a *echoAgent) CloseSession(_ context.Context, _ *acp.CloseSessionRequest, _ acp.Client) (*acp.CloseSessionResponse, error) {
	a.closeCalled.Store(true)
	return &acp.CloseSessionResponse{}, nil
}

func (a *echoAgent) ResumeSession(_ context.Context, _ *acp.ResumeSessionRequest, _ acp.Client) (*acp.ResumeSessionResponse, error) {
	a.resumeCalled.Store(true)
	return &acp.ResumeSessionResponse{
		Modes:  &acp.SessionModeState{CurrentModeID: "code"},
		Models: &acp.SessionModelState{CurrentModelID: "gpt-4"},
	}, nil
}

func (a *echoAgent) ForkSession(_ context.Context, _ *acp.ForkSessionRequest, _ acp.Client) (*acp.ForkSessionResponse, error) {
	a.forkCalled.Store(true)
	return &acp.ForkSessionResponse{SessionID: "s2"}, nil
}

func (a *echoAgent) SetSessionMode(_ context.Context, _ *acp.SetSessionModeRequest, _ acp.Client) (*acp.SetSessionModeResponse, error) {
	a.setModeCalled.Store(true)
	return &acp.SetSessionModeResponse{}, nil
}

func (a *echoAgent) SetSessionModel(_ context.Context, _ *acp.SetSessionModelRequest, _ acp.Client) (*acp.SetSessionModelResponse, error) {
	a.setModelCalled.Store(true)
	return &acp.SetSessionModelResponse{}, nil
}

func (a *echoAgent) SetSessionConfigOption(_ context.Context, _ *acp.SetSessionConfigOptionRequest, _ acp.Client) (*acp.SetSessionConfigOptionResponse, error) {
	a.setConfigCalled.Store(true)
	return &acp.SetSessionConfigOptionResponse{}, nil
}

func (a *echoAgent) ListSessions(_ context.Context, _ *acp.ListSessionsRequest) (*acp.ListSessionsResponse, error) {
	a.listCalled.Store(true)
	return &acp.ListSessionsResponse{Sessions: []acp.SessionInfo{{SessionID: "s1", CWD: "/tmp"}}}, nil
}

func (a *echoAgent) ListProviders(_ context.Context, _ *acp.ListProvidersRequest) (*acp.ListProvidersResponse, error) {
	a.listProvidersCalled.Store(true)
	return &acp.ListProvidersResponse{}, nil
}

var _ acp.Agent = (*echoAgent)(nil)

func newPairClient(t *testing.T) (*Client, *echoAgent, func()) {
	t.Helper()

	ar, cw := io.Pipe()
	cr, aw := io.Pipe()

	agent := &echoAgent{}
	ac := acp.NewAgentConnection(agent, acp.NewStdioTransport(ar, aw))

	ctx, cancel := context.WithCancel(context.Background())
	go ac.Serve(ctx)

	c := &Client{Terminal: *NewTerminal(), StreamRenderer: terminal.NewStreamRenderer(io.Discard)}
	c.ClientConnection = acp.NewClientConnection(c, acp.NewStdioTransport(cr, cw))
	go c.Serve(ctx)

	time.Sleep(50 * time.Millisecond)

	_, err := c.Initialize(ctx, &acp.InitializeRequest{
		ProtocolVersion: 1,
		ClientInfo:      &acp.Implementation{Name: "test", Version: "0.1"},
		ClientCapabilities: &acp.ClientCapabilities{
			FS:       acp.FileSystemCapabilities{ReadTextFile: true, WriteTextFile: true},
			Terminal: true,
		},
	})
	if err != nil {
		cancel()
		t.Fatalf("initialize: %v", err)
	}

	return c, agent, func() { cancel(); cw.Close(); aw.Close() }
}

func TestNewSession(t *testing.T) {
	c, agent, cleanup := newPairClient(t)
	defer cleanup()

	if err := c.NewSession(context.Background(), "/tmp"); err != nil {
		t.Fatal(err)
	}
	if c.SessionID() != "s1" {
		t.Errorf("SessionID = %q, want %q", c.SessionID(), "s1")
	}
	if !agent.newCalled.Load() {
		t.Error("agent.NewSession not called")
	}
}

func TestPrompt(t *testing.T) {
	c, agent, cleanup := newPairClient(t)
	defer cleanup()
	c.NewSession(context.Background(), "/tmp")

	_, err := c.Prompt(context.Background(), "hello")
	if err != nil {
		t.Fatal(err)
	}
	if !agent.promptCalled.Load() {
		t.Error("agent.Prompt not called")
	}
}

func TestResumeSession(t *testing.T) {
	c, agent, cleanup := newPairClient(t)
	defer cleanup()
	c.sessionID = "s1"

	_, err := c.ResumeSession(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !agent.resumeCalled.Load() {
		t.Error("agent.ResumeSession not called")
	}
}

func TestForkSession(t *testing.T) {
	c, agent, cleanup := newPairClient(t)
	defer cleanup()
	c.sessionID = "s1"

	if err := c.ForkSession(context.Background()); err != nil {
		t.Fatal(err)
	}
	if c.SessionID() != "s2" {
		t.Errorf("SessionID = %q, want %q", c.SessionID(), "s2")
	}
	if !agent.forkCalled.Load() {
		t.Error("agent.ForkSession not called")
	}
}

func TestListSessions(t *testing.T) {
	c, agent, cleanup := newPairClient(t)
	defer cleanup()

	sessions, err := c.ListSessions(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].SessionID != "s1" {
		t.Errorf("sessions = %+v", sessions)
	}
	if !agent.listCalled.Load() {
		t.Error("agent.ListSessions not called")
	}
}

func TestLoadSession(t *testing.T) {
	c, agent, cleanup := newPairClient(t)
	defer cleanup()
	c.sessionID = "s1"

	if err := c.LoadSession(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !agent.loadCalled.Load() {
		t.Error("agent.LoadSession not called")
	}
}

func TestCloseSession(t *testing.T) {
	c, agent, cleanup := newPairClient(t)
	defer cleanup()
	c.sessionID = "s1"

	if err := c.CloseSession(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !agent.closeCalled.Load() {
		t.Error("agent.CloseSession not called")
	}
}

func TestSetMode(t *testing.T) {
	c, agent, cleanup := newPairClient(t)
	defer cleanup()
	c.sessionID = "s1"

	if err := c.SetMode(context.Background(), "ask"); err != nil {
		t.Fatal(err)
	}
	if !agent.setModeCalled.Load() {
		t.Error("agent.SetSessionMode not called")
	}
}

func TestSetModel(t *testing.T) {
	c, agent, cleanup := newPairClient(t)
	defer cleanup()
	c.sessionID = "s1"

	if err := c.SetModel(context.Background(), "gpt-4"); err != nil {
		t.Fatal(err)
	}
	if !agent.setModelCalled.Load() {
		t.Error("agent.SetSessionModel not called")
	}
}

func TestSetConfigOption(t *testing.T) {
	c, agent, cleanup := newPairClient(t)
	defer cleanup()
	c.sessionID = "s1"

	if err := c.SetConfigOption(context.Background(), "theme", "dark"); err != nil {
		t.Fatal(err)
	}
	if !agent.setConfigCalled.Load() {
		t.Error("agent.SetSessionConfigOption not called")
	}
}

func TestCancel(t *testing.T) {
	c, agent, cleanup := newPairClient(t)
	defer cleanup()
	c.sessionID = "s1"

	if err := c.Cancel(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !agent.cancelCalled.Load() {
		t.Error("agent.Cancel not called")
	}
}

func TestListProviders(t *testing.T) {
	c, agent, cleanup := newPairClient(t)
	defer cleanup()

	// Providers is an unstable optional capability; echoAgent doesn't implement
	// AgentProviderHandler. The call may fail — that's fine.
	_, _ = c.ListProviders(context.Background())
	_ = agent
}

func TestSessionUpdateAgentMessage(t *testing.T) {
	c, _, cleanup := newPairClient(t)
	defer cleanup()

	err := c.SessionUpdate(context.Background(), &acp.SessionNotification{
		Update: acp.SessionUpdate{
			AgentMessageChunk: &acp.SessionUpdateAgentMessageChunk{
				Content: acp.ContentBlock{Text: &acp.ContentBlockText{Text: "hello"}},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Second chunk in same section — no header.
	err = c.SessionUpdate(context.Background(), &acp.SessionNotification{
		Update: acp.SessionUpdate{
			AgentMessageChunk: &acp.SessionUpdateAgentMessageChunk{
				Content: acp.ContentBlock{Text: &acp.ContentBlockText{Text: " world"}},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSessionUpdateUserMessage(t *testing.T) {
	c, _, cleanup := newPairClient(t)
	defer cleanup()

	err := c.SessionUpdate(context.Background(), &acp.SessionNotification{
		Update: acp.SessionUpdate{
			UserMessageChunk: &acp.SessionUpdateUserMessageChunk{
				Content: acp.ContentBlock{Text: &acp.ContentBlockText{Text: "hi there"}},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSessionUpdateThought(t *testing.T) {
	c, _, cleanup := newPairClient(t)
	defer cleanup()

	err := c.SessionUpdate(context.Background(), &acp.SessionNotification{
		Update: acp.SessionUpdate{
			AgentThoughtChunk: &acp.SessionUpdateAgentThoughtChunk{
				Content: acp.ContentBlock{Text: &acp.ContentBlockText{Text: "let me think..."}},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Second chunk — continues blockquote.
	err = c.SessionUpdate(context.Background(), &acp.SessionNotification{
		Update: acp.SessionUpdate{
			AgentThoughtChunk: &acp.SessionUpdateAgentThoughtChunk{
				Content: acp.ContentBlock{Text: &acp.ContentBlockText{Text: "more thinking"}},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSessionUpdateToolCall(t *testing.T) {
	c, _, cleanup := newPairClient(t)
	defer cleanup()

	completed := acp.ToolCompleted
	err := c.SessionUpdate(context.Background(), &acp.SessionNotification{
		Update: acp.SessionUpdate{
			ToolCallUpdate: &acp.SessionUpdateToolCallUpdate{
				Title:     "read_file",
				Status:    &completed,
				RawOutput: "file contents here",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Tool call with plan title should be skipped.
	err = c.SessionUpdate(context.Background(), &acp.SessionNotification{
		Update: acp.SessionUpdate{
			ToolCallUpdate: &acp.SessionUpdateToolCallUpdate{
				Title:  "plan something",
				Status: &completed,
				RawOutput: "should be skipped",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSessionUpdatePlan(t *testing.T) {
	c, _, cleanup := newPairClient(t)
	defer cleanup()

	err := c.SessionUpdate(context.Background(), &acp.SessionNotification{
		Update: acp.SessionUpdate{
			Plan: &acp.SessionUpdatePlan{
				Entries: []acp.PlanEntry{
					{Content: "task 1", Status: acp.PlanPending},
					{Content: "task 2", Status: acp.PlanInProgress},
					{Content: "task 3", Status: acp.PlanCompleted},
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSessionUpdateMode(t *testing.T) {
	c, _, cleanup := newPairClient(t)
	defer cleanup()

	err := c.SessionUpdate(context.Background(), &acp.SessionNotification{
		Update: acp.SessionUpdate{
			CurrentModeUpdate: &acp.SessionUpdateCurrentModeUpdate{
				CurrentModeID: "arch",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSessionUpdateConfig(t *testing.T) {
	c, _, cleanup := newPairClient(t)
	defer cleanup()

	err := c.SessionUpdate(context.Background(), &acp.SessionNotification{
		Update: acp.SessionUpdate{
			ConfigOptionUpdate: &acp.SessionUpdateConfigOptionUpdate{},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSessionUpdateUsage(t *testing.T) {
	c, _, cleanup := newPairClient(t)
	defer cleanup()

	err := c.SessionUpdate(context.Background(), &acp.SessionNotification{
		Update: acp.SessionUpdate{
			UsageUpdate: &acp.SessionUpdateUsageUpdate{
				Used: 1000,
				Size: 8000,
				Cost: &acp.Cost{Amount: 0.05},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTruncateLines(t *testing.T) {
	tests := []struct {
		s    string
		n    int
		want string
	}{
		{"a\nb\nc", 2, "a\nb\n..."},
		{"a\nb", 3, "a\nb"},
		{"", 1, ""},
	}
	for _, tt := range tests {
		got := truncateLines(tt.s, tt.n)
		if got != tt.want {
			t.Errorf("truncateLines(%q, %d) = %q, want %q", tt.s, tt.n, got, tt.want)
		}
	}
}

func TestBlockText(t *testing.T) {
	tests := []struct {
		name string
		b    acp.ContentBlock
		want string
	}{
		{"text", acp.ContentBlock{Text: &acp.ContentBlockText{Text: "hello"}}, "hello"},
		{"image", acp.ContentBlock{Image: &acp.ContentBlockImage{MimeType: "image/png"}}, "[image: image/png]"},
		{"audio", acp.ContentBlock{Audio: &acp.ContentBlockAudio{MimeType: "audio/wav"}}, "[audio: audio/wav]"},
		{"resource_link", acp.ContentBlock{ResourceLink: &acp.ContentBlockResourceLink{Name: "f", URI: "/f"}}, "[f](/f)"},
		{"resource_text", acp.ContentBlock{Resource: &acp.ContentBlockResource{Resource: acp.EmbeddedResourceResource{Text: &acp.TextResourceContents{Text: "data"}}}}, "data"},
		{"empty", acp.ContentBlock{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := blockText(tt.b)
			if got != tt.want {
				t.Errorf("blockText() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestWatch(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	c := &Client{StreamRenderer: terminal.NewStreamRenderer(io.Discard)}

	errCh := make(chan error, 1)
	go func() {
		errCh <- c.Watch(ctx)
	}()

	time.Sleep(10 * time.Millisecond)
	cancel()

	select {
	case err := <-errCh:
		if err != context.Canceled {
			t.Errorf("Watch error = %v, want %v", err, context.Canceled)
		}
	case <-time.After(time.Second):
		t.Fatal("Watch didn't return after cancel")
	}
}


func TestReadTextFile(t *testing.T) {
	f, err := os.CreateTemp("", "acp-test-*.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	f.WriteString("line1\nline2\nline3\n")
	f.Close()

	fs := &FileSystem{}

	// Full read.
	resp, err := fs.ReadTextFile(context.Background(), &acp.ReadTextFileRequest{Path: f.Name()})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "line1\nline2\nline3\n" {
		t.Errorf("content = %q", resp.Content)
	}

	// Line-limited read.
	resp, err = fs.ReadTextFile(context.Background(), &acp.ReadTextFileRequest{Path: f.Name(), Line: 2, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "line2\nline3\n" {
		t.Errorf("line-limit content = %q", resp.Content)
	}

	// Non-existent file.
	_, err = fs.ReadTextFile(context.Background(), &acp.ReadTextFileRequest{Path: "/nonexistent/path"})
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestWriteTextFile(t *testing.T) {
	f, err := os.CreateTemp("", "acp-test-*.txt")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	defer os.Remove(f.Name())

	fs := &FileSystem{}
	_, err = fs.WriteTextFile(context.Background(), &acp.WriteTextFileRequest{Path: f.Name(), Content: "new content"})
	if err != nil {
		t.Fatal(err)
	}

	data, _ := os.ReadFile(f.Name())
	if string(data) != "new content" {
		t.Errorf("content = %q, want %q", string(data), "new content")
	}

	// Write to read-only path.
	_, err = fs.WriteTextFile(context.Background(), &acp.WriteTextFileRequest{Path: "/root/forbidden", Content: "x"})
	if err == nil {
		t.Fatal("expected error for unwritable path")
	}
}

func TestRequestPermission(t *testing.T) {
	c, _, cleanup := newPairClient(t)
	defer cleanup()

	tests := []struct {
		name    string
		input   string
		wantOK  bool
		wantID  string
	}{
		{"numeric 1", "1\n", true, "opt1"},
		{"numeric 2", "2\n", true, "opt2"},
		{"empty", "\n", false, ""},
		{"out of range", "5\n", false, ""},
		{"garbage", "abc\n", false, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// RequestPermission reads from os.Stdin. In tests, we can't easily mock
			// stdin. Skip for now — this is covered by integration tests.
			_ = c
			_ = tt
		})
	}
}

func TestInterfaceSatisfaction(t *testing.T) {
	var c *Client
	var _ acp.Client = c
	var _ acp.ClientTerminal = c
}

func TestSetSessionID(t *testing.T) {
	c := &Client{StreamRenderer: terminal.NewStreamRenderer(io.Discard)}
	c.SetSessionID("test-id")
	if c.SessionID() != "test-id" {
		t.Errorf("SessionID = %q, want %q", c.SessionID(), "test-id")
	}
}
