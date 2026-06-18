// Package cli provides a minimal ACP client for building CLI tools.
package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	acp "github.com/carsonfarmer/go-acp-sdk"
	"github.com/carsonfarmer/go-acp-sdk/ws"
)

// Client is a minimal ACP client over WebSocket.
type Client struct {
	Terminal
	FileSystem
	*acp.ClientConnection
	*MarkdownRenderer

	sessionID    acp.SessionID
	section      string // current section: "thinking", "user", "message", "tool", "plan", "mode", "config", "commands"
	hideThinking bool
	model        string // current model ID
}

// Dial connects, initializes, and starts serving.
func Dial(ctx context.Context, endpoint string) (*Client, error) {
	tr, err := ws.Dial(ctx, endpoint)
	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}
	c := &Client{
		Terminal:       *NewTerminal(),
		FileSystem:     FileSystem{},
		MarkdownRenderer: NewMarkdownRenderer(),
	}
	c.ClientConnection = acp.NewClientConnection(c, tr)
	go c.Serve(ctx)

	_, err = c.Initialize(ctx, &acp.InitializeRequest{
		ProtocolVersion: 1,
		ClientInfo:      &acp.Implementation{Name: "acp", Version: "0.1.0"},
		ClientCapabilities: &acp.ClientCapabilities{
			FS:       acp.FileSystemCapabilities{ReadTextFile: true, WriteTextFile: true},
			Terminal: true,
		},
	})
	if err != nil {
		c.ClientConnection.Close()
		return nil, fmt.Errorf("initialize: %w", err)
	}
	return c, nil
}

func (c *Client) Close() error {
	c.Finish()
	return c.ClientConnection.Close()
}

func (c *Client) SessionID() acp.SessionID      { return c.sessionID }
func (c *Client) SetSessionID(id acp.SessionID) { c.sessionID = id }

// SessionInfo writes a session header via the markdown renderer.
func (c *Client) SessionInfo(kind, id string) {
	c.Write(fmt.Appendf(nil, "\n\n_%s %s_\n\n", kind, id))
}

func (c *Client) NewSession(ctx context.Context, cwd string) error {
	resp, err := c.ClientConnection.NewSession(ctx, &acp.NewSessionRequest{CWD: cwd})
	if err != nil {
		return fmt.Errorf("session/new: %w", err)
	}
	c.sessionID = resp.SessionID
	return nil
}

func (c *Client) Prompt(ctx context.Context, text string) (acp.StopReason, error) {
	resp, err := c.ClientConnection.Prompt(ctx, &acp.PromptRequest{
		SessionID: c.sessionID,
		Prompt:    []acp.ContentBlock{acp.TextBlock(text)},
	})
	if err != nil {
		return "", fmt.Errorf("session/prompt: %w", err)
	}
	return resp.StopReason, nil
}

func (c *Client) ListSessions(ctx context.Context, cwd string) ([]acp.SessionInfo, error) {
	resp, err := c.ClientConnection.ListSessions(ctx, &acp.ListSessionsRequest{CWD: cwd})
	if err != nil {
		return nil, fmt.Errorf("session/list: %w", err)
	}
	return resp.Sessions, nil
}

func (c *Client) ResumeSession(ctx context.Context) (*acp.ResumeSessionResponse, error) {
	resp, err := c.ClientConnection.ResumeSession(ctx, &acp.ResumeSessionRequest{SessionID: c.sessionID})
	if err == nil && resp.Models != nil {
		c.model = string(resp.Models.CurrentModelID)
	}
	return resp, err
}


func (c *Client) LoadSession(ctx context.Context) error {
	_, err := c.ClientConnection.LoadSession(ctx, &acp.LoadSessionRequest{SessionID: c.sessionID})
	return err
}

func (c *Client) CloseSession(ctx context.Context) error {
	_, err := c.ClientConnection.CloseSession(ctx, &acp.CloseSessionRequest{SessionID: c.sessionID})
	return err
}

func (c *Client) ForkSession(ctx context.Context) error {
	resp, err := c.ClientConnection.ForkSession(ctx, &acp.ForkSessionRequest{SessionID: c.sessionID})
	if err != nil {
		return err
	}
	c.sessionID = resp.SessionID
	return nil
}

func (c *Client) Cancel(ctx context.Context) error {
	return c.ClientConnection.Cancel(ctx, &acp.CancelNotification{SessionID: c.sessionID})
}

