package sealed

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// DatabasePath is path as the SQLite driver can open it. The driver resolves
// links with filepath.EvalSymlinks, which fails in a volume that is mounted in
// a folder and has no letter of its own, but not below the volume's name.
func DatabasePath(path string) string {
	dir, name := filepath.Split(path)
	if _, err := filepath.EvalSymlinks(filepath.Clean(dir)); err == nil {
		return path
	}
	onVolume, err := volumePath(dir)
	if err != nil {
		return path
	}
	return filepath.Join(onVolume, name)
}

// volumePath is the folder dir below the name of its volume.
func volumePath(dir string) (string, error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return "", err
	}
	h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	const volumeNameGUID = 1
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), volumeNameGUID)
	if err != nil {
		return "", err
	}
	return windows.UTF16ToString(buf[:n]), nil
}
