package container

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// dlcKey and dlcIV are KnightLoader's own application key for the DLC
// service. They are set at build time from the KL_DLC_KEY and KL_DLC_IV
// secrets with -ldflags -X, and a build without them cannot open a DLC. See
// docs/decisions.md.
var (
	dlcKey string
	dlcIV  string
)

// dlcService turns a DLC's key block into the key that opens it, encrypted
// for the client named by destType.
var dlcService = "https://service.jdownloader.org/dlcrypt/service.php"

// dlcDestType is the client id the service issued to KnightLoader, spelled
// the way it was registered there.
const dlcDestType = "KIGHT"

// dlcTimeout bounds the one request a DLC costs. The service answers in well
// under a second; this only keeps an upload from hanging on a dead one.
const dlcTimeout = 20 * time.Second

// dlcRateLimited is the service's answer while it is refusing a client that
// opened too many DLCs in a short time.
const dlcRateLimited = "2YVhzRFdjR2dDQy9JL25aVXFjQ1RPZ"

var dlcRC = regexp.MustCompile(`(?s)<rc>(.*?)</rc>`)

// ErrNoDLCKey is the reason a build made without the key gives for a DLC.
var ErrNoDLCKey = errors.New("this build carries no DLC key, so it cannot open a DLC")

// CanOpenDLC reports whether this build can open a DLC itself.
func CanOpenDLC() bool {
	return len(dlcKey) == aes.BlockSize && len(dlcIV) == aes.BlockSize
}

// Open is Links with one difference: a DLC is opened here when this build
// carries the key. When it does not, or the service or its answer fails, the
// error is ErrCannotOpen wrapping the reason, as for an RSDF or CCF that
// will not decode.
func Open(ctx context.Context, name string, data []byte) ([]string, error) {
	links, err := Links(name, data)
	if !errors.Is(err, ErrCannotOpen) || Detect(name, data) != KindDLC {
		return links, err
	}
	links, err = OpenDLC(ctx, data)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCannotOpen, err)
	}
	return links, nil
}

// Contents is what a container opened into. A DLC records each link's file
// name and size, kept in Files, and may name its package.
type Contents struct {
	Links   []string
	Files   []DLCFile
	Package string
}

// Read opens a container the same way whichever way it arrived: a DLC this
// build carries the key for through the DLC service, keeping what it records
// of each file, and every other file as Open does, with Open's errors.
func Read(ctx context.Context, name string, data []byte) (Contents, error) {
	if Detect(name, data) != KindDLC || !CanOpenDLC() || ValidateDLC(data) != nil {
		links, err := Open(ctx, name, data)
		return Contents{Links: links}, err
	}
	dlc, err := OpenDLCContents(ctx, data)
	if err != nil {
		return Contents{}, fmt.Errorf("%w: %w", ErrCannotOpen, err)
	}
	c := Contents{Files: dlc.Files, Package: dlc.Package}
	for _, f := range dlc.Files {
		c.Links = append(c.Links, f.URL)
	}
	return c, nil
}

// OpenDLC returns the links in a DLC, at the cost of one request to the DLC
// service.
func OpenDLC(ctx context.Context, data []byte) ([]string, error) {
	contents, err := OpenDLCContents(ctx, data)
	if err != nil {
		return nil, err
	}
	links := make([]string, 0, len(contents.Files))
	for _, f := range contents.Files {
		if f.URL != "" {
			links = append(links, f.URL)
		}
	}
	return links, nil
}

// OpenDLCContents is OpenDLC with the file name and size each entry carries,
// and the package name. A DLC that opens but holds no link is the same error
// OpenDLC returns.
func OpenDLCContents(ctx context.Context, data []byte) (DLCContents, error) {
	if err := ValidateDLC(data); err != nil {
		return DLCContents{}, err
	}
	if !CanOpenDLC() {
		return DLCContents{}, ErrNoDLCKey
	}
	body := strings.NewReplacer("\r", "", "\n", "").Replace(strings.TrimSpace(string(data)))
	keyBlock, payload := body[len(body)-dlcKeyLen:], body[:len(body)-dlcKeyLen]
	rc, err := fetchDLCKey(ctx, keyBlock)
	if err != nil {
		return DLCContents{}, err
	}
	plain, err := decryptDLC(rc, payload)
	if err != nil {
		return DLCContents{}, err
	}
	contents, err := dlcContents(plain)
	if err != nil {
		return DLCContents{}, err
	}
	if len(contents.Files) == 0 {
		return DLCContents{}, errors.New("the DLC opens, but none of its entries is a link")
	}
	return contents, nil
}

// fetchDLCKey asks the service for the encrypted key of one DLC and returns
// the content of its <rc> element. There is no retry, since the service
// refuses a client that asks too often.
func fetchDLCKey(ctx context.Context, keyBlock string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, dlcTimeout)
	defer cancel()
	q := url.Values{"srcType": {"dlc"}, "destType": {dlcDestType}, "data": {keyBlock}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlcService+"?"+q.Encode(), nil)
	if err != nil {
		return "", err
	}
	host := req.URL.Host
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		// The bare cause: the URL carries the DLC's key block, which has no
		// place in a log.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return "", fmt.Errorf("the DLC service at %s did not answer: %w", host, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the DLC service at %s answered %s", host, resp.Status)
	}
	answer, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", fmt.Errorf("the DLC service at %s: %w", host, err)
	}
	m := dlcRC.FindSubmatch(answer)
	if m == nil || len(strings.TrimSpace(string(m[1]))) == 0 {
		return "", fmt.Errorf("the DLC service at %s sent no key for this file", host)
	}
	rc := strings.TrimSpace(string(m[1]))
	if rc == dlcRateLimited {
		return "", fmt.Errorf("the DLC service at %s is refusing for now, because too many DLCs were opened in a short time", host)
	}
	return rc, nil
}

