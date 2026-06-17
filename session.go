package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	acp "github.com/carsonfarmer/go-acp-sdk"
)

func sessionPath() string {
	cwd, _ := os.Getwd()
	return filepath.Join(cwd, ".acp", "session")
}

func loadSavedSession() string {
	data, err := os.ReadFile(sessionPath())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func saveSession(id string) {
	path := sessionPath()
	os.MkdirAll(filepath.Dir(path), 0700)
	os.WriteFile(path, []byte(id+"\n"), 0600)
}

func findRecentSession(ctx context.Context, c *Client) string {
	cwd, _ := os.Getwd()
	sessions, err := c.ListSessions(ctx, cwd)
	if err != nil || len(sessions) == 0 {
		return ""
	}
	// ponytail: client-side CWD filter; server may not filter.
	var matching []acp.SessionInfo
	for _, s := range sessions {
		if s.CWD == cwd {
			matching = append(matching, s)
		}
	}
	if len(matching) == 0 {
		return ""
	}
	sort.Slice(matching, func(i, j int) bool {
		return matching[i].UpdatedAt > matching[j].UpdatedAt
	})
	return string(matching[0].SessionID)
}

func handleDefault(args []string) error {
	if len(args) == 0 || args[0] == "get" {
		id := loadSavedSession()
		if id == "" {
			fmt.Println("(no default session)")
		} else {
			fmt.Println(id)
		}
		return nil
	}
	switch args[0] {
	case "clear":
		clearSession()
	case "set":
		if len(args) < 2 {
			return fmt.Errorf("set requires a session ID")
		}
		saveSession(args[1])
	default:
		return fmt.Errorf("unknown default sub-command: %s (use get, set, or clear)", args[0])
	}
	return nil
}

func clearSession() {
	os.Remove(sessionPath())
}
