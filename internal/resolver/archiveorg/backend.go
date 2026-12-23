package archiveorg

import (
	"github.com/junkerderprovinz/knightloader/internal/core"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/ownlogin"
)

// Backend downloads the archive's files, on the stored login where a file
// needs one.
type Backend struct {
	*ownlogin.Login
	*hoster.Backend
}

func NewBackend(c *Client, eng hoster.Downloader, onUpdate func(taskID string, u core.Update)) *Backend {
	return &Backend{Login: c.Login, Backend: hoster.NewBackend("archive.org", c, eng, onUpdate)}
}
