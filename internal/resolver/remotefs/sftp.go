package remotefs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"github.com/junkerderprovinz/knightloader/internal/sealed"
)

// sftpTimeout bounds the TCP dial and the SSH handshake, never the transfer
// that follows.
const sftpTimeout = 30 * time.Second

// sftpFS is one authenticated SSH connection with the SFTP subsystem open on
// it. Both handles are kept because closing only the SFTP client leaves the
// SSH connection and its goroutines alive for the life of the process.
type sftpFS struct {
	ssh *ssh.Client
	c   *sftp.Client
}

func (d Dialer) dialSFTP(ctx context.Context, t Target, login Login) (FS, error) {
	if login.Username == "" {
		// SFTP has no anonymous mode; this says "add an account" rather than
		// suggesting a wrong password.
		return nil, fmt.Errorf("remotefs: sftp %s: %w", t.Host, ErrNoAccount)
	}
	cb, err := d.hostKeys()
	if err != nil {
		return nil, err
	}
	// DialContext so a cancelled request stops the dial; ssh.Dial only knows
	// a timeout.
	conn, err := (&net.Dialer{Timeout: sftpTimeout}).DialContext(ctx, "tcp", t.Addr())
	if err != nil {
		return nil, DialError("sftp", t.Addr(), err)
	}
	// The deadline bounds the handshake and is cleared afterwards so it does
	// not cut off the transfer.
	_ = conn.SetDeadline(time.Now().Add(sftpTimeout))
	cfg := &ssh.ClientConfig{
		User:            login.Username,
		Auth:            []ssh.AuthMethod{ssh.Password(login.Password)},
		HostKeyCallback: cb,
		Timeout:         sftpTimeout,
	}
	sc, chans, reqs, err := ssh.NewClientConn(conn, t.Addr(), cfg)
	if err != nil {
		_ = conn.Close()
		return nil, sftpDialError(t, err)
	}
	_ = conn.SetDeadline(time.Time{})
	client := ssh.NewClient(sc, chans, reqs)
	fs, err := sftp.NewClient(client)
	if err != nil {
		_ = client.Close()
		// The login worked but the server has no SFTP subsystem enabled.
		return nil, fmt.Errorf("remotefs: sftp %s: the server accepted the login but would not open an SFTP session: %w", t.Host, err)
	}
	return &sftpFS{ssh: client, c: fs}, nil
}

func (f *sftpFS) Close() error {
	err := f.c.Close()
	if cerr := f.ssh.Close(); err == nil {
		err = cerr
	}
	return err
}

func (f *sftpFS) Stat(_ context.Context, p string) (Entry, error) {
	fi, err := f.c.Stat(p)
	if err != nil {
		return Entry{}, sftpError(p, err)
	}
	return Entry{Name: filepath.ToSlash(fi.Name()), Size: fi.Size(), Dir: fi.IsDir()}, nil
}

func (f *sftpFS) List(_ context.Context, p string) ([]Entry, error) {
	fis, err := f.c.ReadDir(p)
	if err != nil {
		return nil, sftpError(p, err)
	}
	out := make([]Entry, 0, len(fis))
	for _, fi := range fis {
		out = append(out, Entry{Name: fi.Name(), Size: fi.Size(), Dir: fi.IsDir()})
	}
	return out, nil
}

// Open seeks to offset before handing the file back. SFTP reads are addressed
// by offset, so resuming is exact. A seek past the end yields EOF at once,
// which Backend.transfer reports as a short transfer.
func (f *sftpFS) Open(_ context.Context, p string, offset int64) (io.ReadCloser, error) {
	file, err := f.c.Open(p)
	if err != nil {
		return nil, sftpError(p, err)
	}
	if offset > 0 {
		if _, err := file.Seek(offset, io.SeekStart); err != nil {
			_ = file.Close()
			return nil, sftpError(p, err)
		}
	}
	return file, nil
}

