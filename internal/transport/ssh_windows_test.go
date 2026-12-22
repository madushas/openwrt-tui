//go:build windows

package transport

import (
	"strings"
	"testing"
)

// Windows has no Unix control sockets, so it uses its OpenSSH without a
// shared ControlMaster connection: every command is its own ssh call.
func TestSSHOnWindowsHasNoControlMaster(t *testing.T) {
	s, err := NewSSH("router", true)
	if err != nil {
		t.Skipf("no ssh client on this machine: %v", err)
	}
	for _, a := range s.baseArgs() {
		if strings.Contains(a, "ControlMaster") || strings.Contains(a, "ControlPath") || strings.Contains(a, "ControlPersist") {
			t.Fatalf("ControlMaster is Unix-only: %v", s.baseArgs())
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}
