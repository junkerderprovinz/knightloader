package appkey

import (
	"bufio"
	"bytes"
	"errors"
	"io"

	"filippo.io/age"
)

// streamPrefix starts a sealed stream and keeps it apart from a backup locked
// with a password, which is an age file too.
const streamPrefix = "kl-sealed-file:v1\n"

// StreamPrefixLen is how much of a file IsSealedStream has to see.
const StreamPrefixLen = len(streamPrefix)

const (
	streamPurpose = "file"
	streamStanza  = "knightloader"
)

// IsSealedStream reports whether head starts as what SealTo writes.
func IsSealedStream(head []byte) bool { return bytes.HasPrefix(head, []byte(streamPrefix)) }

// SealTo returns a writer that seals everything written to it into w, in
// pieces, so a large file never lies in memory. The stream is complete once
// the writer is closed, which leaves w open.
func (k *Key) SealTo(w io.Writer) (io.WriteCloser, error) {
	if _, err := io.WriteString(w, streamPrefix); err != nil {
		return nil, err
	}
	return age.Encrypt(w, streamKey{k})
}

// OpenFrom reads what SealTo wrote to r. It answers ErrMissing without a key
// and ErrWrongKey for another one. A stream damaged further on fails while it
// is read.
func (k *Key) OpenFrom(r io.Reader) (io.Reader, error) {
	if k == nil {
		return nil, ErrMissing
	}
	br := bufio.NewReader(r)
	if head, _ := br.Peek(StreamPrefixLen); !IsSealedStream(head) {
		return nil, ErrWrongKey
	}
	_, _ = br.Discard(StreamPrefixLen)
	plain, err := age.Decrypt(br, streamKey{k})
	var none *age.NoIdentityMatchError
	if errors.As(err, &none) {
		return nil, k.report(ErrWrongKey)
	}
	return plain, err
}

// streamKey seals the key age makes for each stream with the app key.
type streamKey struct{ key *Key }

func (s streamKey) Wrap(fileKey []byte) ([]*age.Stanza, error) {
	body, err := s.key.Seal(streamPurpose, fileKey)
	if err != nil {
		return nil, err
	}
	return []*age.Stanza{{Type: streamStanza, Body: body}}, nil
}

func (s streamKey) Unwrap(stanzas []*age.Stanza) ([]byte, error) {
	for _, st := range stanzas {
		if st.Type != streamStanza {
			continue
		}
		if fileKey, err := s.key.OpenForeign(streamPurpose, st.Body); err == nil {
			return fileKey, nil
		}
	}
	return nil, age.ErrIncorrectIdentity
}
