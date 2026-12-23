package backup

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
)

// lockedWith is archive locked to every one of passwords, as the install with
// key own locks it.
func lockedWith(t *testing.T, archive []byte, own *appkey.Key, passwords ...string) []byte {
	t.Helper()
	var locks []PasswordLock
	for _, password := range passwords {
		l, err := NewPasswordLock(password)
		if err != nil {
			t.Fatal(err)
		}
		locks = append(locks, l)
	}
	locked, err := LockArchive(archive, locks, own)
	if err != nil {
		t.Fatal(err)
	}
	return locked
}

// scryptLocked is archive locked the way version 3.2.0 did.
func scryptLocked(t *testing.T, archive []byte, password string) []byte {
	t.Helper()
	to, err := age.NewScryptRecipient(password)
	if err != nil {
		t.Fatal(err)
	}
	to.SetWorkFactor(16)
	var out bytes.Buffer
	w, err := age.Encrypt(&out, to)
	if err != nil {
		t.Fatal(err)
	}
	w.Write(archive)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestALockedArchiveOpensOnlyWithItsPassword(t *testing.T) {
	archive := []byte("PK\x03\x04 settings.json router-secret")
	key, _ := appkey.Generate()
	for name, locked := range map[string][]byte{
		"locked":                  lockedWith(t, archive, key, "another one", "open sesame"),
		"locked by version 3.2.0": scryptLocked(t, archive, "open sesame"),
	} {
		t.Run(name, func(t *testing.T) {
			if bytes.Contains(locked, []byte("router-secret")) || !IsLocked(locked) {
				t.Fatal("the locked archive is readable without the password")
			}
			if got, err := Open(locked, "open sesame", key); err != nil || !bytes.Equal(got, archive) {
				t.Fatalf("Open with the password = %q, %v", got, err)
			}
			if _, err := Open(locked, "", key); !errors.Is(err, ErrLocked) {
				t.Errorf("Open without a password = %v, want ErrLocked", err)
			}
			if _, err := Open(locked, "open sesame!", key); !errors.Is(err, ErrLockPassword) {
				t.Errorf("Open with another password = %v, want ErrLockPassword", err)
			}
		})
	}
}

func TestOnlyTheInstallThatLockedAnArchiveOpensItWithItsKey(t *testing.T) {
	archive := []byte("PK\x03\x04 settings.json")
	key, _ := appkey.Generate()
	other, _ := appkey.Generate()
	locked := lockedWith(t, archive, key, "open sesame")
	if got, err := OpenOwn(locked, key); err != nil || !bytes.Equal(got, archive) {
		t.Errorf("OpenOwn = %q, %v", got, err)
	}
	for name, c := range map[string]struct {
		upload []byte
		key    *appkey.Key
	}{
		"another install":         {locked, other},
		"an install without key":  {locked, nil},
		"locked by version 3.2.0": {scryptLocked(t, archive, "open sesame"), key},
	} {
		if _, err := OpenOwn(c.upload, c.key); !errors.Is(err, ErrLocked) {
			t.Errorf("%s: OpenOwn = %v, want ErrLocked", name, err)
		}
	}
	if got, err := OpenOwn(archive, key); err != nil || !bytes.Equal(got, archive) {
		t.Errorf("OpenOwn of a plain archive = %q, %v", got, err)
	}
}

func TestOpenTakesEveryOlderKindAsBefore(t *testing.T) {
	key, _ := appkey.Generate()
	archive := []byte("PK\x03\x04 settings.json")
	sealed, err := Seal(key, archive)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Open(sealed, "", key); err != nil || !bytes.Equal(got, archive) {
		t.Errorf("Open of a sealed archive = %q, %v", got, err)
	}
	if _, err := Open(sealed, "a password"); !errors.Is(err, ErrNeedsKey) {
		t.Errorf("Open of a sealed archive without its key = %v, want ErrNeedsKey", err)
	}
	if got, err := Open(archive, "a password"); err != nil || !bytes.Equal(got, archive) {
		t.Errorf("Open of a plain archive = %q, %v", got, err)
	}
}

// withStanza is a locked archive whose scrypt stanza line is replaced by the
// one fields make.
func withStanza(t *testing.T, fields ...string) []byte {
	t.Helper()
	locked := scryptLocked(t, []byte("PK"), "open sesame")
	head, rest, _ := bytes.Cut(locked, []byte("\n"))
	_, rest, _ = bytes.Cut(rest, []byte("\n"))
	line := strings.Join(append([]string{"->", "scrypt"}, fields...), " ")
	return append(append(append(head, '\n'), line+"\n"...), rest...)
}

func TestTheStanzaIsCheckedBeforeAKeyIsDerived(t *testing.T) {
	salt := base64.RawStdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 16))
	for name, upload := range map[string][]byte{
		"work factor 19":         withStanza(t, salt, "19"),
		"work factor 40":         withStanza(t, salt, "40"),
		"no work factor":         withStanza(t, salt),
		"a word for a factor":    withStanza(t, salt, "sixteen"),
		"a signed factor":        withStanza(t, salt, "+16"),
		"a leading zero":         withStanza(t, salt, "016"),
		"a salt of 15 bytes":     withStanza(t, base64.RawStdEncoding.EncodeToString(make([]byte, 15)), "16"),
		"a salt of 17 bytes":     withStanza(t, base64.RawStdEncoding.EncodeToString(make([]byte, 17)), "16"),
		"a salt that is no salt": withStanza(t, "!!!!", "16"),
		"an extra argument":      withStanza(t, salt, "16", "16"),
		"no stanza":              []byte("age-encryption.org/v1\n--- AAAA\n"),
	} {
		_, err := Open(upload, "open sesame")
		if !errors.Is(err, ErrLockRefused) {
			t.Errorf("%s: Open = %v, want ErrLockRefused", name, err)
		}
	}
	// The limit itself still opens, as far as the password goes.
	if _, err := Open(withStanza(t, salt, "18"), "open sesame"); errors.Is(err, ErrLockRefused) {
		t.Errorf("work factor 18 is refused: %v", err)
	}
}

