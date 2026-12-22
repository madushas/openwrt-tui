//go:build windows

package transport

import (
	"strings"
	"testing"
)

// The ssh transport shares one connection through Unix control sockets, which
// Windows does not have. It must say so instead of building a bogus path.
func TestSSHTransportRefusesWindows(t *testing.T) {
	_, err := NewSSH("router", true)
	if err == nil || !strings.Contains(err.Error(), "WSL") {
		t.Fatalf("expected a clear refusal, got %v", err)
	}
}
