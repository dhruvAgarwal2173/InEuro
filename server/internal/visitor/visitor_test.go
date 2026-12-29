package visitor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const secret = "0123456789abcdef0123456789abcdef"

// through sends a request through the proxy middleware and returns what the API then believes.
func through(p Proxy, path, socket string, headers map[string]string) (c Client, status int) {
	h := p.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { c = ClientOf(r) }))
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.RemoteAddr = socket
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return c, rec.Code
}

func TestTheAddressComesFromAHeaderOnlyWhenTheProxyIsTrusted(t *testing.T) {
	forged := map[string]string{"CF-Connecting-IP": "1.2.3.4", "X-Forwarded-For": "1.2.3.4", "X-Client-IP": "1.2.3.4", "X-Geo-Country": "IN", "X-Forwarded-Prefix": "/evil"}

	// a local run: no proxy is trusted, so headers anyone can type are ignored
	c, code := through(Proxy{}, "/v1/plan", "203.0.113.7:5000", forged)
	if code != 200 || c.Addr.String() != "203.0.113.7" || c.Proxied || c.Geo.Country != "" || c.Prefix != "" {
		t.Errorf("no proxy: %+v (%d)", c, code)
	}

	// behind Cloudflare, no shared secret: Cloudflare's own header is believed, our Worker's are not
	c, _ = through(Proxy{Mode: "cloudflare"}, "/v1/plan", "172.16.0.1:5000", map[string]string{"CF-Connecting-IP": "198.51.100.9", "CF-IPCountry": "in", "X-Client-IP": "1.2.3.4", "X-Geo-City": "Pune", "X-Forwarded-Prefix": "/evil"})
	if c.Addr.String() != "198.51.100.9" || !c.Proxied || c.Geo.Country != "IN" || c.Geo.City != "" || c.Prefix != "" {
		t.Errorf("cloudflare without a secret: %+v", c)
	}

	// with the secret: a request without it is refused, whatever it claims
	p := Proxy{Mode: "cloudflare", Secret: secret}
	if _, code = through(p, "/v1/plan", "172.16.0.1:5000", forged); code != http.StatusForbidden {
		t.Errorf("no secret: status %d, want 403", code)
	}
	forged[SecretHeader] = "wrong-secret-wrong-secret-wrong"
	if _, code = through(p, "/v1/intake", "172.16.0.1:5000", forged); code != http.StatusForbidden {
		t.Errorf("wrong secret: status %d, want 403", code)
	}
	// ...and the Worker's request is believed
	c, code = through(p, "/v1/plan", "172.16.0.1:5000", map[string]string{
		SecretHeader: secret, "CF-Connecting-IP": "2a06:98c0:3600::103", "X-Client-IP": "2405:201:abcd:1234:99:88:77:66",
		"X-Geo-Country": "IN", "X-Geo-Region": "Maharashtra", "X-Geo-City": "Pune%20City", "X-Geo-ASN": "55836", "X-Geo-Network": "Reliance%20Jio",
		"X-Forwarded-Prefix": "/sarvam/ineuro", "X-Forwarded-Proto": "https",
	})
	if code != 200 || c.Addr.String() != "2405:201:abcd:1234:99:88:77:66" || !c.Secure || c.Prefix != "/sarvam/ineuro" ||
		c.Geo != (Geo{Country: "IN", Region: "Maharashtra", City: "Pune City", ASN: 55836, Network: "Reliance Jio"}) {
		t.Errorf("the Worker's request: %+v (%d)", c, code)
	}
	if c.Key() != "2405:201:abcd:1234::/64" {
		t.Errorf("an IPv6 visitor counts as their /64 network: %s", c.Key())
	}

	// a health check from the host itself needs no secret, and is not believed about anything
	for _, path := range []string{"/healthz", "/livez"} {
		c, code = through(p, path, "10.0.0.5:5000", map[string]string{"X-Client-IP": "1.2.3.4"})
		if code != 200 || c.Proxied || c.Addr.String() != "10.0.0.5" {
			t.Errorf("health check %s: %+v (%d)", path, c, code)
		}
	}

	// a plain reverse proxy: the entry it added is the last one; earlier ones are the caller's own claim
	c, _ = through(Proxy{Mode: "xff"}, "/v1/plan", "10.0.0.1:5000", map[string]string{"X-Forwarded-For": "1.2.3.4, 198.51.100.9"})
	if c.Addr.String() != "198.51.100.9" {
		t.Errorf("xff: %s", c.Addr)
	}
	// a header that is not an address falls back to the socket
	c, _ = through(Proxy{Mode: "cloudflare"}, "/v1/plan", "172.16.0.1:5000", map[string]string{"CF-Connecting-IP": "not an address"})
	if c.Addr.String() != "172.16.0.1" {
		t.Errorf("bad header: %s", c.Addr)
	}
}

