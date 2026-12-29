package visitor

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"
)

// CookieName is the one cookie the API sets. It holds a random id and a signature, nothing else.
const CookieName = "ineuro_vid"

// Signer makes and checks visitor cookies. A cookie is "v1.<id>.<signature>": the id is 16
// random bytes, the signature an HMAC-SHA256 of it under the server's secret, so an id cannot
// be invented or altered to get a fresh budget or to use someone else's.
type Signer struct{ key []byte }

// NewSigner takes VISITOR_SECRET. With an empty secret it makes a key for this run only
// (madeUp is then true): cookies from an earlier run stop being accepted when the API restarts.
func NewSigner(secret string) (s *Signer, madeUp bool, err error) {
	if secret == "" {
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, false, err
		}
		return &Signer{key}, true, nil
	}
	if why := WeakSecret(secret); why != "" {
		return nil, false, fmt.Errorf("VISITOR_SECRET is %s (openssl rand -hex 32)", why)
	}
	sum := sha256.Sum256([]byte("ineuro visitor cookie v1\x00" + secret))
	return &Signer{sum[:]}, false, nil
}

var reID = regexp.MustCompile(`^[A-Za-z0-9_-]{22}$`)

// ValidID reports whether s has the shape of a visitor id.
func ValidID(s string) bool { return reID.MatchString(s) }

func (s *Signer) sign(id string) string {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte("v1." + id))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:16])
}

// New makes a fresh visitor id and the cookie value that carries it.
func (s *Signer) New() (id, value string, err error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	id = base64.RawURLEncoding.EncodeToString(raw)
	return id, "v1." + id + "." + s.sign(id), nil
}

// Verify returns the id in a cookie value, if we signed it.
func (s *Signer) Verify(value string) (id string, ok bool) {
	parts := strings.Split(value, ".")
	if len(parts) != 3 || parts[0] != "v1" || !reID.MatchString(parts[1]) {
		return "", false
	}
	if !hmac.Equal([]byte(parts[2]), []byte(s.sign(parts[1]))) {
		return "", false
	}
	return parts[1], true
}
