package backup

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"filippo.io/age"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
)

// lockMagic starts an archive locked with a password. It is age's own header,
// so the age tool opens such a file too, and the zip inside is the archive.
var lockMagic = []byte("age-encryption.org/v1\n")

// LockedExt is the file extension of a locked archive.
const LockedExt = ".age"

// maxLockWork is the highest scrypt work factor an upload of version 3.2.0 may
// name, which made its locks with 16. Each step doubles the memory as well as
// the time.
const maxLockWork = 18

// lockSaltLen is the length of the salt of either kind of lock.
const lockSaltLen = 16

// maxLockHeader bounds how far into an upload the header is looked for. A key
// stanza takes 1.6 KB.
const maxLockHeader = 32 << 10

var (
	// ErrLocked is a locked archive uploaded without a password.
	ErrLocked = errors.New("this backup is locked with a password; enter it to restore the backup")
	// ErrLockPassword is a locked archive the password given does not open.
	ErrLockPassword = errors.New("this password does not open the backup")
	// ErrLockRefused is a lock this build does not try to open.
	ErrLockRefused = errors.New("this backup is locked in a way KnightLoader does not open")
)

// LockArchive encrypts a whole archive so that the password of every one of
// locks opens it, and so does the install with key own through OpenOwn.
func LockArchive(archive []byte, locks []PasswordLock, own *appkey.Key) ([]byte, error) {
	var to []age.Recipient
	for _, l := range locks {
		r, err := age.ParseHybridRecipient(l.Recipient)
		if err != nil {
			return nil, fmt.Errorf("the key in %s is damaged: %w", LockFile, err)
		}
		to = append(to, saltedRecipient{HybridRecipient: r, salt: l.Salt})
	}
	if own != nil {
		id, err := ownIdentity(own)
		if err != nil {
			return nil, err
		}
		to = append(to, id.Recipient())
	}
	var out bytes.Buffer
	w, err := age.Encrypt(&out, to...)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(archive); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// IsLocked reports whether upload is an archive locked with a password.
func IsLocked(upload []byte) bool {
	return bytes.HasPrefix(upload, lockMagic)
}

// Open returns the archive inside an upload: unlocked with password when it
// is locked, unsealed with one of keys when it is sealed (see Unseal), and as
// it is otherwise.
func Open(upload []byte, password string, keys ...*appkey.Key) ([]byte, error) {
	if !IsLocked(upload) {
		return Unseal(upload, keys...)
	}
	kind, err := checkLock(upload)
	if err != nil {
		return nil, err
	}
	if password == "" {
		return nil, ErrLocked
	}
	var id age.Identity = typedPassword(password)
	if kind == scryptLock {
		scrypt, err := age.NewScryptIdentity(password)
		if err != nil {
			return nil, err
		}
		scrypt.SetMaxWorkFactor(maxLockWork)
		id = scrypt
	}
	return unlock(upload, id, ErrLockPassword)
}

// OpenOwn is Open for an archive that comes back without anybody there to type
// its password: the install that locked it opens it with its key.
func OpenOwn(upload []byte, key *appkey.Key) ([]byte, error) {
	if !IsLocked(upload) {
		return Unseal(upload, key)
	}
	kind, err := checkLock(upload)
	if err != nil {
		return nil, err
	}
	if kind == scryptLock || key == nil {
		return nil, ErrLocked
	}
	id, err := ownIdentity(key)
	if err != nil {
		return nil, err
	}
	return unlock(upload, id, ErrLocked)
}

// unlock decrypts upload with id, and answers refused when id is not among
// those it is locked to.
func unlock(upload []byte, id age.Identity, refused error) ([]byte, error) {
	r, err := age.Decrypt(bytes.NewReader(upload), id)
	if err != nil {
		var wrong *age.NoIdentityMatchError
		if errors.As(err, &wrong) {
			return nil, refused
		}
		return nil, fmt.Errorf("this backup's lock is damaged: %w", err)
	}
	archive, err := io.ReadAll(io.LimitReader(r, MaxUploadBytes+1))
	if err != nil {
		return nil, fmt.Errorf("this backup's lock is damaged: %w", err)
	}
	if len(archive) > MaxUploadBytes {
		return nil, fmt.Errorf("a backup over %d bytes is refused", MaxUploadBytes)
	}
	return archive, nil
}

// The kinds of lock checkLock tells apart: the one LockArchive writes and the
// single scrypt stanza of version 3.2.0.
const (
	passwordLocks = iota
	scryptLock
)

// checkLock reads the header of a locked upload and refuses anything but the
// two kinds of lock KnightLoader has written, before a key is derived from it.
// How many passwords there are to try, and the scrypt work factor, are the
// upload's to name, and either could cost minutes and gigabytes.
func checkLock(upload []byte) (kind int, err error) {
	stanzas, err := lockStanzas(upload)
	if err != nil {
		return 0, err
	}
	if len(stanzas) == 1 && stanzas[0][0] == "scrypt" {
		return scryptLock, checkScrypt(stanzas[0][1:])
	}
	passwords := 0
	for i, s := range stanzas {
		switch s[0] {
		case keyStanza:
		case saltStanza:
			passwords++
			if len(s) != 2 || i+1 == len(stanzas) || stanzas[i+1][0] != keyStanza {
				return 0, fmt.Errorf("%w: a salt in it belongs to no key", ErrLockRefused)
			}
			if _, err := decodeSalt(s[1]); err != nil {
				return 0, err
			}
		default:
			return 0, fmt.Errorf("%w: it is not locked with a password alone", ErrLockRefused)
		}
	}
	if passwords == 0 || passwords > maxPasswords {
		return 0, fmt.Errorf("%w: it names %d passwords", ErrLockRefused, passwords)
	}
	return passwordLocks, nil
}

// lockStanzas returns the type and arguments of every stanza in the header.
func lockStanzas(upload []byte) ([][]string, error) {
	header := upload[len(lockMagic):min(len(upload), maxLockHeader)]
	var stanzas [][]string
	for {
		line, rest, ok := bytes.Cut(header, []byte("\n"))
		if !ok {
			return nil, fmt.Errorf("%w: its header has no end", ErrLockRefused)
		}
		header = rest
		if bytes.HasPrefix(line, []byte("---")) {
			return stanzas, nil
		}
		if args, ok := bytes.CutPrefix(line, []byte("-> ")); ok {
			stanzas = append(stanzas, strings.Split(string(args), " "))
		}
	}
}

// checkScrypt checks the arguments of a scrypt stanza: a salt and a work
// factor written as age writes them.
func checkScrypt(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("%w: its password lock has %d values rather than a salt and a work factor", ErrLockRefused, len(args))
	}
	if _, err := decodeSalt(args[0]); err != nil {
		return err
	}
	work := args[1]
	n, err := strconv.Atoi(work)
	if err != nil || n < 1 || strconv.Itoa(n) != work {
		return fmt.Errorf("%w: its work factor %q is not a number", ErrLockRefused, work)
	}
	if n > maxLockWork {
		return fmt.Errorf("%w: its work factor %d is above %d", ErrLockRefused, n, maxLockWork)
	}
	return nil
}
