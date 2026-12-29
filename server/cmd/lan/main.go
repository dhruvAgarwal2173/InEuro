// Command lan lets a phone on the same Wi-Fi open the app running on this computer, at ONE
// address, with the microphone working.
//
// A phone's browser offers the microphone (and its permission question) only on https pages.
// So this listens on the computer's Wi-Fi address, port 3000, and:
//
//   - a visit over plain http is sent on to the same address over https;
//   - over https, /v1/..., /e and /healthz go to the API on 127.0.0.1:8080 and everything
//     else to the website on 127.0.0.1:3000.
//
// Both kinds of visit arrive on the same port; the first byte tells them apart.
// The certificate is made here and signed by nobody, so the phone shows a warning the first
// time; it is kept in .run/ so the warning is not repeated on every start. For development only.
// The admin pages are not passed on.
package main

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	host := os.Getenv("LAN_HOST")
	if net.ParseIP(host) == nil {
		slog.Error("LAN_HOST must be this computer's address on the Wi-Fi network, such as 192.168.1.8")
		os.Exit(2)
	}
	port := env("LAN_PORT", "3000")
	dir := env("LAN_CERT_DIR", ".run")
	cert, err := certificate(dir, host)
	if err != nil {
		slog.Error("could not prepare the certificate", "err", err)
		os.Exit(1)
	}
	to := func(addr string) *httputil.ReverseProxy {
		u, _ := url.Parse("http://" + addr)
		p := httputil.NewSingleHostReverseProxy(u)
		p.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "The app is still starting. Try again in a moment.", http.StatusBadGateway)
		}
		return p
	}
	api, web := to("127.0.0.1:"+env("PORT", "8080")), to("127.0.0.1:"+env("WEB_PORT", "3000"))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case strings.HasPrefix(p, "/admin"):
			http.NotFound(w, r) // never offered to the network
		case strings.HasPrefix(p, "/v1/"), p == "/e", p == "/healthz":
			api.ServeHTTP(w, r)
		default:
			web.ServeHTTP(w, r)
		}
	})
	base, err := net.Listen("tcp", net.JoinHostPort(host, port)) // the Wi-Fi address only; localhost stays the website's own
	if err != nil {
		slog.Error("could not listen", "err", err)
		os.Exit(1)
	}
	secure, plain := &queue{addr: base.Addr(), conns: make(chan net.Conn)}, &queue{addr: base.Addr(), conns: make(chan net.Conn)}
	go sort(base, secure, plain)
	go func() {
		redirect := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://"+r.Host+r.URL.RequestURI(), http.StatusTemporaryRedirect)
		})
		_ = (&http.Server{Handler: redirect, ReadHeaderTimeout: 10 * time.Second}).Serve(plain)
	}()
	srv := &http.Server{
		Handler:           handler,
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
		ReadHeaderTimeout: 10 * time.Second,
	}
	slog.Info("open this on the phone", "address", net.JoinHostPort(host, port))
	if err := srv.ServeTLS(secure, "", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("stopped", "err", err)
		os.Exit(1)
	}
}

// queue is a listener fed with connections that have already been looked at.
type queue struct {
	addr  net.Addr
	conns chan net.Conn
}

func (q *queue) Accept() (net.Conn, error) { return <-q.conns, nil }
func (q *queue) Close() error              { return nil }
func (q *queue) Addr() net.Addr            { return q.addr }

// peeked is a connection whose first byte has been read and is given back on the first Read.
type peeked struct {
	net.Conn
	r *bufio.Reader
}

func (p peeked) Read(b []byte) (int, error) { return p.r.Read(b) }

// sort hands each new connection to the https side or the plain side. An https visit always
// begins with the byte 0x16 (a TLS handshake); anything else is plain http.
func sort(base net.Listener, secure, plain *queue) {
	for {
		c, err := base.Accept()
		if err != nil {
			return
		}
		go func() {
			r := bufio.NewReader(c)
			_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
			first, err := r.Peek(1)
			if err != nil {
				c.Close()
				return
			}
			_ = c.SetReadDeadline(time.Time{})
			if first[0] == 0x16 {
				secure.conns <- peeked{c, r}
			} else {
				plain.conns <- peeked{c, r}
			}
		}()
	}
}

// certificate returns a certificate for this address, reusing the stored one while it still
// names the address and has a month left.
func certificate(dir, host string) (tls.Certificate, error) {
	certFile, keyFile := filepath.Join(dir, "lan-cert.pem"), filepath.Join(dir, "lan-key.pem")
	if c, err := tls.LoadX509KeyPair(certFile, keyFile); err == nil {
		if leaf, err := x509.ParseCertificate(c.Certificate[0]); err == nil &&
			leaf.VerifyHostname(host) == nil && time.Until(leaf.NotAfter) > 30*24*time.Hour {
			return c, nil
		}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "Local development (" + host + ")"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(1, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP(host), net.ParseIP("127.0.0.1")},
		DNSNames:     []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return tls.Certificate{}, err
	}
	if err := os.WriteFile(certFile, certPEM, 0o644); err != nil {
		return tls.Certificate{}, err
	}
	if err := os.WriteFile(keyFile, keyPEM, 0o600); err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(certPEM, keyPEM)
}
