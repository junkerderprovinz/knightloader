package main

import (
	"errors"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/lockbox"
)

type memCredentials struct {
	values map[string]string
	getErr error
}

func (m *memCredentials) Get(service, user string) (string, error) {
	if m.getErr != nil {
		return "", m.getErr
	}
	v, ok := m.values[service+"/"+user]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (m *memCredentials) Set(service, user, secret string) error {
	if m.values == nil {
		m.values = map[string]string{}
	}
	m.values[service+"/"+user] = secret
	return nil
}

func openFolder(t *testing.T, dir string, c credentials) *lockbox.Box {
	t.Helper()
	b, err := lockbox.Open(dir, lockbox.Options{Store: storedKey{c}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestTheCredentialStoreOpensTheFolderFromTheFirstStartOn(t *testing.T) {
	dir, c := t.TempDir(), &memCredentials{}
	first := openFolder(t, dir, c)
	if st := first.State(); st.Locked || st.Readable || len(c.values) != 1 {
		t.Fatalf("after the first start: %+v with %d entries in the store", st, len(c.values))
	}
	if again := openFolder(t, dir, c); again.Locked() || again.Key().ID() != first.Key().ID() {
		t.Error("the next start does not open the same key")
	}
}

func TestTheKeyAnOlderVersionStoredIsTakenOver(t *testing.T) {
	key, err := appkey.Generate()
	if err != nil {
		t.Fatal(err)
	}
	c := &memCredentials{}
	if err := (storedKey{c}).Set(key); err != nil {
		t.Fatal(err)
	}
	if got := openFolder(t, t.TempDir(), c).Key().ID(); got != key.ID() {
		t.Errorf("the folder runs on key %s, the store held %s", got, key.ID())
	}
}

func TestAnUnreachableCredentialStoreStillStarts(t *testing.T) {
	if openFolder(t, t.TempDir(), &memCredentials{getErr: errors.New("no secret service")}).Locked() {
		t.Error("the folder is locked although nobody set a password")
	}
}
