package main

import (
	"context"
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
