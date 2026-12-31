// Package sealed keeps the app's own files encrypted, so a copy of the data
// folder names no link, file, host or person. It does so only while a password
// opens the key as well, since a folder nobody can open is lost with its
// machine. Reading takes either form, and the form is one for the whole
// process.
package sealed

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/junkerderprovinz/parleyport/kit/sealeddb"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/fsretry"
)

// ErrLocked is returned for a sealed file while no key is in use.
var ErrLocked = errors.New("it is sealed, and the key that opens it is locked")

var form struct {
	sync.RWMutex
	key *appkey.Key
	on  bool
}

// Use sets the key, and whether files are written sealed with it. Files
// written before keep their form until Rewrite.
func Use(key *appkey.Key, on bool) {
	form.Lock()
	defer form.Unlock()
	form.key, form.on = key, on
}

// On reports whether files are written sealed.
func On() bool {
	_, on := inUse()
	return on
}

func inUse() (key *appkey.Key, on bool) {
	form.RLock()
	defer form.RUnlock()
	return form.key, form.on
}

// Open opens the file at path for reading, sealed or not.
func Open(path string) (io.ReadCloser, error) {
	defer hold(path)()
	return open(path)
}

func open(path string) (io.ReadCloser, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	raw := bufio.NewReader(f)
	in := reading{Reader: raw, Closer: f}
	head, _ := raw.Peek(max(appkey.StreamPrefixLen, len(recordPrefix)))
	key, _ := inUse()
	switch {
	case isRecord(head):
		in.Reader = &logReader{key: key, from: raw}
	case appkey.IsSealedStream(head):
		if key == nil {
			err = ErrLocked
		} else {
			in.Reader, err = key.OpenFrom(raw)
		}
		if err != nil {
			f.Close()
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
	}
	return in, nil
}

type reading struct {
	io.Reader
	io.Closer
}

// ReadFile reads the file at path, sealed or not.
func ReadFile(path string) ([]byte, error) {
	defer hold(path)()
	f, err := open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// Create creates the file at path in the form in use, as os.OpenFile would
// with perm. It is complete once it is closed without an error.
func Create(path string, perm fs.FileMode) (io.WriteCloser, error) {
	return create(path, os.O_TRUNC, perm)
}

func create(path string, flag int, perm fs.FileMode) (io.WriteCloser, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|flag, perm)
	if err != nil {
		return nil, err
	}
	out := writing{WriteCloser: nopCloser{f}, file: f}
	if key, on := inUse(); on {
		if out.WriteCloser, err = key.SealTo(f); err != nil {
			f.Close()
			return nil, fmt.Errorf("seal %s: %w", path, err)
		}
	}
	return out, nil
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

// writing is a file whose sealing ends before it is synced and closed.
type writing struct {
	io.WriteCloser
	file *os.File
}

func (w writing) Close() error {
	err := w.WriteCloser.Close()
	if err == nil {
		err = w.file.Sync()
	}
	return errors.Join(err, w.file.Close())
}

// WriteFile writes data to path in the form in use, as os.WriteFile does.
func WriteFile(path string, data []byte, perm fs.FileMode) error {
	f, err := Create(path, perm)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

// holds keeps reading and changing one file apart. Windows Server can show a
// file as missing for the moment another is renamed over it, and most callers
// take a missing file for an empty one.
var holds sync.Map

func hold(path string) (release func()) {
	mu, _ := holds.LoadOrStore(filepath.Clean(path), &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	return mu.(*sync.Mutex).Unlock
}

// Replace is fsretry.Replace in the form in use.
func Replace(path string, data []byte, perm fs.FileMode) error {
	defer hold(path)()
	if key, on := inUse(); on {
		var b bytes.Buffer
		w, err := key.SealTo(&b)
		if err == nil {
			_, err = w.Write(data)
		}
		if err == nil {
			err = w.Close()
		}
		if err != nil {
			return fmt.Errorf("seal %s: %w", path, err)
		}
		data = b.Bytes()
	}
	return fsretry.Replace(path, data, perm)
}

// Remove is os.Remove for a file Rewrite may be at work on, which would
// otherwise put it back.
func Remove(path string) error {
	defer hold(path)()
	return os.Remove(path)
}

// Rewrite brings the file at path into the form in use. The old file goes
// only once the new one has been read back. A sealed file the key does not
// open is an error even where its form is right, since whoever reads it next
// may take it for a damaged one. A missing file is fine.
func Rewrite(path string) error {
	defer hold(path)()
	raw, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	head := make([]byte, appkey.StreamPrefixLen)
	n, _ := io.ReadFull(raw, head)
	info, err := raw.Stat()
	raw.Close()
	if err != nil {
		return err
	}
	sealed := appkey.IsSealedStream(head[:n])
	if !sealed && !On() {
		return nil
	}
	from, err := open(path)
	if err != nil {
		return err
	}
	defer from.Close()
	if sealed == On() {
		return nil
	}

	return swap(path, func(tmp string, plain io.Writer) error {
		to, err := create(tmp, os.O_EXCL, info.Mode().Perm())
		if err != nil {
			return err
		}
		_, err = io.Copy(io.MultiWriter(to, plain), from)
		// Windows does not replace a file that is still open.
		return errors.Join(err, to.Close(), from.Close())
	}, open)
}

// swap puts a file in the other form in place of the one at path, once it has
// been read back. write makes it at tmp and says what it holds in plain.
func swap(path string, write func(tmp string, plain io.Writer) error, read func(string) (io.ReadCloser, error)) error {
	tmp := tempName(path)
	defer os.Remove(tmp)
	want, got := sha256.New(), sha256.New()
	if err := write(tmp, want); err != nil {
		return fmt.Errorf("rewrite %s: %w", path, err)
	}
	back, err := read(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(got, back)
	if err = errors.Join(err, back.Close()); err != nil {
		return fmt.Errorf("read back %s: %w", path, err)
	}
	if !bytes.Equal(want.Sum(nil), got.Sum(nil)) {
		return fmt.Errorf("rewrite %s: the copy differs from the file", path)
	}
	return fsretry.Rename(tmp, path)
}

// tempName has the shape of fsretry's, so one pattern finds what either left.
func tempName(path string) string {
	return filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".tmp-"+rand.Text())
}

// databasePragmas apply to every database connection. In WAL mode an open
// connection holds a lock on the file, which sealeddb needs to change the
// form of a database in use. The driver syncs that mode only now and then, so
// a power cut could take back the latest commits.
var databasePragmas = []string{"journal_mode=WAL", "synchronous=FULL"}

// VolatileDatabases makes the databases opened from here on skip the sync at
// every commit, for tests, where only a power cut would lose something.
func VolatileDatabases() {
	databasePragmas = []string{"journal_mode=WAL", "synchronous=OFF"}
}

// Database opens the SQLite database at path in the form in use, converting
// it where it has the other one.
func Database(ctx context.Context, path string) (*sealeddb.DB, error) {
	key, on := inUse()
	o := sealeddb.Options{Clear: !on, Pragmas: databasePragmas}
	if key != nil {
		o.Key = key.Bytes()
	}
	return sealeddb.Open(ctx, DatabasePath(path), o)
}

// CopyDatabase writes a copy of db to a new file at path in the form in use.
func CopyDatabase(ctx context.Context, db *sealeddb.DB, path string) error {
	var raw []byte
	if key, on := inUse(); on {
		raw = key.Bytes()
	}
	return db.Copy(ctx, DatabasePath(path), raw)
}
