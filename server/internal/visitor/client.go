// Package visitor knows who is asking: the network address a request really came from, the
// browser's signed visitor cookie, and what the request says about the device.
//
// What it keeps is personal data under India's DPDP Act and the EU's GDPR (an address, a
// device description, a cookie id), so the rules are built in here and nowhere else:
//   - only the fields listed in docs/SCHEMA.md ("usage.visitor") are ever stored;
//   - nothing in this package writes an address, a cookie id or a User-Agent to a log;
//   - a browser that sends "Do Not Track" or "Global Privacy Control" is not described at all:
//     only its cookie id and address are kept, because the spending budget needs them;
//   - everything is removed or blanked after visitor_retention_days (see Purge);
//   - an administrator can export or delete one visitor's data (see AdminRoutes).
package visitor

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The headers our own Cloudflare Worker adds (deploy/worker/src/routing.js). They are believed
// only on a request that also carries the shared secret, because anyone can type a header.
const (
	SecretHeader = "X-Proxy-Secret"
	AddrHeader   = "X-Client-IP"
	PrefixHeader = "X-Forwarded-Prefix"
)

// Geo is where Cloudflare places the visitor's address. Empty without a trusted proxy.
type Geo struct {
	Country string // two letters, e.g. "IN"
	Region  string
	City    string
	ASN     int    // the number of the network the address belongs to
	Network string // that network's name, e.g. "Reliance Jio Infocomm Limited"
}

// Client is what a request tells us about where it came from.
type Client struct {
	Addr    netip.Addr // the visitor's address; the socket's when no proxy is trusted
	Proxied bool       // the request came through the trusted proxy
	Geo     Geo
	Prefix  string // the public path the site is served under ("/sarvam/ineuro"), "" when at the root
	Secure  bool   // the visitor's own connection is https
}

type clientKey struct{}

// ClientOf returns what Proxy.Middleware worked out, or the socket address when it did not run.
func ClientOf(r *http.Request) Client {
	if c, ok := r.Context().Value(clientKey{}).(Client); ok {
		return c
	}
	return Client{Addr: socketAddr(r), Secure: r.TLS != nil}
}

func socketAddr(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	a, _ := netip.ParseAddr(host)
	return a.Unmap().WithZone("")
}

// Key is what rate limits and the per-address spending cap count by. An IPv4 address counts as
// itself. An IPv6 address counts as its /64 network: one phone or home line is given a whole
// /64 and changes address inside it at will, so counting single addresses would count nothing.
func (c Client) Key() string { return AddrKey(c.Addr) }

func AddrKey(a netip.Addr) string {
	if !a.IsValid() {
		return "unknown"
	}
	a = a.Unmap()
	if a.Is4() {
		return a.String()
	}
	p, _ := a.Prefix(64)
	return p.String()
}

// Proxy says which reverse proxy, if any, stands in front of the API.
type Proxy struct {
	// Mode: "" (none: the socket address is the visitor's), "cloudflare" (the address is in
	// CF-Connecting-IP, or in X-Client-IP from our Worker) or "xff" (the last entry of X-Forwarded-For).
	Mode string
	// Secret must arrive in X-Proxy-Secret on every request except /healthz, /livez and a
	// direct call to /admin. It proves the request came through our Worker. ProxyFromEnv
	// refuses a Mode without one; only tests build a Proxy that has a Mode and no Secret.
	Secret string
}

// ProxyFromEnv reads TRUST_PROXY and PROXY_SECRET. Both unset is a local run: nothing changes.
func ProxyFromEnv() (Proxy, error) {
	p := Proxy{Mode: strings.ToLower(strings.TrimSpace(os.Getenv("TRUST_PROXY"))), Secret: os.Getenv("PROXY_SECRET")}
	switch p.Mode {
	case "off", "no", "none", "0":
		p.Mode = ""
	case "", "cloudflare", "xff":
	default:
		return p, fmt.Errorf("TRUST_PROXY must be empty, cloudflare or xff")
	}
	if p.Secret != "" && p.Mode == "" {
		return p, fmt.Errorf("PROXY_SECRET is set but TRUST_PROXY is not: set TRUST_PROXY=cloudflare as well")
	}
	// Behind a proxy the secret is not optional: without it anyone who finds the API's own
	// address (the tunnel hostname, the Fly address) could call it past the Worker.
	if p.Mode != "" && p.Secret == "" {
		return p, fmt.Errorf("TRUST_PROXY is set but PROXY_SECRET is not: set it to the same value as the Worker's (openssl rand -hex 32)")
	}
	if why := WeakSecret(p.Secret); p.Secret != "" && why != "" {
		return p, fmt.Errorf("PROXY_SECRET is %s (openssl rand -hex 32)", why)
	}
	return p, nil
}

