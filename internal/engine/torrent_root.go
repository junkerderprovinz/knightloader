package engine

// Where a torrent lands. The client writes a torrent into <folder>/<its
// name>, fixed when the torrent is handed over, before a magnet has named its
// files. So the folder is chosen here, from the name the link carries, as one
// no other download writes into, and a deletion takes only the torrent's own
// files.

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/filemode"
	"github.com/junkerderprovinz/knightloader/internal/resolver/torrent"
)

// torrentRoot is where one torrent lands: dir is the folder it was handed
// over in, path its own folder or, for a single file, that file, and files every
// file it has, relative to dir with "/". nest is the folder made for it when
// its own name was taken, and empty otherwise. before is what dir held when
// the torrent was placed in it, by folded name (see settleTorrent).
type torrentRoot struct {
	dir, path, nest string
	files           []string
	before          map[string]bool
}

// placeTorrent returns the folder a torrent of j is handed over in, dir or
// one made inside it, and notes where it is expected to land. The same task
// starting again in the same folder takes up the place its earlier start had,
// so its files are found again.
func (e *Engine) placeTorrent(j Job, dir string) (string, error) {
	e.rootMu.Lock()
	defer e.rootMu.Unlock()
	if TakesUpAgain(j.TorrentRoot, dir) {
		r := placeOf(dir, j.TorrentRoot)
		e.roots[j.TaskID] = r
		return r.dir, nil
	}
	name := expectedName(j)
	if name == "" {
		// Checked once the client has named it, against what the folder
		// holds now (see settleTorrent).
		e.roots[j.TaskID] = torrentRoot{dir: dir, before: namesIn(dir)}
		return dir, nil
	}
	target := filepath.Join(dir, name)
	if !e.takenLocked(j.TaskID, target) {
		// The torrent can still turn out to have another name.
		e.roots[j.TaskID] = torrentRoot{dir: dir, path: target, before: namesIn(dir)}
		return dir, nil
	}
	if err := os.MkdirAll(dir, filemode.Dir); err != nil {
		return "", err
	}
	for n := 1; ; n++ {
		nest := filepath.Join(dir, name+"."+strconv.Itoa(n))
		if e.takenLocked(j.TaskID, nest) {
			continue
		}
		switch err := os.Mkdir(nest, filemode.Dir); {
		case err == nil:
			log.Printf("%s is taken, so the torrent goes into %s", target, nest)
			e.roots[j.TaskID] = torrentRoot{dir: nest, path: filepath.Join(nest, name), nest: nest}
			return nest, nil
		case !errors.Is(err, fs.ErrExist):
			return "", err
		}
	}
}

// TakesUpAgain reports whether a torrent that landed at root starts again in
// that place when its folder is dir: root is in dir, or in the folder made for
// it there because its name was taken. dir is compared as a path, since the
// settings keep a folder as it was typed.
func TakesUpAgain(root, dir string) bool {
	parent := filepath.Dir(root)
	return root != "" && (samePath(parent, dir) || samePath(filepath.Dir(parent), dir))
}

// placeOf is the place of a torrent that landed at root, put in the folder
// dir.
func placeOf(dir, root string) torrentRoot {
	r := torrentRoot{dir: filepath.Dir(root), path: root}
	if !samePath(r.dir, dir) && samePath(filepath.Dir(r.dir), dir) {
		r.nest = r.dir
	}
	return r
}

// DeleteTorrentFiles deletes the files of a torrent this engine does not know,
// such as one from before a restart. root is where it landed (see
// Job.TorrentRoot), dir the folder it was put in, and paths its files' paths
// inside the torrent. Only those files go, finished or still being written,
// with the folders they leave empty.
func DeleteTorrentFiles(dir, root string, paths []string) {
	if root != "" {
		leftAt(dir, root, paths).remove()
	}
}

