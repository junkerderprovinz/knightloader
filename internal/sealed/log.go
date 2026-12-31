package sealed

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/junkerderprovinz/knightloader/internal/appkey"
	"github.com/junkerderprovinz/knightloader/internal/fsretry"
)

// A log is appended to for as long as the process runs and has to be whole
// after a crash, so each of its records is sealed on its own line instead of
// the file as one. A log holds lines of both forms while its form changes.

const (
	recordPrefix  = "kl-sealed-line:v1:"
	recordPurpose = "log"
)

func isRecord(line []byte) bool { return bytes.HasPrefix(line, []byte(recordPrefix)) }

// Record is what to append to a log for p, a record ending in a newline.
func Record(p []byte) ([]byte, error) {
	key, on := inUse()
	if !on {
		return p, nil
	}
	box, err := key.Seal(recordPurpose, bytes.TrimSuffix(p, []byte("\n")))
	if err != nil {
		return nil, err
	}
	return append(base64.RawStdEncoding.AppendEncode([]byte(recordPrefix), box), '\n'), nil
}

// openRecord opens one line of a log. One that is in the clear, or cut off by
// a crash, comes back as it is. The failure is not reported to the key, whose
// listener may log and so come back into the log being read.
func openRecord(key *appkey.Key, line []byte) ([]byte, error) {
	if !isRecord(line) {
		return line, nil
	}
	if key == nil {
		return nil, ErrLocked
	}
	box, err := base64.RawStdEncoding.DecodeString(string(bytes.TrimSpace(line[len(recordPrefix):])))
	if err != nil {
		return line, nil
	}
	plain, err := key.OpenForeign(recordPurpose, box)
	if err != nil {
		return line, nil
	}
	return append(plain, '\n'), nil
}

// OpenLog opens a log for reading, whichever form its lines have.
func OpenLog(path string) (io.ReadCloser, error) {
	defer hold(path)()
	return openLog(path)
}

func openLog(path string) (io.ReadCloser, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	key, _ := inUse()
	return reading{Reader: &logReader{key: key, from: bufio.NewReader(f)}, Closer: f}, nil
}

type logReader struct {
	key  *appkey.Key
	from *bufio.Reader
	rest []byte
}

func (l *logReader) Read(p []byte) (int, error) {
	for len(l.rest) == 0 {
		line, err := l.from.ReadBytes('\n')
		if len(line) == 0 {
			return 0, err
		}
		if l.rest, err = openRecord(l.key, line); err != nil {
			return 0, err
		}
	}
	n := copy(p, l.rest)
	l.rest = l.rest[n:]
	return n, nil
}

// RewriteLog brings every line of the log at path into the form in use, as
// Rewrite does a file. Nothing may append to the log meanwhile.
func RewriteLog(path string) error {
	defer hold(path)()
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	key, on := inUse()
	var out, plain bytes.Buffer
	for line := range bytes.Lines(raw) {
		if on && !isRecord(line) {
			// A crash can cut the last line off before its newline, which a
			// sealed one always gives back.
			whole := append(bytes.TrimSuffix(line, []byte("\n")), '\n')
			plain.Write(whole)
			if line, err = Record(whole); err != nil {
				return err
			}
			out.Write(line)
			continue
		}
		opened, err := openRecord(key, line)
		if err != nil {
			return fmt.Errorf("rewrite %s: %w", path, err)
		}
		plain.Write(opened)
		if on {
			opened = line
		}
		out.Write(opened)
	}
	if bytes.Equal(out.Bytes(), raw) {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	return swap(path, func(tmp string, sum io.Writer) error {
		_, _ = sum.Write(plain.Bytes())
		return fsretry.Replace(tmp, out.Bytes(), info.Mode().Perm())
	}, openLog)
}