func TestAdminAnswersOnlyADirectCallWhenBehindAProxy(t *testing.T) {
	p := Proxy{Mode: "cloudflare", Secret: secret}
	// straight to the API's port (the laptop, or `fly proxy`): the admin token decides
	if _, code := through(p, "/admin/settings", "127.0.0.1:5000", nil); code != 200 {
		t.Errorf("direct call: %d", code)
	}
	// anything that came through Cloudflare, the tunnel, Fly's edge or our Worker is turned away
	for _, h := range []map[string]string{
		{"CF-Connecting-IP": "198.51.100.9"}, {"X-Forwarded-For": "198.51.100.9"}, {"CF-Ray": "8f1c2d3e4f5a6b7c-BOM"},
		{"Fly-Client-IP": "198.51.100.9"}, {SecretHeader: secret, "X-Client-IP": "198.51.100.9"},
	} {
		if _, code := through(p, "/admin/visitors/export", "127.0.0.1:5000", h); code != http.StatusNotFound {
			t.Errorf("admin through a proxy with %v: status %d, want 404", h, code)
		}
	}
	// with no proxy configured (a local run) nothing changes
	if _, code := through(Proxy{}, "/admin/settings", "127.0.0.1:5000", map[string]string{"X-Forwarded-For": "1.2.3.4"}); code != 200 {
		t.Errorf("local run: %d", code)
	}
}

func TestProxySettingsAreChecked(t *testing.T) {
	for _, c := range []struct {
		mode, secret string
		good         bool
	}{{"", "", true}, {"Cloudflare", secret, true}, {"xff", secret, true}, {"off", "", true},
		{"nginx", "", false}, {"cloudflare", "short", false}, {"", secret, false},
		// behind a proxy the secret is required, and must not be one anybody would guess
		{"cloudflare", "", false}, {"xff", "", false}, {"cloudflare", strings.Repeat("a", 40), false}, {"cloudflare", strings.Repeat("abc123", 8), false}} {
		t.Setenv("TRUST_PROXY", c.mode)
		t.Setenv("PROXY_SECRET", c.secret)
		if _, err := ProxyFromEnv(); (err == nil) != c.good {
			t.Errorf("TRUST_PROXY=%q PROXY_SECRET=%d chars: %v", c.mode, len(c.secret), err)
		}
	}
}

func TestAHostedAPIDoesNotStartWithASecretMissingOrShared(t *testing.T) {
	const cookieKey, admin = "fedcba9876543210fedcba9876543210", "0a1b2c3d4e5f60718293a4b5c6d7e8f9"
	hosted := Proxy{Mode: "cloudflare", Secret: secret}
	if err := hosted.Hosted(cookieKey, admin); err != nil {
		t.Errorf("a complete set of secrets was refused: %v", err)
	}
	for name, c := range map[string][2]string{
		"no cookie key":                      {"", admin},
		"cookie key equal to the proxy's":    {secret, admin},
		"the development admin token":        {cookieKey, "dev-admin-token"},
		"an admin token of one letter, long": {cookieKey, strings.Repeat("x", 40)},
	} {
		if err := hosted.Hosted(c[0], c[1]); err == nil {
			t.Errorf("%s: the API would have started", name)
		}
	}
	// a local run is not asked for any of it
	if err := (Proxy{}).Hosted("", "dev-admin-token"); err != nil {
		t.Errorf("local run: %v", err)
	}
	if _, _, err := NewSigner(strings.Repeat("ab", 20)); err == nil {
		t.Error("a cookie key of two letters repeated was accepted")
	}
}

func TestAddressKey(t *testing.T) {
	for in, want := range map[string]string{
		"203.0.113.7:1": "203.0.113.7", "[::ffff:203.0.113.7]:1": "203.0.113.7", "[2405:201:abcd:1234:1:2:3:4]:1": "2405:201:abcd:1234::/64",
		"[::1]:1": "::/64", "garbage": "unknown",
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = in
		if got := ClientOf(req).Key(); got != want {
			t.Errorf("%s counts as %s, want %s", in, got, want)
		}
	}
}

