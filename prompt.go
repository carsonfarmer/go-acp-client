package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

func promptText(msg string, args []string) (string, error) {
	if msg != "" {
		return msg, nil
	}
	if len(args) > 0 {
		return strings.Join(args, " "), nil
	}
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return "", fmt.Errorf("reading stdin: %w", err)
	}
	if text := strings.TrimSpace(string(data)); text != "" {
		return text, nil
	}
	return "", fmt.Errorf("no prompt text; use -m or pipe input")
}
