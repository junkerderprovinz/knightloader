package update

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

var (
	testKey  = ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, ed25519.SeedSize))
	otherKey = ed25519.NewKeyFromSeed(bytes.Repeat([]byte{2}, ed25519.SeedSize))
)

func publicKey(key ed25519.PrivateKey) string {
	return base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
}

// signedAs replaces the signatures of the release's checksums.txt with ones
// made for tag.
func (r fakeRelease) signedAs(tag string, by ...ed25519.PrivateKey) fakeRelease {
	var b strings.Builder
	message := SignedMessage("owner/prog", strings.TrimPrefix(tag, "v"), r.files[ChecksumsFile])
	for _, key := range by {
		b.WriteString(base64.StdEncoding.EncodeToString(ed25519.Sign(key, message)) + "\n")
	}
	return r.with(SignatureFile, []byte(b.String()))
}

// with puts data into the release under name and leaves the rest as it is.
func (r fakeRelease) with(name string, data []byte) fakeRelease {
	r.files[name] = data
	return r
}

func (r fakeRelease) without(name string) fakeRelease {
	delete(r.files, name)
	return r
}

func TestFetchTakesOnlyASignedRelease(t *testing.T) {
	signed := func() fakeRelease { return release(t, "v1.4.0").withSums(keep) }
	older := release(t, "v1.3.5").withSums(keep)
	for _, c := range []struct {
		name string
		rel  fakeRelease
		keys []string
		ok   bool
	}{
		{name: "signed", rel: signed(), ok: true},
		{name: "signed with the second known key", rel: signed().signedAs("v1.4.0", otherKey), keys: []string{publicKey(testKey), publicKey(otherKey)}, ok: true},
		{name: "signed with two keys, the second one known", rel: signed().signedAs("v1.4.0", otherKey, testKey), ok: true},
		{name: "another line before the signature", rel: signed().with(SignatureFile, append([]byte("# a comment\r\n\n"), signed().files[SignatureFile]...)), ok: true},
		{name: "no signature", rel: signed().without(SignatureFile)},
		{name: "an empty signature", rel: signed().with(SignatureFile, nil)},
		{name: "signed with an unknown key", rel: signed().signedAs("v1.4.0", otherKey)},
		{name: "signed for another version", rel: signed().signedAs("v1.3.5", testKey)},
		{name: "everything from an older release", rel: fakeRelease{tag: "v1.4.0", files: older.files}},
		{name: "list changed after signing", rel: signed().with(ChecksumsFile, append(signed().files[ChecksumsFile], "00  extra\n"...))},
		{name: "no known key", rel: signed(), keys: []string{}},
		{name: "a known key that is none", rel: signed(), keys: []string{"", "c2hvcnQ="}},
	} {
		t.Run(c.name, func(t *testing.T) {
			u := newUpdater(t, serve(t, c.rel), "v1.3.0")
			if c.keys != nil {
				u.Keys = c.keys
			}
			downloading := false
			u.Progress = func(int64, int64) { downloading = true }
			rel, err := u.Check(t.Context())
			if err != nil || rel == nil {
				t.Fatalf("check: %+v, %v", rel, err)
			}
			_, err = u.Fetch(t.Context(), rel)
			if c.ok {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if !errors.Is(err, ErrSignature) || Code(err) != "unsigned" {
				t.Errorf("got %v with the code %q, want ErrSignature", err, Code(err))
			}
			if downloading {
				t.Error("downloaded the program of a release it refuses")
			}
			if got := dirEntries(t, filepath.Dir(u.Path)); len(got) != 1 {
				t.Errorf("left %v behind", got)
			}
		})
	}
}

func TestASignatureHoldsForItsRepositoryAlone(t *testing.T) {
	rel := release(t, "v1.4.0").withSums(keep)
	sums, sig := rel.files[ChecksumsFile], rel.files[SignatureFile]
	keys := []string{publicKey(testKey)}
	if err := VerifySignature(keys, "owner/prog", "1.4.0", sums, sig); err != nil {
		t.Error(err)
	}
	if err := VerifySignature(keys, "owner/other", "1.4.0", sums, sig); !errors.Is(err, ErrSignature) {
		t.Errorf("got %v for another repository, want ErrSignature", err)
	}
}

// The releases are signed by a program outside this repository.
func TestASignatureMadeElsewhereVerifies(t *testing.T) {
	const sig = "i22SaofH11uHjQJwcSFGiupe1EdHiCHJouTz4hlF7zm+RuntiLGnE6KF5Rw2/KPZ0PT0ywLDpJGtU+Y4inooDw=="
	sums := []byte(strings.Repeat("0", 64) + "  prog.zip\n")
	if err := VerifySignature([]string{publicKey(testKey)}, "owner/prog", "1.4.0", sums, []byte(sig)); err != nil {
		t.Error(err)
	}
}

func TestEveryReleaseKeyIsAPublicKey(t *testing.T) {
	if len(ReleaseKeys) == 0 {
		t.Error("the app knows no key and would refuse every release")
	}
	for _, key := range ReleaseKeys {
		if raw, err := base64.StdEncoding.DecodeString(key); err != nil || len(raw) != ed25519.PublicKeySize {
			t.Errorf("%q is not a public key: %v", key, err)
		}
	}
}
