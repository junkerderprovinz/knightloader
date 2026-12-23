package appkey

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

func testKey(b byte) *Key { return New(bytes.Repeat([]byte{b}, keyLen)) }

func sealStream(t *testing.T, k *Key, plain []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	w, err := k.SealTo(&out)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(plain); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestAStreamOpensWithItsKeyAlone(t *testing.T) {
	for _, plain := range [][]byte{nil, []byte("holiday.mkv"), bytes.Repeat([]byte("holiday.mkv "), 200_000)} {
		sealed := sealStream(t, testKey(1), plain)
		if !IsSealedStream(sealed) || !IsSealedStream(sealed[:StreamPrefixLen]) {
			t.Fatal("the sealed stream is not recognised")
		}
		if bytes.Contains(sealed, []byte("holiday")) {
			t.Fatal("the sealed stream names the file")
		}
		r, err := testKey(1).OpenFrom(bytes.NewReader(sealed))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := io.ReadAll(r); err != nil || !bytes.Equal(got, plain) {
			t.Fatalf("%d bytes came back as %d, %v", len(plain), len(got), err)
		}
		if _, err := testKey(2).OpenFrom(bytes.NewReader(sealed)); !errors.Is(err, ErrWrongKey) {
			t.Errorf("another key = %v, want ErrWrongKey", err)
		}
		if _, err := (*Key)(nil).OpenFrom(bytes.NewReader(sealed)); !errors.Is(err, ErrMissing) {
			t.Errorf("no key = %v, want ErrMissing", err)
		}
	}
}

func TestACutOffStreamIsAnError(t *testing.T) {
	sealed := sealStream(t, testKey(1), bytes.Repeat([]byte("x"), 200_000))
	r, err := testKey(1).OpenFrom(bytes.NewReader(sealed[:len(sealed)-10]))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(r); err == nil {
		t.Error("the cut-off stream read as whole")
	}
}
