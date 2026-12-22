//go:build !unix

package transport

import "os"

// Ownership and permission bits cannot be judged on this platform; the ssh
// transport itself is Unix-only (see ssh.go), so nothing is enforced here.
func ownedByCurrentUser(os.FileInfo) bool { return true }
func privateToUser(os.FileInfo) bool      { return true }