func (c *Client) SetMode(ctx context.Context, modeID acp.SessionModeID) error {
	_, err := c.ClientConnection.SetSessionMode(ctx, &acp.SetSessionModeRequest{SessionID: c.sessionID, ModeID: modeID})
	return err
}

// Watch blocks until ctx is canceled, printing session updates as they arrive.
func (c *Client) Watch(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

func (c *Client) SetConfigOption(ctx context.Context, key, value string) error {
	_, err := c.ClientConnection.SetSessionConfigOption(ctx, &acp.SetSessionConfigOptionRequest{
		SessionID: c.sessionID, ConfigID: acp.SessionConfigID(key), Value: acp.SessionConfigValueID(value),
	})
	return err
}

func (c *Client) SetModel(ctx context.Context, modelID acp.ModelID) error {
	_, err := c.ClientConnection.SetSessionModel(ctx, &acp.SetSessionModelRequest{
		SessionID: c.sessionID, ModelID: modelID,
	})
	return err
}

func (c *Client) Logout(ctx context.Context) error {
	_, err := c.ClientConnection.Logout(ctx, &acp.LogoutRequest{})
	return err
}

func (c *Client) ListProviders(ctx context.Context) ([]acp.ProviderInfo, error) {
	resp, err := c.ClientConnection.ListProviders(ctx, &acp.ListProvidersRequest{})
	if err != nil {
		return nil, err
	}
	return resp.Providers, nil
}

func (c *Client) SetProviders(ctx context.Context, id, apiType, baseURL string) error {
	_, err := c.ClientConnection.SetProviders(ctx, &acp.SetProvidersRequest{
		ID: id, APIType: acp.LlmProtocol(apiType), BaseURL: baseURL,
	})
	return err
}

func (c *Client) DisableProviders(ctx context.Context, id string) error {
	_, err := c.ClientConnection.DisableProviders(ctx, &acp.DisableProvidersRequest{ID: id})
	return err
}

// SessionUpdate renders session content as formatted markdown.
func (c *Client) SessionUpdate(ctx context.Context, n *acp.SessionNotification) error {
	switch {
	case n.Update.AgentMessageChunk != nil:
		if c.section != "message" {
			c.Write([]byte("\n\n### Agent\n\n"))
			c.section = "message"
		}
		c.Write([]byte(blockText(n.Update.AgentMessageChunk.Content)))

	case n.Update.UserMessageChunk != nil:
		if c.section != "user" {
			c.Write([]byte("\n\n### User\n\n"))
			c.section = "user"
		}
		c.Write([]byte(blockText(n.Update.UserMessageChunk.Content)))

	case n.Update.AgentThoughtChunk != nil:
		if c.section != "thinking" {
			c.Write([]byte("\n\n### Thinking\n\n"))
			c.section = "thinking"
		}
		if !c.hideThinking {
			c.Write([]byte(blockText(n.Update.AgentThoughtChunk.Content)))
		}

	case n.Update.ToolCallUpdate != nil:
		tu := n.Update.ToolCallUpdate
		if c.section != "tool" {
			c.Write([]byte("\n\n### Tool\n\n"))
			c.section = "tool"
		}
		if tu.Status != nil {
			switch *tu.Status {
			case acp.ToolPending:
			case acp.ToolInProgress:
				if tu.Title != "" {
					c.Write(fmt.Appendf(nil, "**`%s`**", tu.Title))
				}
			case acp.ToolCompleted, acp.ToolFailed:
				if tu.RawOutput != nil {
					c.Write(fmt.Appendf(nil, "\n\n````\n%s\n````\n\n", truncateLines(fmt.Sprint(tu.RawOutput), 25)))
				}
			}
		}

	case n.Update.Plan != nil:
		c.Write([]byte("\n\n### Plan\n\n"))
		for _, e := range n.Update.Plan.Entries {
			var icon string
			switch e.Status {
			case acp.PlanCompleted:
				icon = "x"
			case acp.PlanInProgress:
				icon = "-"
			default:
				icon = " "
			}
			c.Write(fmt.Appendf(nil, "- [%s] %s\n", icon, e.Content))
		}
		c.Write([]byte("\n"))
		c.section = "plan"

	case n.Update.CurrentModeUpdate != nil:
		c.Write([]byte("\n\n### Mode\n\n"))
		c.Write(fmt.Appendf(nil, "mode → `%s`", n.Update.CurrentModeUpdate.CurrentModeID))
		c.section = "mode"

	case n.Update.ConfigOptionUpdate != nil:
		c.Write([]byte("\n\n### Config\n\n"))
		for _, u := range n.Update.ConfigOptionUpdate.ConfigOptions {
			if u.Select != nil {
				if string(u.Select.ID) == "model" {
					c.model = string(u.Select.CurrentValue)
				}
				c.Write(fmt.Appendf(nil, "- %s: `%s`\n", u.Select.ID, u.Select.CurrentValue))
			}
			if u.Boolean != nil {
				v := "off"
				if u.Boolean.CurrentValue {
					v = "on"
				}
				c.Write(fmt.Appendf(nil, "- %s: `%s`\n", u.Boolean.ID, v))
			}
		}
		c.Write([]byte("\n"))
		c.section = "config"

	case n.Update.UsageUpdate != nil:
		u := n.Update.UsageUpdate
		c.Write([]byte("\n\n### Usage\n\n"))
		if c.model != "" {
			c.Write(fmt.Appendf(nil, "- model: `%s`\n", c.model))
		}
		c.Write(fmt.Appendf(nil, "- tokens: `%d / %d` (`%.1f%%`)\n", u.Used, u.Size, float64(u.Used)/float64(u.Size)*100))
		if u.Cost != nil && u.Cost.Amount > 0 {
			c.Write(fmt.Appendf(nil, "- cost: $`%.4f`\n", u.Cost.Amount))
		}
		c.Write([]byte("\n"))
		c.section = ""

	case n.Update.SessionInfoUpdate != nil:
		u := n.Update.SessionInfoUpdate
		c.Write([]byte("\n\n### Info\n\n"))
		c.Write(fmt.Appendf(nil, "- session: `%s`\n", n.SessionID))
		if u.Title != "" {
			c.Write(fmt.Appendf(nil, "- title: `%s`\n", u.Title))
		}
		if u.UpdatedAt != "" {
			c.Write(fmt.Appendf(nil, "- updated: `%s`\n", u.UpdatedAt))
		}
		c.Write([]byte("\n"))
		c.section = "info"

	case n.Update.AvailableCommandsUpdate != nil:
		cmds := n.Update.AvailableCommandsUpdate.AvailableCommands
		c.Write([]byte("\n\n### Commands\n\n"))
		for _, cmd := range cmds {
			hint := ""
			if cmd.Input != nil && cmd.Input.Hint != "" {
				hint = fmt.Sprintf(" _%s_", cmd.Input.Hint)
			}
			c.Write(fmt.Appendf(nil, "- **`%s`**%s\n  %s\n", cmd.Name, hint, cmd.Description))
		}
		c.Write([]byte("\n"))
		c.section = "commands"
	}

	return nil
}

func truncateLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= n {
		return s
	}
	return strings.Join(lines[:n], "\n") + "\n..."
}

