package backup

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"

	"filippo.io/age"
	"golang.org/x/crypto/argon2"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
)

// PasswordLock locks archives to a password without knowing it: Recipient is
// an age key made from the password and Salt, which encrypts and cannot
// decrypt.
type PasswordLock struct {
	Salt      []byte `json:"salt"`
	Recipient string `json:"recipient"`
}

// An archive leaves the machine, where nothing slows down whoever tries
// passwords on it. The cost is fixed, so an upload cannot name a higher one.
const (
	lockMemoryKiB = 64 * 1024
	lockTime      = 3
	// maxPasswords is the most passwords an upload may ask a restore to try.
	maxPasswords = 8
)

// The stanzas of an archive locked to passwords. saltStanza holds the salt for
// the key stanza after it. A key stanza without a salt is for the install that
// made the archive.
const (
	saltStanza = "knightloader-argon2id"
	keyStanza  = "mlkem768x25519"
)

// ownPurpose derives the install's own age key from its key.
const ownPurpose = "backup lock"

// NewPasswordLock is the lock password opens.
func NewPasswordLock(password string) (PasswordLock, error) {
	salt := make([]byte, lockSaltLen)
	rand.Read(salt)
	id, err := passwordIdentity(password, salt)
	if err != nil {
		return PasswordLock{}, err
	}
	return PasswordLock{Salt: salt, Recipient: id.Recipient().String()}, nil
}

// Fits reports whether password opens what l locks.
func (l PasswordLock) Fits(password string) bool {
	id, err := passwordIdentity(password, l.Salt)
	return err == nil && id.Recipient().String() == l.Recipient
}

func passwordIdentity(password string, salt []byte) (*age.HybridIdentity, error) {
	return seededIdentity(argon2.IDKey([]byte(password), salt, lockTime, lockMemoryKiB, 1, 32))
}

func ownIdentity(key *appkey.Key) (*age.HybridIdentity, error) {
	return seededIdentity(key.MAC(ownPurpose, nil))
}

func seededIdentity(seed []byte) (*age.HybridIdentity, error) {
	return age.ParseHybridIdentity(bech32("AGE-SECRET-KEY-PQ-", seed))
}

// saltedRecipient puts the salt in front of the key stanza it belongs to.
type saltedRecipient struct {
	*age.HybridRecipient
	salt []byte
}

func (r saltedRecipient) WrapWithLabels(fileKey []byte) ([]*age.Stanza, []string, error) {
	stanzas, labels, err := r.HybridRecipient.WrapWithLabels(fileKey)
	salt := &age.Stanza{Type: saltStanza, Args: []string{base64.RawStdEncoding.EncodeToString(r.salt)}}
	return append([]*age.Stanza{salt}, stanzas...), labels, err
}

// typedPassword opens the key stanzas that follow a salt. checkLock has
// bounded how many there are.
type typedPassword string

func (p typedPassword) Unwrap(stanzas []*age.Stanza) ([]byte, error) {
	for i, s := range stanzas[:len(stanzas)-1] {
		if s.Type != saltStanza {
			continue
		}
		salt, err := decodeSalt(s.Args[0])
		if err != nil {
			return nil, err
		}
		id, err := passwordIdentity(string(p), salt)
		if err != nil {
			return nil, err
		}
		fileKey, err := id.Unwrap(stanzas[i+1 : i+2])
		if !errors.Is(err, age.ErrIncorrectIdentity) {
			return fileKey, err
		}
	}
	return nil, age.ErrIncorrectIdentity
}

func decodeSalt(s string) ([]byte, error) {
	salt, err := base64.RawStdEncoding.Strict().DecodeString(s)
	if err != nil || len(salt) != lockSaltLen {
		return nil, fmt.Errorf("%w: its salt is not %d bytes", ErrLockRefused, lockSaltLen)
	}
	return salt, nil
}