// decryptDLC opens the payload with the key the service sent. That key comes
// encrypted with the application key, and once decrypted it is both the key
// and the IV of the payload, whose plaintext is the base64 of the DLC's XML.
func decryptDLC(rc, payload string) ([]byte, error) {
	sealed, err := decodeLoose(rc)
	if err != nil || len(sealed) < aes.BlockSize {
		return nil, errors.New("the key the DLC service sent is not one this build can read")
	}
	key := cbc([]byte(dlcKey), []byte(dlcIV), sealed[:aes.BlockSize])

	ct, err := decodeLoose(payload)
	if err != nil || len(ct) == 0 || len(ct)%aes.BlockSize != 0 {
		return nil, errors.New("the DLC's content is damaged")
	}
	xmlText, err := decodeLoose(string(cbc(key, key, ct)))
	if err != nil || !strings.Contains(string(xmlText), "<content") {
		return nil, errors.New("the key the DLC service sent does not open this DLC")
	}
	return xmlText, nil
}

// cbc decrypts whole AES blocks in CBC mode, leaving any padding in place:
// decodeLoose drops it with the rest of what is not base64.
func cbc(key, iv, data []byte) []byte {
	block, err := aes.NewCipher(key)
	if err != nil {
		// Both callers pass 16 bytes.
		panic(err)
	}
	out := make([]byte, len(data))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, data)
	return out
}

// decodeLoose decodes base64 leniently, skipping whatever is not in the
// alphabet. That covers line breaks, PKCS#7 and zero
// padding behind a decrypted payload, and a missing or partial "=" at the end.
func decodeLoose(s string) ([]byte, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '=' {
			break
		}
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '/' {
			b.WriteByte(c)
		}
	}
	clean := b.String()
	if len(clean)%4 == 1 {
		clean = clean[:len(clean)-1]
	}
	return base64.RawStdEncoding.DecodeString(clean)
}

// DLCFile is one link from a DLC, with the name and size the container
// recorded. Name is empty when the file did not carry one.
type DLCFile struct {
	URL  string
	Name string
	Size int64
}

// DLCContents is what a DLC opens into. Package is the container's own
// package name, empty when it did not name one.
type DLCContents struct {
	Package string
	Files   []DLCFile
}

// dlcXML is the part of a DLC's XML that holds links. Since 2008 every value
// is base64; the first DLCs wrote them as plain text.
type dlcXML struct {
	Packages []struct {
		Name  string `xml:"name,attr"`
		Files []struct {
			URLs     []string `xml:"url"`
			Filename string   `xml:"filename"`
			Size     string   `xml:"size"`
		} `xml:"file"`
	} `xml:"content>package"`
}

// dlcContents reads the links, names and sizes out of a decrypted DLC.
func dlcContents(plain []byte) (DLCContents, error) {
	s := strings.TrimSpace(string(plain))
	// The oldest DLCs are a bare <header> and <content> with no root.
	if i := strings.Index(s, "<dlc"); i >= 0 {
		s = s[i:]
		if j := strings.LastIndex(s, "</dlc>"); j >= 0 {
			s = s[:j+len("</dlc>")]
		}
	} else {
		s = "<dlc>" + s + "</dlc>"
	}
	var doc dlcXML
	if err := xml.Unmarshal([]byte(s), &doc); err != nil {
		return DLCContents{}, fmt.Errorf("the DLC opens, but its content is not readable: %w", err)
	}
	var out DLCContents
	for _, p := range doc.Packages {
		if out.Package == "" {
			if name := dlcPlain(p.Name); name != "" && name != "n.A." {
				out.Package = name
			}
		}
		for _, f := range p.Files {
			name := dlcPlain(f.Filename)
			var size int64
			if n, err := strconv.ParseInt(dlcPlain(f.Size), 10, 64); err == nil && n > 0 {
				size = n
			}
			for _, u := range f.URLs {
				for _, link := range dlcURL(u) {
					out.Files = append(out.Files, DLCFile{URL: link, Name: name, Size: size})
				}
			}
		}
	}
	return out, nil
}

// dlcPlain reads one base64 text value, such as a file name or a size. A
// value that is not base64 is returned as written. Decoding stops once the
// text is a name rather than another encoded blob.
func dlcPlain(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	for range 3 {
		raw, err := decodeLoose(v)
		if err != nil || len(raw) == 0 || !utf8.Valid(raw) {
			return v
		}
		next := strings.TrimSpace(string(raw))
		if next == "" || next == v || strings.ContainsAny(next, "\x00\r\n") {
			return v
		}
		if _, err := strconv.ParseInt(next, 10, 64); err == nil {
			return next
		}
		if strings.ContainsAny(next, " \t[](){}'\"") || strings.Contains(next, ".") {
			return next
		}
		v = next
	}
	return v
}

// dlcURL reads one <url>. It is base64 in every DLC since 2008, plain in the
// ones before, and some generators encoded it twice.
func dlcURL(v string) []string {
	v = strings.TrimSpace(v)
	for range 3 {
		if links := urlBodyLinks(v); len(links) > 0 {
			return links
		}
		raw, err := decodeLoose(v)
		if err != nil || len(raw) == 0 {
			return nil
		}
		v = strings.TrimSpace(string(raw))
	}
	return nil
}