// sftpError maps the os errors pkg/sftp makes of SSH_FX_NO_SUCH_FILE and
// SSH_FX_PERMISSION_DENIED into this package's errors. Permission denied
// stays separate from ErrNotFound: one means the path is wrong, the other the
// account.
func sftpError(p string, err error) error {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("remotefs: sftp %s: %w", p, ErrNotFound)
	case errors.Is(err, os.ErrPermission):
		return fmt.Errorf("remotefs: sftp %s: the account is not allowed to read this path", p)
	}
	return fmt.Errorf("remotefs: sftp %s: %w", p, err)
}

// sftpDialError separates a refused credential from other handshake failures.
// x/crypto/ssh has no typed error for it, so the library's own "unable to
// authenticate" text is matched. Anything else stays a plain error, since a
// misread network failure would bench the account as a bad password.
func sftpDialError(t Target, err error) error {
	if msg := err.Error(); strings.Contains(msg, "unable to authenticate") {
		return fmt.Errorf("remotefs: sftp %s: %w", t.Host, ErrAuth)
	}
	return DialError("sftp", t.Addr(), err)
}

// knownHostsMu serialises the read-append cycle in hostKeys, so two tasks
// meeting the same new host do not both append it.
var knownHostsMu sync.Mutex

// hostKeys returns a trust-on-first-use host key check: an unknown host's key
// is recorded, and afterwards it must match, as with ssh(1) after answering
// "yes". Accepting any key would allow a machine in the middle, and refusing
// unknown hosts would lock out a headless app that cannot prompt. A machine in
// the middle on the very first connection remains undetected.
func (d Dialer) hostKeys() (ssh.HostKeyCallback, error) {
	path := d.KnownHostsFile
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("remotefs: sftp: no known-hosts file is configured and this machine has no home directory: %w", err)
		}
		path = filepath.Join(home, ".ssh", "known_hosts")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("remotefs: sftp: %w", err)
	}
	return func(hostport string, remote net.Addr, key ssh.PublicKey) error {
		knownHostsMu.Lock()
		defer knownHostsMu.Unlock()
		accepted, err := sealed.ReadFile(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remotefs: sftp: %w", err)
		}
		verify, err := knownKeys(accepted)
		if err != nil {
			return fmt.Errorf("remotefs: sftp: %s is unreadable: %w", path, err)
		}
		err = verify(hostport, remote, key)
		if err == nil {
			return nil
		}
		var ke *knownhosts.KeyError
		if !errors.As(err, &ke) || len(ke.Want) > 0 {
			// A known host offered a different key: a rebuilt server or a
			// machine in the middle, which cannot be told apart.
			mend := "remove its line from " + path
			if sealed.On() {
				mend = "delete " + path + ", and every server's key is accepted once more"
			}
			return fmt.Errorf("remotefs: sftp %s: the server's host key changed since it was first accepted; "+
				"if the server really was rebuilt, %s: %w", hostport, mend, err)
		}
		// The file is read again on every dial, so a line removed by hand
		// takes effect without a restart.
		// The format is what ssh(1) reads, with the address normalised
		// ("[host]:port" for a non-standard port).
		if len(accepted) > 0 && !bytes.HasSuffix(accepted, []byte("\n")) {
			accepted = append(accepted, '\n')
		}
		line := knownhosts.Line([]string{knownhosts.Normalize(hostport)}, key)
		if err := sealed.Replace(path, append(accepted, line+"\n"...), 0o600); err != nil {
			return fmt.Errorf("remotefs: sftp: %w", err)
		}
		return nil
	}, nil
}

// knownKeys reads the content of a known-hosts file. The knownhosts package
// takes files alone, so a copy lies in the temporary folder while it reads.
func knownKeys(content []byte) (ssh.HostKeyCallback, error) {
	f, err := os.CreateTemp("", "kl-known-hosts-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(content)
	if err := errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	return knownhosts.New(f.Name())
}
