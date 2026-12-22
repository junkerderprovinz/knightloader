package container

import (
	"bytes"
	"crypto/aes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// rsdfKey is the AES-192 key the RSDF format fixes for every file.
var rsdfKey = []byte{
	0x8c, 0x35, 0x19, 0x2d, 0x96, 0x4d, 0xc3, 0x18, 0x2c, 0x6f, 0x84, 0xf3,
	0x25, 0x22, 0x39, 0xeb, 0x4a, 0x32, 0x0d, 0x25, 0x00, 0x00, 0x00, 0x00,
}

// rsdfIV is the format's fixed starting register for the cipher.
var rsdfIV = []byte{
	0xa3, 0xd5, 0xa3, 0x3c, 0xb9, 0x5a, 0xc1, 0xf5,
	0xcb, 0xdb, 0x1a, 0xd2, 0x5c, 0xb0, 0xa7, 0xaa,
}

// DecodeRSDF returns the links in an RSDF: a hex dump of base64 lines, one
// link per line, encrypted in AES CFB-8 as one stream from the first line to
// the last.
func DecodeRSDF(data []byte) ([]string, error) {
	raw, err := hex.DecodeString(strings.Join(strings.Fields(string(data)), ""))
	if err != nil {
		return nil, fmt.Errorf("RSDF: not hex: %w", err)
	}
	block, err := aes.NewCipher(rsdfKey)
	if err != nil {
		return nil, err
	}
	reg := bytes.Clone(rsdfIV)
	out := make([]byte, aes.BlockSize)
	var links []string
	for _, line := range strings.Fields(string(raw)) {
		ct, err := base64.StdEncoding.DecodeString(line)
		if err != nil {
			return nil, fmt.Errorf("RSDF: a line is not base64: %w", err)
		}
		plain := make([]byte, len(ct))
		for i, c := range ct {
			block.Encrypt(out, reg)
			plain[i] = c ^ out[0]
			copy(reg, reg[1:])
			reg[len(reg)-1] = c
		}
		// Files written from a CCF mark each link with where it came from.
		text := strings.TrimPrefix(strings.TrimSpace(string(plain)), "CCF: ")
		links = append(links, urlBodyLinks(text)...)
	}
	if len(links) == 0 {
		return nil, errors.New("RSDF: no line decodes to a link")
	}
	return links, nil
}