// TorrentFiles lists the files DeleteTorrentFiles deletes for the same
// arguments, whether or not they are on disk.
func TorrentFiles(dir, root string, paths []string) []string {
	r := leftAt(dir, root, paths)
	var out []string
	for _, rel := range r.files {
		out = append(out, r.onDisk(rel)...)
	}
	return out
}

// leftAt is the place of a torrent that landed at root, with its files.
func leftAt(dir, root string, paths []string) torrentRoot {
	r := placeOf(dir, root)
	if fi, err := os.Lstat(root); err == nil && fi.IsDir() {
		for _, p := range paths {
			r.files = append(r.files, path.Join(filepath.Base(root), p))
		}
	} else {
		r.files = []string{filepath.Base(root)}
	}
	return r
}

// onDisk is where the file rel of the torrent is, finished or still being
// written.
func (r torrentRoot) onDisk(rel string) []string {
	p := filepath.Join(r.dir, filepath.FromSlash(rel))
	return []string{p, p + ".part"}
}

// expectedName is the name a torrent's folder or file will have, as far as
// is known before the resolve: the task's own from an earlier start, else the
// one the link carries.
func expectedName(j Job) string {
	if n := j.TorrentName; n != "" && n == filepath.Base(n) && n != "." && n != ".." {
		return n
	}
	md, err := (torrent.Resolver{}).Describe(j.URL)
	if err != nil {
		return ""
	}
	return md.Name
}

// takenLocked reports whether p is on disk, as a finished file or one still
// being written, or where another torrent of this engine lands. Caller holds
// rootMu.
func (e *Engine) takenLocked(taskID, p string) bool {
	for _, q := range []string{p, p + ".part"} {
		if _, err := os.Lstat(q); err == nil {
			return true
		}
	}
	return e.claimedLocked(taskID, p)
}

// claimedLocked reports whether another torrent of this engine lands at p.
// Names are compared as a case-insensitive disk would. Caller holds rootMu.
func (e *Engine) claimedLocked(taskID, p string) bool {
	for id, r := range e.roots {
		if id != taskID && (strings.EqualFold(r.path, p) || strings.EqualFold(r.nest, p)) {
			return true
		}
	}
	return false
}

// namesIn is what dir holds, by folded name, or nil when it cannot be read.
// A folder not made yet holds nothing.
func namesIn(dir string) map[string]bool {
	f, err := os.Open(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]bool{}
	}
	if err != nil {
		return nil
	}
	defer f.Close()
	names, err := f.Readdirnames(-1)
	if err != nil {
		return nil
	}
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[strings.ToLower(n)] = true
	}
	return out
}

// landsOnAnotherLocked reports whether a torrent resolved in r.dir as rel
// lands on something not its own: what dir held before the hand-over, or the
// place of another torrent. The disk as it is now cannot tell, since the
// client may create the torrent's empty files as it takes it. Without a
// record of before, anything on disk counts. Caller holds rootMu.
func (e *Engine) landsOnAnotherLocked(taskID string, r torrentRoot, rel string) bool {
	root := filepath.Join(r.dir, filepath.FromSlash(rel))
	if r.before == nil {
		return e.takenLocked(taskID, root)
	}
	top, _, _ := strings.Cut(strings.ToLower(rel), "/")
	return r.before[top] || r.before[top+".part"] || e.claimedLocked(taskID, root)
}

