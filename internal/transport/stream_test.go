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
