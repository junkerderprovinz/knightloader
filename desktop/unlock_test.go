package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/junkerderprovinz/knightloader/internal/lockbox"
)

func TestAStartTakesOnlyTheHandoverOfItsOwnFolder(t *testing.T) {
	box := openFolder(t, t.TempDir(), &memCredentials{})
	other := openFolder(t, t.TempDir(), &memCredentials{})
	text := func(b *lockbox.Box) string {
		raw, err := json.Marshal(handover{Key: b.Key().ID(), Secret: "open sesame"})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw) + "\n"
	}
	if h, err := readHandover(strings.NewReader(text(box)), box); err != nil || h.Secret != "open sesame" {
		t.Fatalf("the handover was refused: %v", err)
	}
	for _, in := range []string{text(other), "", "{"} {
		if _, err := readHandover(strings.NewReader(in), box); err == nil {
			t.Errorf("a start took %q", in)
		}
	}
}
