package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	acp "github.com/carsonfarmer/go-acp-sdk"
)

// FileSystem implements the filesystem-related Client methods by reading
// and writing the local filesystem.
type FileSystem struct{}

func (FileSystem) ReadTextFile(_ context.Context, req *acp.ReadTextFileRequest) (*acp.ReadTextFileResponse, error) {
	f, err := os.Open(req.Path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", req.Path, err)
	}
	defer f.Close()

	if req.Line == 0 && req.Limit == 0 {
		data, err := io.ReadAll(f)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", req.Path, err)
		}
		return &acp.ReadTextFileResponse{Content: string(data)}, nil
	}

	r := bufio.NewReader(f)
	var b strings.Builder
	for i, n := 1, 0; ; i++ {
		s, err := r.ReadString('\n')
		if err != nil && err != io.EOF {
			return nil, fmt.Errorf("read %s: %w", req.Path, err)
		}
		if i >= req.Line && (req.Limit == 0 || n < req.Limit) {
			b.WriteString(s)
			n++
		}
		if err == io.EOF || (req.Limit > 0 && n == req.Limit) {
			return &acp.ReadTextFileResponse{Content: b.String()}, nil
		}
	}
}

func (FileSystem) WriteTextFile(_ context.Context, req *acp.WriteTextFileRequest) (*acp.WriteTextFileResponse, error) {
	if err := os.WriteFile(req.Path, []byte(req.Content), 0644); err != nil {
		return nil, fmt.Errorf("write %s: %w", req.Path, err)
	}
	return &acp.WriteTextFileResponse{}, nil
}