func TestACookieThatWasTamperedWithIsRejected(t *testing.T) {
	s, madeUp, err := NewSigner(secret)
	if err != nil || madeUp {
		t.Fatal(err, madeUp)
	}
	id, value, _ := s.New()
	if got, ok := s.Verify(value); !ok || got != id || !ValidID(id) {
		t.Fatalf("our own cookie was not accepted: %q %v", got, ok)
	}
	other, _, _ := s.New()
	parts := strings.Split(value, ".")
	for name, bad := range map[string]string{
		"another id with this signature": "v1." + other + "." + parts[2],
		"no signature":                   "v1." + id,
		"empty signature":                "v1." + id + ".",
		"a changed signature":            value[:len(value)-1] + map[bool]string{true: "A", false: "B"}[value[len(value)-1] != 'A'],
		"a made-up id":                   "v1.AAAAAAAAAAAAAAAAAAAAAA.AAAAAAAAAAAAAAAAAAAAAA",
		"the id alone":                   id,
		"another version":                "v2." + id + "." + parts[2],
		"empty":                          "",
	} {
		if got, ok := s.Verify(bad); ok {
			t.Errorf("%s was accepted as %q", name, got)
		}
	}
	// a cookie signed under another secret (or by an API started without one) is not ours
	s2, _, _ := NewSigner("another-secret-another-secret-00")
	if _, ok := s2.Verify(value); ok {
		t.Error("a cookie signed with another secret was accepted")
	}
	s3, madeUp, _ := NewSigner("")
	if _, ok := s3.Verify(value); ok || !madeUp {
		t.Error("an API without VISITOR_SECRET makes its own key for the run")
	}
	if _, _, err := NewSigner("short"); err == nil {
		t.Error("a short secret was accepted")
	}
}

func TestTheCookieIsHttpOnlyLaxAndLimitedToTheSite(t *testing.T) {
	signer, _, _ := NewSigner(secret)
	s := &Service{Signer: signer}
	p := Proxy{Mode: "cloudflare", Secret: secret}
	var first string
	var again string
	h := p.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { again = s.Identify(w, r, true) }))
	req := httptest.NewRequest(http.MethodPost, "/v1/intake", nil)
	req.Header.Set(SecretHeader, secret)
	req.Header.Set(PrefixHeader, "/sarvam/ineuro")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	first = again
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("want one cookie, got %d", len(cookies))
	}
	c := cookies[0]
	if c.Name != CookieName || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/sarvam/ineuro" || c.MaxAge != 90*24*3600 {
		t.Errorf("cookie: %+v", c)
	}
	if id, ok := signer.Verify(c.Value); !ok || id != first {
		t.Errorf("the cookie does not carry the id that was returned")
	}
	// the browser sends it back: same visitor, no new cookie
	req = httptest.NewRequest(http.MethodPost, "/v1/intake", nil)
	req.Header.Set(SecretHeader, secret)
	req.AddCookie(c)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if again != first || len(rec.Result().Cookies()) != 0 {
		t.Errorf("a returning visitor was given a new identity")
	}
	// a forged cookie gets a fresh identity, not the one it names
	req = httptest.NewRequest(http.MethodPost, "/v1/intake", nil)
	req.Header.Set(SecretHeader, secret)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: "v1." + first + ".AAAAAAAAAAAAAAAAAAAAAA"})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if again == first || len(rec.Result().Cookies()) != 1 {
		t.Errorf("a forged cookie was accepted")
	}
	// a local run over plain http: the cookie covers the whole (local) site and is not marked Secure
	rec = httptest.NewRecorder()
	s.Identify(rec, httptest.NewRequest(http.MethodPost, "/v1/intake", nil), true)
	if c := rec.Result().Cookies()[0]; c.Secure || c.Path != "/" {
		t.Errorf("local cookie: %+v", c)
	}
	// a route that only reads the cookie never sets one
	if id := s.Known(httptest.NewRequest(http.MethodGet, "/v1/deals/eu/lookup", nil)); id.Visitor != "" {
		t.Errorf("a visitor without a cookie was given an id on a free route")
	}
}

func TestDeviceIsReadFromTheUserAgent(t *testing.T) {
	for ua, want := range map[string]Device{
		"Mozilla/5.0 (Linux; Android 14; SM-A156E) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36":                                 {"phone", "Android", "Chrome"},
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1":                {"phone", "iOS", "Safari"},
		"Mozilla/5.0 (iPad; CPU OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/126.0.6478.153 Mobile/15E148 Safari/604.1":                 {"tablet", "iOS", "Chrome"},
		"Mozilla/5.0 (Linux; Android 13; SM-X200) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36":                                         {"tablet", "Android", "Chrome"},
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0":                          {"desktop", "Windows", "Edge"},
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.6 Safari/605.1.15":                                  {"desktop", "macOS", "Safari"},
		"Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0":                                                                                 {"desktop", "Linux", "Firefox"},
		"Mozilla/5.0 (Linux; Android 12; SM-M127G) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/26.0 Chrome/122.0.0.0 Mobile Safari/537.36":             {"phone", "Android", "Samsung Internet"},
		"Mozilla/5.0 (Mobile; LYF/F220B/LYF-F220B-000-01-28-050919; Android; rv:48.0) Gecko/48.0 Firefox/48.0 KAIOS/2.5":                                         {"phone", "KaiOS", "Firefox"},
		"Mozilla/5.0 (Linux; Android 11; RMX3231) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/120.0 Mobile Safari/537.36 [FB_IAB/FB4A;FBAV/441.0]": {"phone", "Android", "Facebook app"},
		"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)":                                                                               {"bot", "other", "other"},
		"curl/8.5.0": {"bot", "other", "other"},
		"":           {"unknown", "unknown", "unknown"},
	} {
		if got := ParseUA(ua); got != want {
			t.Errorf("%q\n  read as %+v, want %+v", ua, got, want)
		}
	}
}

