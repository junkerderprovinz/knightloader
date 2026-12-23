package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/term"

	"github.com/junkerderprovinz/knightloader/internal/lockbox"
	"github.com/junkerderprovinz/knightloader/internal/privdrop"
	"github.com/junkerderprovinz/knightloader/internal/sealed"
	"github.com/junkerderprovinz/knightloader/internal/settings"
	"github.com/junkerderprovinz/parleyport/kit/sealedkey"
)

// unseal prints a file KnightLoader keeps encrypted in dataDir, settings.json
// unless args names another one. On a machine that does not open the key by
// itself it asks for the password.
func unseal(dataDir string, args []string, in *os.File, out, prompt io.Writer) error {
	path := filepath.Join(dataDir, settings.FileName)
	switch len(args) {
	case 0:
	case 1:
		path = args[0]
	default:
		return errors.New("name one file at a time: knightloader unseal [file]")
	}
	if filepath.Ext(path) == ".db" {
		return fmt.Errorf("%s is a database, which has no text to print", path)
	}
	key, err := lockbox.ReadKey(dataDir, privdrop.MachineIDs, func() (string, error) {
		return readSecret(in, prompt, "Password or recovery code: ")
	})
	if errors.Is(err, sealedkey.ErrWrong) {
		return errors.New("that is neither the password nor one of the recovery codes")
	}
	if err != nil {
		return fmt.Errorf("the key in %s: %w", filepath.Join(dataDir, lockbox.FileName), err)
	}
	sealed.Use(key, false)
	f, err := sealed.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(out, f)
	return err
}

// readSecret reads a line from in, which a terminal does not show.
func readSecret(in *os.File, prompt io.Writer, label string) (string, error) {
	if !term.IsTerminal(int(in.Fd())) {
		line, err := bufio.NewReader(in).ReadString('\n')
		if err != nil && line == "" {
			return "", errors.New("no password was given")
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	fmt.Fprint(prompt, label)
	raw, err := term.ReadPassword(int(in.Fd()))
	fmt.Fprintln(prompt)
	return string(raw), err
}
