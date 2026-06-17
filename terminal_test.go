package main

import (
	"context"
	"testing"
	"time"

	acp "github.com/carsonfarmer/go-acp-sdk"
)

func TestTerminalEcho(t *testing.T) {
	r := NewTerminal()
	ctx := context.Background()

	resp, err := r.CreateTerminal(ctx, &acp.CreateTerminalRequest{
		Command: "echo",
		Args:    []string{"hello"},
	})
	if err != nil {
		t.Fatal(err)
	}

	out, err := r.WaitForTerminalExit(ctx, &acp.WaitForTerminalExitRequest{
		TerminalID: resp.TerminalID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if *out.ExitCode != 0 {
		t.Errorf("exit code = %d", *out.ExitCode)
	}

	r.ReleaseTerminal(ctx, &acp.ReleaseTerminalRequest{TerminalID: resp.TerminalID})
}

func TestTerminalNotFound(t *testing.T) {
	r := NewTerminal()
	ctx := context.Background()

	_, err := r.TerminalOutput(ctx, &acp.TerminalOutputRequest{TerminalID: "nope"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestTerminalReleaseRemoves(t *testing.T) {
	r := NewTerminal()
	ctx := context.Background()

	resp, _ := r.CreateTerminal(ctx, &acp.CreateTerminalRequest{Command: "sleep", Args: []string{"10"}})
	r.ReleaseTerminal(ctx, &acp.ReleaseTerminalRequest{TerminalID: resp.TerminalID})

	_, err := r.TerminalOutput(ctx, &acp.TerminalOutputRequest{TerminalID: resp.TerminalID})
	if err == nil {
		t.Fatal("expected error after release")
	}
}

func TestTerminalKill(t *testing.T) {
	r := NewTerminal()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resp, err := r.CreateTerminal(ctx, &acp.CreateTerminalRequest{Command: "sleep", Args: []string{"10"}})
	if err != nil {
		t.Fatal(err)
	}

	r.KillTerminal(ctx, &acp.KillTerminalRequest{TerminalID: resp.TerminalID})

	out, err := r.WaitForTerminalExit(ctx, &acp.WaitForTerminalExitRequest{TerminalID: resp.TerminalID})
	if err != nil {
		t.Fatal(err)
	}
	if *out.ExitCode == 0 {
		t.Error("expected non-zero exit after kill")
	}

	r.ReleaseTerminal(ctx, &acp.ReleaseTerminalRequest{TerminalID: resp.TerminalID})
}

func TestTerminalExitCodeNil(t *testing.T) {
	r := NewTerminal()
	ctx := context.Background()

	resp, _ := r.CreateTerminal(ctx, &acp.CreateTerminalRequest{Command: "true"})
	out, err := r.WaitForTerminalExit(ctx, &acp.WaitForTerminalExitRequest{TerminalID: resp.TerminalID})
	if err != nil {
		t.Fatal(err)
	}
	if *out.ExitCode != 0 {
		t.Errorf("exit code = %d", *out.ExitCode)
	}
	r.ReleaseTerminal(ctx, &acp.ReleaseTerminalRequest{TerminalID: resp.TerminalID})
}

func TestTerminalOutputWhileRunning(t *testing.T) {
	r := NewTerminal()
	ctx := context.Background()

	resp, err := r.CreateTerminal(ctx, &acp.CreateTerminalRequest{
		Command: "sleep",
		Args:    []string{"1"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Output while still running — should get buffered output, no exit status.
	out, err := r.TerminalOutput(ctx, &acp.TerminalOutputRequest{TerminalID: resp.TerminalID})
	if err != nil {
		t.Fatal(err)
	}
	if out.ExitStatus != nil {
		t.Error("expected no exit status while running")
	}

	r.ReleaseTerminal(ctx, &acp.ReleaseTerminalRequest{TerminalID: resp.TerminalID})
}
