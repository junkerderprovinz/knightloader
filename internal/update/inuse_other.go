//go:build !windows

package update

// stillRuns reports false: outside Windows a running program can be removed.
func stillRuns(string) bool { return false }
