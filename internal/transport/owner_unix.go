//go:build unix

package transport

import (
	"os"
	"syscall"
)

// ownedByCurrentUser reports whether the file belongs to the user running us.
func ownedByCurrentUser(fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}

// privateToUser reports whether nobody else can enter or write the directory.
func privateToUser(fi os.FileInfo) bool {
	return fi.Mode().Perm()&0o077 == 0
}