func blockText(b acp.ContentBlock) string {
	switch {
	case b.Text != nil:
		return b.Text.Text
	case b.Image != nil:
		return fmt.Sprintf("[image: %s]", b.Image.MimeType)
	case b.Audio != nil:
		return fmt.Sprintf("[audio: %s]", b.Audio.MimeType)
	case b.ResourceLink != nil:
		return fmt.Sprintf("[%s](%s)", b.ResourceLink.Name, b.ResourceLink.URI)
	case b.Resource != nil && b.Resource.Resource.Text != nil:
		return b.Resource.Resource.Text.Text
	default:
		return ""
	}
}

// RequestPermission prompts the user to approve or reject a tool call.
func (c *Client) RequestPermission(ctx context.Context, req *acp.RequestPermissionRequest) (*acp.RequestPermissionResponse, error) {
	title := req.ToolCall.Title
	if title == "" {
		title = "unknown"
	}
	fmt.Fprintf(os.Stderr, "\n\n🔐 %s\n", title)
	for i, opt := range req.Options {
		fmt.Fprintf(os.Stderr, "  [%d] %s\n", i+1, opt.Name)
	}
	fmt.Fprint(os.Stderr, "> ")

	scan := bufio.NewScanner(os.Stdin)
	if !scan.Scan() {
		return &acp.RequestPermissionResponse{Outcome: acp.PermissionCancelled()}, nil
	}
	input := strings.TrimSpace(scan.Text())

	if n, err := strconv.Atoi(input); err == nil && n > 0 && n <= len(req.Options) {
		return &acp.RequestPermissionResponse{
			Outcome: acp.PermissionSelected(req.Options[n-1].OptionID),
		}, nil
	}
	return &acp.RequestPermissionResponse{Outcome: acp.PermissionCancelled()}, nil
}