func TestASecondStanzaIsRefused(t *testing.T) {
	salt := base64.RawStdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 16))
	locked := scryptLocked(t, []byte("PK"), "open sesame")
	head, rest, _ := bytes.Cut(locked, []byte("\n"))
	upload := append(append(head, '\n'), "-> scrypt "+salt+" 30\nAAAA\n"...)
	upload = append(upload, rest...)
	if _, err := Open(upload, "open sesame"); !errors.Is(err, ErrLockRefused) {
		t.Errorf("Open = %v, want ErrLockRefused", err)
	}
}

// withHeader is an archive locked to a password whose stanza lines are
// replaced by lines.
func withHeader(t *testing.T, lines ...string) []byte {
	t.Helper()
	locked := lockedWith(t, []byte("PK"), nil, "open sesame")
	end := bytes.Index(locked, []byte("\n---"))
	header := string(lockMagic) + strings.Join(lines, "\n")
	return append([]byte(header), locked[end:]...)
}

func TestAnUploadNamesNoMorePasswordsThanARestoreTries(t *testing.T) {
	salt := "-> " + saltStanza + " " + base64.RawStdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 16)) + "\n"
	key := "-> " + keyStanza + " AAAA\nAAAA"
	many := func(n int) []string { return strings.Split(strings.Repeat(salt+"|"+key+"|", n), "|") }
	short := "-> " + saltStanza + " AAAA\n"
	for name, lines := range map[string][]string{
		"too many passwords":      many(maxPasswords + 1),
		"a header without an end": {strings.Repeat(key+"\n", 4000)},
		"no password":             {key},
		"a salt without a key":    {salt},
		"two salts for one key":   {salt, salt, key},
		"a short salt":            {short, key},
		"a public key":            {"-> X25519 AAAA\nAAAA"},
	} {
		var trimmed []string
		for _, l := range lines {
			if l != "" {
				trimmed = append(trimmed, strings.TrimSuffix(l, "\n"))
			}
		}
		if _, err := Open(withHeader(t, trimmed...), "open sesame"); !errors.Is(err, ErrLockRefused) {
			t.Errorf("%s: Open = %v, want ErrLockRefused", name, err)
		}
	}
}

func TestAChangedLockedArchiveIsRefused(t *testing.T) {
	locked := lockedWith(t, bytes.Repeat([]byte("PK"), 1000), nil, "open sesame")
	locked[len(locked)-10] ^= 1
	if _, err := Open(locked, "open sesame"); err == nil || errors.Is(err, ErrLockPassword) {
		t.Errorf("Open = %v, want the damage named", err)
	}
}
