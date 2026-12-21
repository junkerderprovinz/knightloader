package kvs

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Some sites keep their videos on ok.ru and play them through a relay of their
// own, /get_stream/, which answers only once a browser's player has fetched the
// video host's links and handed them over. The page holds what the player needs
// for that in a call to generate_mp4: a session key for ok.ru's API, sealed
// with a key written beside it, and the ids of the videos. The client opens the
// session key as the player does and asks the API itself.

// defaultVideoAPI is ok.ru's API.
const defaultVideoAPI = "https://api.ok.ru/fb.do"

// videoAPIKey is the application key the sites' player asks the API with.
const videoAPIKey = "CBAFJIICABABABABA"

// maxRounds caps the key derivation rounds a page may ask for. The sites ask
// for 999.
const maxRounds = 100000

// hostQualities are the API's names of the qualities and their heights.
var hostQualities = map[string]int{
	"url_mobile": 144, "url_tiny": 240, "url_low": 360, "url_medium": 480,
	"url_high": 720, "url_fullhd": 1080, "url_quadhd": 1440, "url_ultrahd": 2160,
}

var relayPattern = regexp.MustCompile(`generate_mp4\(\s*'([^']+)'\s*,\s*'([^']+)'\s*,\s*'([^']+)'`)

// relay is a page's call to generate_mp4.
type relay struct {
	sealed, key string
	// videos are the ids of the videos on ok.ru, separated by commas.
	videos string
}

// relayCall is the page's call to generate_mp4, nil for a page without one.
func relayCall(body string) *relay {
	m := relayPattern.FindStringSubmatch(body)
	if m == nil {
		return nil
	}
	return &relay{sealed: m[1], key: m[2], videos: m[3]}
}

// session opens the sealed session key: AES-CBC under a key derived from the
// page's key with PBKDF2 and SHA-512.
func (r *relay) session() (string, error) {
	raw, err := base64.StdEncoding.DecodeString(r.sealed)
	if err != nil {
		return "", err
	}
	var sealed struct {
		Ciphertext string `json:"ciphertext"`
		IV         string `json:"iv"`
		Salt       string `json:"salt"`
		Iterations int    `json:"iterations"`
	}
	if err := json.Unmarshal(raw, &sealed); err != nil {
		return "", err
	}
	if sealed.Iterations < 1 || sealed.Iterations > maxRounds {
		return "", fmt.Errorf("the session key asks for %d rounds", sealed.Iterations)
	}
	salt, err1 := hex.DecodeString(sealed.Salt)
	iv, err2 := hex.DecodeString(sealed.IV)
	text, err3 := base64.StdEncoding.DecodeString(sealed.Ciphertext)
	if err := errors.Join(err1, err2, err3); err != nil {
		return "", err
	}
	if len(iv) != aes.BlockSize || len(text) == 0 || len(text)%aes.BlockSize != 0 {
		return "", errors.New("the session key is cut short")
	}
	key, err := pbkdf2.Key(sha512.New, r.key, salt, sealed.Iterations, 32)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(text, text)
	pad := int(text[len(text)-1])
	if pad < 1 || pad > aes.BlockSize {
		return "", errors.New("the session key did not open with the page's key")
	}
	return string(text[:len(text)-pad]), nil
}

// relayedStreams asks the video host's API at api for the qualities of the
// videos r names. Every video the page names counts, as a site may keep
// some qualities under one id and the rest under another.
func (v *visit) relayedStreams(ctx context.Context, api string, r *relay) ([]stream, error) {
	session, err := r.session()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", v.site.Name(), err)
	}
	names := slices.Sorted(maps.Keys(hostQualities))
	fields := make([]string, len(names))
	for i, n := range names {
		fields[i] = "video." + n
	}
	q := url.Values{
		"application_key": {videoAPIKey},
		"fields":          {strings.Join(fields, ",")},
		"method":          {"video.get"},
		"session_key":     {session},
		"vids":            {r.videos},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := v.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var answer struct {
		Videos   []map[string]string `json:"videos"`
		ErrorMsg string              `json:"error_msg"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxPage)).Decode(&answer); err != nil {
		return nil, fmt.Errorf("%s: the video host answered %d: %w", v.site.Name(), resp.StatusCode, err)
	}
	if answer.ErrorMsg != "" {
		return nil, fmt.Errorf("%s: the video host refused the video: %s", v.site.Name(), answer.ErrorMsg)
	}
	var vid video
	for _, entry := range answer.Videos {
		for name, link := range entry {
			h, ok := hostQualities[name]
			if ok && strings.HasPrefix(link, "https://") && !slices.ContainsFunc(vid.streams, func(s stream) bool { return s.url == link }) {
				vid.streams = append(vid.streams, stream{url: link, height: h})
			}
		}
	}
	vid.best()
	return vid.streams, nil
}