// WeakSecret says why a secret is too easy to guess, or "" when it will do. It cannot tell a
// random value from a careful fake; it stops the short, the repeated and the forgotten placeholder.
func WeakSecret(s string) string {
	if len(s) < 24 {
		return "too short: use at least 24 characters"
	}
	different := map[rune]bool{}
	for _, r := range s {
		different[r] = true
	}
	if len(different) < 10 {
		return "too simple: it repeats a few characters"
	}
	return ""
}

// Hosted checks the other secrets of an API that is behind a proxy, which is to say on the
// internet: the cookie key must be set (a key made at each start would hand every visitor a
// new budget at every restart) and must not be the proxy secret, and the admin token must not
// be a development one. A local run (no TRUST_PROXY) is not checked.
func (p Proxy) Hosted(visitorSecret, adminToken string) error {
	switch {
	case p.Mode == "":
		return nil
	case visitorSecret == "":
		return fmt.Errorf("TRUST_PROXY is set but VISITOR_SECRET is not: set it (openssl rand -hex 32)")
	case visitorSecret == p.Secret:
		return fmt.Errorf("VISITOR_SECRET and PROXY_SECRET are the same value: make two (openssl rand -hex 32)")
	case WeakSecret(adminToken) != "":
		return fmt.Errorf("ADMIN_TOKEN is %s, and TRUST_PROXY says this API is on the internet (openssl rand -hex 24)", WeakSecret(adminToken))
	}
	return nil
}

var forwardingHeaders = []string{"X-Forwarded-For", "CF-Connecting-IP", "CF-Ray", AddrHeader, SecretHeader, "Fly-Client-IP"}

// Middleware works out the Client for every request and, behind a proxy, turns away what did
// not come through it.
func (p Proxy) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := Client{Addr: socketAddr(r), Secure: r.TLS != nil}
		pass := func() { next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientKey{}, c))) }
		if p.Mode == "" {
			pass()
			return
		}
		// The admin pages are never offered through a proxy: they answer only a call made
		// straight to the API's own port (on the laptop, or through `fly proxy`).
		if r.URL.Path == "/admin" || strings.HasPrefix(r.URL.Path, "/admin/") {
			for _, h := range forwardingHeaders {
				if r.Header.Get(h) != "" {
					http.NotFound(w, r)
					return
				}
			}
			pass()
			return
		}
		authed := p.Secret != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get(SecretHeader)), []byte(p.Secret)) == 1
		if p.Secret != "" && !authed {
			if r.URL.Path == "/healthz" || r.URL.Path == "/livez" { // health checks come from the host itself, without the secret
				pass()
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"error":{"code":"forbidden","message":"This address is not public. Use the website."}}` + "\n"))
			return
		}
		c.Proxied = true
		c.Secure = r.Header.Get("X-Forwarded-Proto") != "http"
		var forwarded string
		if p.Mode == "cloudflare" {
			forwarded = r.Header.Get("CF-Connecting-IP")
			c.Geo.Country = country(r.Header.Get("CF-IPCountry"))
		} else if list := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ","); len(list) > 0 {
			// the entry the nearest proxy added, which is the last one of the last header line;
			// earlier entries and earlier lines can be typed by anyone
			forwarded = list[len(list)-1]
		}
		if authed { // our Worker's own headers
			if v := r.Header.Get(AddrHeader); v != "" {
				forwarded = v
			}
			if v := r.Header.Get(PrefixHeader); rePrefix.MatchString(v) {
				c.Prefix = strings.TrimRight(v, "/")
			}
			if v := country(r.Header.Get("X-Geo-Country")); v != "" {
				c.Geo.Country = v
			}
			c.Geo.Region = label(r.Header.Get("X-Geo-Region"))
			c.Geo.City = label(r.Header.Get("X-Geo-City"))
			c.Geo.Network = label(r.Header.Get("X-Geo-Network"))
			if n, err := strconv.Atoi(r.Header.Get("X-Geo-ASN")); err == nil && n > 0 && n < 1<<32 {
				c.Geo.ASN = n
			}
		}
		if a, err := netip.ParseAddr(strings.TrimSpace(forwarded)); err == nil {
			c.Addr = a.Unmap().WithZone("")
		}
		pass()
	})
}

var rePrefix = regexp.MustCompile(`^(/[A-Za-z0-9_-]{1,40}){1,4}/?$`)

func country(v string) string {
	v = strings.ToUpper(strings.TrimSpace(v))
	if len(v) != 2 || v[0] < 'A' || v[0] > 'Z' || v[1] < 'A' || v[1] > 'Z' || v == "XX" { // XX: Cloudflare does not know
		return ""
	}
	return v
}

// label cleans a place or network name sent by the Worker (percent-encoded, as names are not always ASCII).
func label(v string) string {
	if s, err := url.QueryUnescape(v); err == nil {
		v = s
	}
	if !utf8.ValidString(v) {
		return ""
	}
	v = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(v))
	return clip(v, 80)
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) > n {
		return string([]rune(s)[:n])
	}
	return s
}
