package mediatools

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/nowindow"
)

// Binary tells one program file from another, and from the same file after an
// update replaced it. The zero value is no file.
type Binary struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	// Modified is in nanoseconds since 1970, so two Binary values compare
	// with == after one of them has been through a file.
	Modified int64 `json:"modified"`
}

// Identify finds the file bin names, looking it up on PATH when it is a bare
// name. ok is false when there is no such file.
func Identify(bin string) (id Binary, ok bool) {
	path, err := exec.LookPath(bin)
	if err != nil {
		return Binary{}, false
	}
	fi, err := os.Stat(path)
	if err != nil {
		return Binary{}, false
	}
	return Binary{Path: path, Size: fi.Size(), Modified: fi.ModTime().UnixNano()}, true
}

func answerPath(dataDir string) string {
	return filepath.Join(ToolsDir(dataDir), "ytdlp-answer.json")
}

// LastAnswer is the yt-dlp that answered --version when it was last asked, or
// the zero Binary. It is kept on disk for the next start, which would
// otherwise wait seconds for the one-file macOS build to answer. A file that
// cannot be read only means asking yt-dlp again.
func LastAnswer(dataDir string) Binary {
	var id Binary
	if b, err := os.ReadFile(answerPath(dataDir)); err != nil || json.Unmarshal(b, &id) != nil {
		return Binary{}
	}
	return id
}

// SaveAnswer replaces what LastAnswer returns. The zero Binary clears it.
func SaveAnswer(dataDir string, id Binary) {
	if LastAnswer(dataDir) == id {
		return
	}
	if id == (Binary{}) {
		_ = os.Remove(answerPath(dataDir))
		return
	}
	b, err := json.MarshalIndent(id, "", "  ")
	if err == nil && os.MkdirAll(ToolsDir(dataDir), 0o755) == nil {
		_ = os.WriteFile(answerPath(dataDir), append(b, '\n'), 0o644)
	}
}

// recheckTimeout is long because nothing waits for Recheck, and a one-file
// build unpacking itself on a slow disk is not broken.
const recheckTimeout = 2 * time.Minute

// Recheck runs the yt-dlp a start trusted.
func Recheck(ctx context.Context, id Binary) error {
	ctx, cancel := context.WithTimeout(ctx, recheckTimeout)
	defer cancel()
	return nowindow.CommandContext(ctx, id.Path, "--version").Run()
}