// settleTorrent records where a torrent lands and which files are its own,
// and returns its folder or file. A torrent that turned out to have another
// name than its link said is refused when that name was taken, since the
// client has already fixed the folder and would write into another
// download's files, which removing the torrent with its files would then take.
func (e *Engine) settleTorrent(taskID string, c content) (string, error) {
	files := c.landing()
	if len(files) == 0 {
		return "", errors.New("the torrent names no files")
	}
	rel := files[0]
	if c.name != "" {
		rel = c.name
	}
	e.rootMu.Lock()
	defer e.rootMu.Unlock()
	r, ok := e.roots[taskID]
	if !ok {
		return "", errors.New("the torrent was removed while it was being handed over")
	}
	root := filepath.Join(r.dir, filepath.FromSlash(rel))
	if r.path != root && r.nest == "" && e.landsOnAnotherLocked(taskID, r, rel) {
		delete(e.roots, taskID)
		return "", fmt.Errorf("not downloaded: %s already exists", root)
	}
	// A large folder's listing would otherwise stay in memory while the
	// torrent runs.
	r.path, r.files, r.before = root, files, nil
	e.roots[taskID] = r
	if c.name != "" {
		// On disk at once, so a torrent of the same name started later finds
		// it taken even before the first piece arrives.
		if err := os.MkdirAll(root, filemode.Dir); err != nil {
			return "", err
		}
	}
	return root, nil
}

// settleModes gives a finished torrent's files, and the folders between them
// and its download folder, the modes the umask asks for. A torrent client
// that runs with a umask of its own, or makes a finished file read-only,
// would otherwise leave the SMB account of an Unraid share with UMASK=000
// unable to move or delete the download. A file left out of the
// selection may not exist, which is not a failure.
func (e *Engine) settleModes(taskID string) {
	e.rootMu.Lock()
	r, ok := e.roots[taskID]
	e.rootMu.Unlock()
	if !ok {
		return
	}
	var failed int
	var first error
	settle := func(p string) {
		if err := filemode.Settle(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			if failed == 0 {
				first = err
			}
			failed++
		}
	}
	folders := map[string]bool{}
	for _, rel := range r.files {
		p := filepath.Join(r.dir, filepath.FromSlash(rel))
		settle(p)
		for d := filepath.Dir(p); len(d) > len(r.dir); d = filepath.Dir(d) {
			folders[d] = true
		}
	}
	for d := range folders {
		settle(d)
	}
	if failed > 0 {
		log.Printf("could not set the modes of %d files and folders of %s: %v", failed, r.path, first)
	}
}

// unplace forgets where a torrent that did not start would have landed, and
// removes the folders made for it while they are empty.
func (e *Engine) unplace(taskID string) {
	r, ok := e.takeRoot(taskID)
	if !ok {
		return
	}
	for _, d := range []string{r.path, r.nest} {
		if fi, err := os.Lstat(d); err == nil && fi.IsDir() {
			_ = os.Remove(d)
		}
	}
}

// takeRoot removes a torrent from the ones this engine knows and returns
// where it landed.
func (e *Engine) takeRoot(taskID string) (torrentRoot, bool) {
	e.rootMu.Lock()
	defer e.rootMu.Unlock()
	r, ok := e.roots[taskID]
	delete(e.roots, taskID)
	return r, ok
}

// remove deletes the torrent's own files, finished or still being written,
// and then the folders they leave empty, its own and the one made for it.
// Anything else that ended up in them stays.
func (r torrentRoot) remove() {
	folders := map[string]bool{}
	for _, rel := range r.files {
		p := filepath.Join(r.dir, filepath.FromSlash(rel))
		for _, f := range r.onDisk(rel) {
			if err := removeSoon(f); err != nil {
				log.Printf("could not delete %s: %v", f, err)
			}
		}
		for d := filepath.Dir(p); len(d) > len(r.dir); d = filepath.Dir(d) {
			folders[d] = true
		}
	}
	deepest := make([]string, 0, len(folders))
	for d := range folders {
		deepest = append(deepest, d)
	}
	slices.SortFunc(deepest, func(a, b string) int { return len(b) - len(a) })
	for _, d := range deepest {
		_ = os.Remove(d)
	}
	if r.nest != "" {
		_ = os.Remove(r.nest)
	}
}

// removeSoon deletes p, trying again for a moment while it fails. The client
// lets go of a torrent's files a little after it lets go of the torrent, and
// until then Windows refuses to delete them.
func removeSoon(p string) error {
	var err error
	for range 20 {
		err = os.Remove(p)
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return err
}
