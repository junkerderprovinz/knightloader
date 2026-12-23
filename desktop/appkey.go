package main

import (
	"errors"

	"github.com/zalando/go-keyring"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
)

// The secret that opens the key of the data folder without a password lives in
// the operating system's credential store (Windows Credential Manager, the
// macOS Keychain, the Secret Service on Linux) under this service and account.
// The versions before kept the key itself there, which lockbox takes over. The
// test build names the service after its own product, so it never opens a real
// installation's data.
var keyringService = "KnightLoader"

const keyringUser = "app-key"

// credentials is the part of go-keyring storedKey uses, so a test can stand in
// for the operating system's store.
type credentials interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
}

type osCredentials struct{}

func (osCredentials) Get(service, user string) (string, error) { return keyring.Get(service, user) }
func (osCredentials) Set(service, user, secret string) error {
	return keyring.Set(service, user, secret)
}

// storedKey is the entry in the credential store as lockbox uses it.
type storedKey struct{ credentials }

func (s storedKey) Get() (*appkey.Key, error) {
	v, err := s.credentials.Get(keyringService, keyringUser)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return appkey.Parse(v)
}

func (s storedKey) Set(k *appkey.Key) error {
	return s.credentials.Set(keyringService, keyringUser, k.Hex())
}
