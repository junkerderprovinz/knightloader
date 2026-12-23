//go:build !windows

package sealed

// DatabasePath is path as the SQLite driver can open it.
func DatabasePath(path string) string { return path }
