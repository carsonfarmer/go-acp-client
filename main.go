// Command acp is a CLI client for ACP (Agent Client Protocol) agents.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
)

const usageText = `Usage: acp [-u <url>] [-s <session>] [--hide-thinking] [command] [args...]

Commands:
  new             Create a session
  prompt [text]   Send a prompt (default)
  list [--cwd <path>]   List sessions
  resume          Resume a session
  load            Load a session
  fork            Fork a new session
  watch           Watch session updates
  close           Close the session
  cancel          Cancel running prompt
  config [get|set|list <key>]  Manage session config (model, mode, thinking, etc.)
  logout          Terminate authentication
  default [get|set <id>|clear]  Manage default session
  providers list|set|disable  Manage LLM providers

Flags:
`

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "acp: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	var url, session, msg string
	defURL := "ws://localhost:8080/acp"
	if v := os.Getenv("ACP_URL"); v != "" {
		defURL = v
	}
	flag.StringVar(&url, "u", defURL, "WebSocket agent URL")
	flag.StringVar(&url, "url", defURL, "WebSocket agent URL")
	flag.StringVar(&session, "s", os.Getenv("ACP_SESSION"), "session ID")
	flag.StringVar(&session, "session", "", "session ID")
	flag.StringVar(&msg, "m", "", "prompt text")
	var hideThinking bool
	flag.StringVar(&msg, "message", "", "prompt text")
	flag.BoolVar(&hideThinking, "hide-thinking", false, "hide agent thinking content")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usageText); flag.PrintDefaults() }
	flag.Parse()
	args := flag.Args()
	cmd := "prompt"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	c, err := Dial(ctx, url)
	if err != nil {
		return err
	}
	defer c.Close()
	c.hideThinking = hideThinking
	if session == "" {
		session = loadSavedSession()
	}
	if session == "" && cmd != "new" && cmd != "list" && cmd != "default" {
		session = findRecentSession(ctx, c)
	}
	if session != "" {
		c.SetSessionID(session)
		if cmd != "new" && cmd != "default" {
			c.Show()
			if _, err := c.ResumeSession(ctx); err != nil {
				return fmt.Errorf("resume session: %w", err)
			}
			c.SessionInfo("Session", string(session))
			saveSession(session)
		}
	}
	if cmd != "new" && cmd != "list" && cmd != "default" && c.SessionID() == "" {
		return fmt.Errorf("no session; use 'new' first or pass -s")
	}
	switch cmd {
	case "new":
		cwd, _ := os.Getwd()
		if err := c.NewSession(ctx, cwd); err != nil {
			return err
		}
		c.SessionInfo("Session", string(c.SessionID()))
		saveSession(string(c.SessionID()))
		return nil
	case "list":
		cwd := ""
		for i := 0; i < len(args); i++ {
			if args[i] == "--cwd" {
				if i+1 < len(args) {
					cwd = args[i+1]
					i++
				} else {
					cwd, _ = os.Getwd()
				}
			}
		}
		sessions, err := c.ListSessions(ctx, cwd)
		if err != nil {
			return err
		}
		for _, s := range sessions {
			fmt.Printf("%-36s  %s\n", s.SessionID, s.CWD)
		}
		return nil
	case "resume":
		_, err := c.ResumeSession(ctx)
		return err
	case "load":
		return c.LoadSession(ctx)
	case "close":
		return c.CloseSession(ctx)
	case "fork":
		if err := c.ForkSession(ctx); err != nil {
			return err
		}
		c.SessionInfo("Session", string(c.SessionID()))
		saveSession(string(c.SessionID()))
		return nil
	case "watch":
		return c.Watch(ctx)
	case "cancel":
		return c.Cancel(ctx)
	case "config":
		return handleConfig(ctx, c, args)
	case "logout":
		return c.Logout(ctx)
	case "default":
		return handleDefault(args)
	case "providers":
		return handleProviders(ctx, c, args)
	default:
		if cmd != "prompt" {
			args = append([]string{cmd}, args...)
		}
		text, err := promptText(msg, args)
		if err != nil {
			return err
		}
		_, err = c.Prompt(ctx, text)
		return err
	}
}