// A browser that asks not to be tracked is identified for the budget and described nowhere.
func TestPrivacySignalsAreRespected(t *testing.T) {
	signer, _, _ := NewSigner(secret)
	s := &Service{Signer: signer}
	phone := "Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 Chrome/131.0 Mobile Safari/537.36"
	ask := func(headers map[string]string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/e", nil)
		r.RemoteAddr = "203.0.113.7:5000"
		r.Header.Set("User-Agent", phone)
		for k, v := range headers {
			r.Header.Set(k, v)
		}
		return r
	}
	yes, no := true, false

	rec := httptest.NewRecorder()
	if tag := s.Analytics(rec, ask(nil), nil, "", nil); tag.Visitor == "" || tag.Device != "phone" || tag.Addr.String() != "203.0.113.7" || len(rec.Result().Cookies()) != 1 {
		t.Errorf("ordinary browser: %+v", tag)
	}
	rec = httptest.NewRecorder()
	if tag := s.Analytics(rec, ask(nil), nil, "", &yes); tag.Visitor == "" {
		t.Errorf("consent given: %+v", tag)
	}
	for name, r := range map[string]*http.Request{"Do Not Track": ask(map[string]string{"DNT": "1"}), "Global Privacy Control": ask(map[string]string{"Sec-GPC": "1"})} {
		rec = httptest.NewRecorder()
		if tag := s.Analytics(rec, r, nil, "", nil); tag != (Tag{}) || len(rec.Result().Cookies()) != 0 {
			t.Errorf("%s: analytics identified the visitor: %+v", name, tag)
		}
		// the budget still needs the cookie and the address, and nothing else
		rec = httptest.NewRecorder()
		if tag := s.Paid(rec, r); tag.Visitor == "" || !tag.Addr.IsValid() || tag.Device != "" || tag.Country != "" {
			t.Errorf("%s: a paid route should keep the id and address only: %+v", name, tag)
		}
	}
	rec = httptest.NewRecorder()
	if tag := s.Analytics(rec, ask(nil), nil, "", &no); tag != (Tag{}) || len(rec.Result().Cookies()) != 0 {
		t.Errorf("the page said the visitor did not agree: %+v", tag)
	}
	// the administrator asks for agreement first: silence from the page is not agreement
	s.Settings = func(context.Context) map[string]int { return map[string]int{KeyAnalyticsData: 2, KeyRetentionDays: 30} }
	rec = httptest.NewRecorder()
	if tag := s.Analytics(rec, ask(nil), nil, "", nil); tag != (Tag{}) || len(rec.Result().Cookies()) != 0 {
		t.Errorf("agreement required and none given: %+v", tag)
	}
	if tag := s.Analytics(httptest.NewRecorder(), ask(nil), nil, "", &yes); tag.Visitor == "" {
		t.Errorf("agreement required and given: %+v", tag)
	}
	if tag := s.Analytics(httptest.NewRecorder(), ask(map[string]string{"Sec-GPC": "1"}), nil, "", &yes); tag != (Tag{}) {
		t.Errorf("the browser's own signal outranks what the page says: %+v", tag)
	}
	s.Settings = func(context.Context) map[string]int { return map[string]int{KeyAnalyticsData: 0, KeyRetentionDays: 30} }
	rec = httptest.NewRecorder()
	if tag := s.Analytics(rec, ask(nil), nil, "", &yes); tag != (Tag{}) || len(rec.Result().Cookies()) != 0 {
		t.Errorf("switched off by the administrator: %+v", tag)
	}
	rec = httptest.NewRecorder()
	s.Paid(rec, ask(nil))
	if c := rec.Result().Cookies(); len(c) != 1 || c[0].MaxAge != 30*24*3600 {
		t.Errorf("the cookie lasts as long as the data is kept: %+v", c)
	}
}
