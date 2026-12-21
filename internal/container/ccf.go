package container

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"math/bits"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/linkscan"
)

// ccfKey is one AES-256 key of the CCF format and its CBC IV, both in hex.
type ccfKey struct{ key, iv string }

// ccf07Keys are the keys of CCF 0.7 to 1.0, each file encrypted once with one
// of them.
var ccf07Keys = []ccfKey{
	{"026900E977C6402442B661329CFE62D6ED21BDEB0CD6321318A8EDC7BC5A6C86", "8CE1173EBAD76E08584B94573926231E"},
	{"171BF8E34C3D0C0C2693FDD2B080423A5B98F4D028A0AF4D82A385D837A8F95F", "9FE95FFF7CA4FC0FCEF25E4F7444AE67"},
	{"5F679C00548737E120E6518A981BD0BA11AF5C719E97502983AD6AA38ED721C3", "E3D153AD609EF7358D66684180C7331A"},
}

// ccf5Keys are the keys of CCF 5.0, which encrypts three times: with the
// first, the second and the first again.
var ccf5Keys = [2]ccfKey{
	{"64e9e143ce4634da5cd99b0cbfa3002a9a3765e10cb19cff906db6a68f95b398", "e0feabe3f4b13e6f05f4a5a35b7fbdc8"},
	{"ffc9122b34fae1043087dca5faaaab109414049a6ad2f9f161c7576be464e48a", "b506b639984c9285adfac5b42bae6f47"},
}

// ccf3Header is the magic, a little-endian seed and the length of the last
// block that open a CCF 3.0 file.
const ccf3Header = 11

var ccf3Magic = []byte("CCF3.0")

// ccfURL finds the link elements of the CryptLoad document every CCF holds.
// A pattern rather than encoding/xml, which refuses the control characters
// some writers leave inside a link.
var ccfURL = regexp.MustCompile(`(?is)<Url>(.*?)</Url>`)

// DecodeCCF returns the links in a CCF of any version. A file that opens and
// holds no link is ErrEmpty.
func DecodeCCF(data []byte) ([]string, error) {
	doc, ok := openCCF(data)
	if !ok {
		return nil, errors.New("CCF: none of the format's keys opens this file")
	}
	var links []string
	for _, m := range ccfURL.FindAllStringSubmatch(doc, -1) {
		for _, l := range urlBodyLinks(html.UnescapeString(m[1])) {
			if !slices.Contains(links, l) {
				links = append(links, l)
			}
		}
	}
	if len(links) == 0 {
		return nil, ErrEmpty
	}
	return links, nil
}

// openCCF decrypts data with whichever version's scheme turns it into a
// CryptLoad document.
func openCCF(data []byte) (string, bool) {
	if bytes.HasPrefix(data, ccf3Magic) {
		return cryptLoad(decryptCCF3(data))
	}
	if len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return "", false
	}
	for _, k := range ccf07Keys {
		if doc, ok := cryptLoad(cbcDecrypt(k, data)); ok {
			return doc, true
		}
	}
	return cryptLoad(cbcDecrypt(ccf5Keys[0], cbcDecrypt(ccf5Keys[1], cbcDecrypt(ccf5Keys[0], data))))
}

// cryptLoad reports whether plain is a CryptLoad document, without the zero
// padding of its last block.
func cryptLoad(plain []byte) (string, bool) {
	doc := string(bytes.TrimRight(plain, "\x00"))
	return doc, strings.Contains(strings.ToLower(doc), "<cryptload")
}

func cbcDecrypt(k ccfKey, data []byte) []byte {
	key, _ := hex.DecodeString(k.key)
	iv, _ := hex.DecodeString(k.iv)
	block, err := aes.NewCipher(key)
	if err != nil {
		// Every key above is 32 bytes.
		panic(err)
	}
	out := make([]byte, len(data))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, data)
	return out
}

// decryptCCF3 undoes CryptLoad's 3.0 scrambling. Each 64-byte block is masked
// byte by byte with one key sequence, transposing the block between steps,
// and each of its eight rows bit by bit with a second one. Both sequences run
// on from the seed through the whole file. A file too short to hold a block
// gives nothing.
func decryptCCF3(data []byte) []byte {
	if len(data) <= ccf3Header || (len(data)-ccf3Header)%64 != 0 {
		return nil
	}
	key := binary.LittleEndian.Uint32(data[6:10])
	last := int(data[10])
	if last < 1 || last > 64 {
		return nil
	}
	body := data[ccf3Header:]
	out := make([]byte, 0, len(body))
	for off := 0; off < len(body); off += 64 {
		var byteMask, bitMask [64]uint32
		for i := range byteMask {
			if key&1 != 0 {
				key = bits.RotateLeft32(key, -int((key&0xff)%12))
			} else {
				key = bits.RotateLeft32(key, int((key&0xff)%9))
			}
			byteMask[i] = key
		}
		for i := range bitMask {
			bitMask[i] = key
			if key&1 != 0 {
				key = bits.RotateLeft32(key, -int(key&12))
			} else {
				key = bits.RotateLeft32(key, int(key&9))
			}
		}

		var b [64]byte
		copy(b[:], body[off:off+64])
		for i := range b {
			b[i] ^= byte(byteMask[i])
			b = byteBox(b)
		}
		for row := range 8 {
			var r [8]byte
			copy(r[:], b[row*8:])
			for m := range r {
				r[m] ^= byte(bitMask[row*8+m])
				r = bitBox(r)
			}
			copy(b[row*8:], r[:])
		}
		out = append(out, b[:]...)
	}
	return out[:len(out)-64+last]
}

// byteBox transposes 64 bytes read as an 8x8 matrix. It is its own inverse.
func byteBox(b [64]byte) [64]byte {
	var t [64]byte
	for r := range 8 {
		for c := range 8 {
			t[c*8+r] = b[r*8+c]
		}
	}
	return t
}

// bitBox transposes 8 bytes read as an 8x8 matrix of bits. It is its own
// inverse.
func bitBox(b [8]byte) [8]byte {
	var t [8]byte
	for r := range 8 {
		for c := range 8 {
			t[c] |= (b[r] >> c & 1) << r
		}
	}
	return t
}

// urlBodyLinks reads the text of one link element: one link a line, each
// kept only when it is an address with a scheme the link scanner takes. The
// blanks and control characters some writers leave in a link are escaped, so
// what is kept parses as an address.
func urlBodyLinks(body string) []string {
	var out []string
	for _, line := range strings.FieldsFunc(body, func(r rune) bool { return r == '\n' || r == '\r' }) {
		line = escapeRaw(strings.TrimSpace(line))
		if !linkscan.StartsWithScheme(line) {
			continue
		}
		if _, err := url.Parse(line); err != nil {
			continue
		}
		out = append(out, line)
	}
	return out
}

// escapeRaw percent-encodes the spaces and control characters in s.
func escapeRaw(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if c := s[i]; c <= ' ' || c == 0x7f {
			fmt.Fprintf(&b, "%%%02X", c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}
