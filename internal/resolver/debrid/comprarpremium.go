package debrid

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/junkerderprovinz/knightloader/internal/httpx"
)

// ComprarPremium signs in to comprarpremium.com the way its website does and
// unlocks through the baixarpremium.net panel, following JDownloader's
// BaixarPremiumNet.java, which serves both sites. baixarpremium.net's own
// login asks for an image captcha every time, so only comprarpremium.com is
// offered.
type ComprarPremium struct {
	user string
	pass string
	site string
	api  string
	hc   *http.Client

	// mu makes parallel unlocks wait for one login instead of each sending
	// their own, and guards loggedIn.
	mu       loginLock
	loggedIn bool
}

func NewComprarPremium(user, pass string) *ComprarPremium {
	// The session lives in cookies, so the jar belongs to this account alone.
	jar, _ := cookiejar.New(nil)
	return &ComprarPremium{
		user: user,
		pass: pass,
		site: "https://comprarpremium.com",
		api:  "https://baixarpremium.net/api/index.php",
		hc:   httpx.New(httpx.Options{Class: httpx.ClassDebrid, Timeout: 60 * time.Second, Jar: jar}),
		mu:   newLoginLock(),
	}
}

func (*ComprarPremium) ID() string    { return "comprarpremium" }
func (*ComprarPremium) Label() string { return "ComprarPremium" }

// comprarpremiumKeyCookie is the cookie the login sets and the unlock takes
// as its key.
const comprarpremiumKeyCookie = "utmhb"

var errComprarPremiumLoggedOut = errors.New("comprarpremium: the session was refused")

// fetch sends one request and returns the body. Errors leave the URL out,
// since the unlock carries the session key in its query string.
func (c *ComprarPremium) fetch(ctx context.Context, method, target string, form url.Values, xhr bool) (string, error) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return "", fmt.Errorf("comprarpremium: %w", httpx.StripURL(err))
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if xhr {
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		req.Header.Set("Accept", "*/*")
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return "", fmt.Errorf("comprarpremium: %w", httpx.StripURL(err))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", fmt.Errorf("comprarpremium: %w", httpx.StripURL(err))
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("comprarpremium: the site answered %s", resp.Status)
	}
	return string(raw), nil
}

// key is the session key from the login's cookie, "" without one.
func (c *ComprarPremium) key() string {
	u, _ := url.Parse(c.site)
	for _, ck := range c.hc.Jar.Cookies(u) {
		if ck.Name == comprarpremiumKeyCookie {
			return ck.Value
		}
	}
	return ""
}

// loginLocked signs in through the form's own endpoint. c.mu must be held.
func (c *ComprarPremium) loginLocked(ctx context.Context) error {
	c.loggedIn = false
	if c.user == "" || c.pass == "" {
		return errors.New("comprarpremium: a login and a password are required")
	}
	page, err := c.fetch(ctx, http.MethodGet, c.site+"/logar/", nil, false)
	if err != nil {
		return err
	}
	if strings.Contains(page, "/captcha.php") {
		return errors.New("comprarpremium: the login asks for a captcha, which KnightLoader cannot answer")
	}
	answer, err := c.fetch(ctx, http.MethodPost, c.site+"/acoes/deslogado/logar.php",
		url.Values{"login": {c.user}, "senha": {c.pass}}, true)
	if err != nil {
		return err
	}
	answer = strings.TrimSpace(answer)
	if c.key() == "" || strings.Contains(answer, "senha inválida") {
		// An answer of 6 is a banned address.
		if answer == "6" {
			return errors.New("comprarpremium: the site has banned this IP address")
		}
		return errors.New("comprarpremium: the login or password was refused")
	}
	c.loggedIn = true
	return nil
}

func (c *ComprarPremium) ensure(ctx context.Context, force bool) error {
	if err := c.mu.lock(ctx); err != nil {
		return err
	}
	defer c.mu.unlock()
	if c.loggedIn && !force {
		return nil
	}
	return c.loginLocked(ctx)
}

// Authenticate logs in afresh. It is exported for the credential check, so an
// open session cannot vouch for a password that was changed since.
func (c *ComprarPremium) Authenticate(ctx context.Context) error {
	return c.ensure(ctx, true)
}

// page reads a page of the site in the session. A page that still offers the
// login link was served to a visitor, so the session is renewed once.
func (c *ComprarPremium) page(ctx context.Context, path string) (string, error) {
	for attempt := range 2 {
		if err := c.ensure(ctx, attempt > 0); err != nil {
			return "", err
		}
		body, err := c.fetch(ctx, http.MethodGet, c.site+path, nil, false)
		if err != nil {
			return "", err
		}
		if !strings.Contains(body, `href="/logar/"`) {
			return body, nil
		}
	}
	return "", errComprarPremiumLoggedOut
}

