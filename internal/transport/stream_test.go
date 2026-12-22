package transport

import (
	"context"
	"io"
	"strings"
	"testing"
)

type exitTransport struct{ res Result }

func (e exitTransport) Run(context.Context, string, io.Reader) (Result, error) { return e.res, nil }
func (exitTransport) Describe() string                                         { return "exit" }
func (exitTransport) Close() error                                             { return nil }

func TestStreamFallbackReportsNonZeroExit(t *testing.T) {
	var got []string
	err := Stream(context.Background(), exitTransport{res: Result{Stdout: "line one\n", Stderr: "boom", ExitCode: 2}}, "cmd", func(s string) {
		got = append(got, s)
	})
	if err == nil || !strings.Contains(err.Error(), "exit 2") {
		t.Fatalf("Stream must report the non-zero exit, got %v", err)
	}
	if len(got) != 1 || got[0] != "line one" {
		t.Fatalf("output lines lost: %v", got)
	}
}

type recordingTransport struct{ cmd string }

func (r *recordingTransport) Run(_ context.Context, cmd string, _ io.Reader) (Result, error) {
	r.cmd = cmd
	return Result{}, nil
}
func (*recordingTransport) Describe() string { return "rec" }
func (*recordingTransport) Close() error     { return nil }

// The stderr redirect must apply to the whole command: appending it to a
// command that ends in a comment would redirect nothing.
func TestStreamFallbackKeepsTheCommandWhole(t *testing.T) {
	r := &recordingTransport{}
	_ = Stream(context.Background(), r, "echo hi # note", func(string) {})
	if r.cmd != "{ echo hi # note; } 2>&1" {
		t.Fatalf("command = %q", r.cmd)
	}
}
