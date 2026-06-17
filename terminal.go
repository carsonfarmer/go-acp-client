package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"sync"

	acp "github.com/carsonfarmer/go-acp-sdk"
)

// Terminal executes commands locally via os/exec, implementing the ACP
// client-side terminal interface.
type Terminal struct {
	mu   sync.Mutex
	cmds map[acp.TerminalID]*terminalCmd
}

type terminalCmd struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	buf     lockedBuf
	done    chan struct{}
	exitErr error
}

type lockedBuf struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuf) Write(p []byte) (n int, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuf) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// NewTerminal returns a ready-to-use Terminal.
func NewTerminal() *Terminal {
	return &Terminal{cmds: make(map[acp.TerminalID]*terminalCmd)}
}

func (t *Terminal) CreateTerminal(ctx context.Context, req *acp.CreateTerminalRequest) (*acp.CreateTerminalResponse, error) {
	cmd := exec.CommandContext(ctx, req.Command, req.Args...)
	cmd.Dir = req.CWD
	cmd.Env = os.Environ()
	for _, ev := range req.Env {
		cmd.Env = append(cmd.Env, ev.Name+"="+ev.Value)
	}

	tc := &terminalCmd{cmd: cmd, done: make(chan struct{})}
	cmd.Stdout, cmd.Stderr = &tc.buf, &tc.buf

	if err := cmd.Start(); err != nil {
		return nil, err
	}

	id := acp.TerminalID(acp.NewUUID())
	t.mu.Lock()
	t.cmds[id] = tc
	t.mu.Unlock()

	go func() {
		err := cmd.Wait()
		tc.mu.Lock()
		tc.exitErr = err
		tc.mu.Unlock()
		close(tc.done)
	}()

	return &acp.CreateTerminalResponse{TerminalID: id}, nil
}

func (t *Terminal) TerminalOutput(_ context.Context, req *acp.TerminalOutputRequest) (*acp.TerminalOutputResponse, error) {
	t.mu.Lock()
	tc, ok := t.cmds[req.TerminalID]
	t.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("terminal %s not found", req.TerminalID)
	}
	resp := &acp.TerminalOutputResponse{Output: tc.buf.String()}
	select {
	case <-tc.done:
		c := exitCode(tc)
		resp.ExitStatus = &acp.TerminalExitStatus{ExitCode: &c}
	default:
	}
	return resp, nil
}

func (t *Terminal) WaitForTerminalExit(ctx context.Context, req *acp.WaitForTerminalExitRequest) (*acp.WaitForTerminalExitResponse, error) {
	t.mu.Lock()
	tc, ok := t.cmds[req.TerminalID]
	t.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("terminal %s not found", req.TerminalID)
	}
	select {
	case <-tc.done:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	c := exitCode(tc)
	return &acp.WaitForTerminalExitResponse{ExitCode: &c}, nil
}

func (t *Terminal) KillTerminal(_ context.Context, req *acp.KillTerminalRequest) (*acp.KillTerminalResponse, error) {
	t.mu.Lock()
	tc, ok := t.cmds[req.TerminalID]
	t.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("terminal %s not found", req.TerminalID)
	}
	tc.mu.Lock()
	defer tc.mu.Unlock()
	if tc.cmd.Process != nil {
		tc.cmd.Process.Kill()
	}
	return &acp.KillTerminalResponse{}, nil
}

func (t *Terminal) ReleaseTerminal(_ context.Context, req *acp.ReleaseTerminalRequest) (*acp.ReleaseTerminalResponse, error) {
	t.mu.Lock()
	tc, ok := t.cmds[req.TerminalID]
	delete(t.cmds, req.TerminalID)
	t.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("terminal %s not found", req.TerminalID)
	}
	tc.mu.Lock()
	defer tc.mu.Unlock()
	if tc.cmd.Process != nil {
		tc.cmd.Process.Kill()
	}
	return &acp.ReleaseTerminalResponse{}, nil
}

func exitCode(tc *terminalCmd) int {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	if tc.exitErr == nil {
		return 0
	}
	if ee, ok := tc.exitErr.(*exec.ExitError); ok {
		return ee.ExitCode()
	}
	return -1
}