// comprarpremiumHosters is the hosters of the account's packages, as the
// active accounts page lists them.
var comprarpremiumHosters = regexp.MustCompile(`premium aos servidores <span style="[^"]+">(.*?)<`)

// comprarpremiumDomains maps the bare names the site gives its hosters, typos
// included, to a domain their links use. The other domains of each hoster
// follow through internal/hostalias. A name missing here is left out rather
// than given a guessed TLD.
var comprarpremiumDomains = map[string]string{
	"1ficher":      "1fichier.com",
	"1fichier":     "1fichier.com",
	"alfafile":     "alfafile.net",
	"cloudghost":   "cloudghost.net",
	"fileaxa":      "fileaxa.com",
	"fileboom":     "fileboom.me",
	"filecat":      "filecat.net",
	"filejoker":    "filejoker.net",
	"filesmonster": "filesmonster.com",
	"filespace":    "filespace.com",
	"filextras":    "filextras.com",
	"hitfile":      "hitfile.net",
	"hot4share":    "hot4share.com",
	"hotlink":      "hotlink.cc",
	"icerbox":      "icerbox.com",
	"isracloud":    "isra.cloud",
	"katfile":      "katfile.com",
	"kee2share":    "keep2share.cc",
	"keep2share":   "keep2share.cc",
	"mediafire":    "mediafire.com",
	"mega":         "mega.nz",
	"nitroflare":   "nitroflare.com",
	"novafile":     "novafile.com",
	"prefiles":     "prefiles.com",
	"rapidgator":   "rapidgator.net",
	"takefile":     "takefile.link",
	"tezfiles":     "tezfiles.com",
	"turbobit":     "turbobit.net",
	"uploadcloud":  "uploadcloud.pro",
}

// Hosts reads the hosters of the account's packages. An account without a
// package can use none.
func (c *ComprarPremium) Hosts(ctx context.Context) (map[string]bool, error) {
	body, err := c.page(ctx, "/contas-ativas/")
	if err != nil {
		return nil, err
	}
	m := comprarpremiumHosters.FindStringSubmatch(body)
	if m == nil {
		if strings.Contains(body, "não possui nenhum pacote") {
			return nil, errors.New("comprarpremium: the account has no premium package, so no hoster can be used")
		}
		return nil, errors.New("comprarpremium: the active accounts page names no hosters")
	}
	set := map[string]bool{}
	for _, name := range strings.Split(html.UnescapeString(m[1]), ",") {
		name = NormalizeHost(strings.ToLower(name))
		if d, ok := comprarpremiumDomains[name]; ok {
			set[d] = true
		} else if strings.Contains(name, ".") {
			set[name] = true
		}
	}
	if len(set) == 0 {
		return nil, errors.New("comprarpremium: the packages name no hoster this build knows")
	}
	return set, nil
}

// Unlock asks the panel for the link, which it wants as hex. The answer is
// the download URL as plain text, or a word for what went wrong.
func (c *ComprarPremium) Unlock(ctx context.Context, link string) (Direct, error) {
	for attempt := range 2 {
		if err := c.ensure(ctx, attempt > 0); err != nil {
			return Direct{}, err
		}
		q := url.Values{"link": {hex.EncodeToString([]byte(link))}, "keypass": {c.key()}, "cp": {"1"}}
		answer, err := c.fetch(ctx, http.MethodGet, c.api+"?"+q.Encode(), nil, false)
		if err != nil {
			return Direct{}, err
		}
		answer = strings.TrimSpace(answer)
		switch {
		case strings.HasPrefix(answer, "http"):
			return Direct{URL: answer}, nil
		case answer == "Arquivo-nao-encontrado":
			return Direct{}, errors.New("comprarpremium: the file was not found, so the link is probably dead")
		case answer != "autenticacao":
			return Direct{}, errors.New("comprarpremium: no direct link returned")
		}
	}
	return Direct{}, errComprarPremiumLoggedOut
}

// Account reads the link generator, which only an account with a package
// gets. Each package runs out on its own date, so the account has no single
// expiry.
func (c *ComprarPremium) Account(ctx context.Context) (AccountInfo, error) {
	body, err := c.page(ctx, "/gerador/")
	if err != nil {
		return AccountInfo{}, err
	}
	if strings.Contains(body, `id="BaixarLinkstxt"`) {
		return AccountInfo{Tier: "premium"}, nil
	}
	return AccountInfo{Tier: "free"}, nil
}
