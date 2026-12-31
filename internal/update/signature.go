package update

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"slices"
)

// ReleaseKeys are the public keys a release may be signed with, in base64. One
// signature that fits any of them is enough. A new key goes in beside the old
// one, and releases carry both signatures until the versions that know only
// the old key are gone.
var ReleaseKeys = []string{"HnhU33xmLBvG+M0xMWC4WKw2vJ3Eske5ocbj/hZ8VE8="}

// SignatureFile is the release file with the signatures of ChecksumsFile, one
// per line in base64. Any other line is skipped.
const SignatureFile = ChecksumsFile + ".sig"

// ErrSignature is in every refusal of a release that no known key signed.
var ErrSignature error = &Error{Code: "unsigned", Msg: "no valid signature"}

// SignedMessage is what a signature covers. The version is part of it, so the
// signed list of one release is worth nothing under the tag of another.
func SignedMessage(repo, version string, sums []byte) []byte {
	return append([]byte("release checksums v1\n"+repo+"\n"+version+"\n"), sums...)
}

// VerifySignature checks sig, the content of SignatureFile, against sums, the
// content of ChecksumsFile, for one version of repo.
func VerifySignature(keys []string, repo, version string, sums, sig []byte) error {
	message := SignedMessage(repo, version, sums)
	for line := range bytes.Lines(sig) {
		signature, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(line)))
		if err != nil {
			continue
		}
		if slices.ContainsFunc(keys, func(key string) bool {
			public, err := base64.StdEncoding.DecodeString(key)
			return err == nil && len(public) == ed25519.PublicKeySize && ed25519.Verify(public, message, signature)
		}) {
			return nil
		}
	}
	return fmt.Errorf("%s of release %s: %w", ChecksumsFile, version, ErrSignature)
}
