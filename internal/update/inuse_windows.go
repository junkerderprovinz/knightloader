package update

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// stillRuns reports whether path is a program some process runs from, which
// Windows lets nobody open for writing.
func stillRuns(path string) bool {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err == nil {
		f.Close()
		return false
	}
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION)
}
