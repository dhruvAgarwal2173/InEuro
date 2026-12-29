// Package iec looks up an Importer-Exporter Code for a visitor, so they can confirm it is active
// without leaving the site.
//
// Two ways, chosen by configuration:
//
//   - With APISETU_API_KEY and APISETU_CLIENT_ID set, DGFT's "Importer-Exporter Details API" on
//     API Setu is asked directly: the visitor gives only the IEC.
//   - Otherwise DGFT's public "View Any IEC" form is used on the visitor's behalf. That form is
//     protected by a picture code, which the visitor reads and types: we fetch the picture, show
//     it, and pass their answer on. The picture is never read by a program.
//
// The IEC and firm name are passed through and forgotten: nothing here stores or logs them.
package iec

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	sessionLife = 5 * time.Minute
	maxSessions = 500
	agent       = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131 Safari/537.36"
)

// Result is what the visitor is shown.
type Result struct {
	// found, not_found, wrong_code (the picture code was mistyped), expired (start again),
	// unreadable (DGFT answered in a shape we do not recognise) or unavailable.
	Result    string `json:"result"`
	Status    string `json:"status,omitempty"` // as DGFT words it, e.g. "Valid"
	Active    bool   `json:"active"`
	Firm      string `json:"firm,omitempty"`
	Issued    string `json:"issued,omitempty"`
	DEL       string `json:"del,omitempty"` // Denied Entity List flag as DGFT shows it, e.g. "N"
	Cancelled string `json:"cancelled,omitempty"`
	Suspended string `json:"suspended,omitempty"`
	Picture   string `json:"picture,omitempty"` // a fresh picture code when the visitor has to try again
}

type session struct {
	client *http.Client
	csrf   string
	made   time.Time
}

type Service struct {
	Site      string // DGFT website, no trailing slash
	Setu      string // API Setu address of the DGFT API
	setuKey   string
	setuID    string
	saveRaw   string // developer aid: a file to keep DGFT's last answer in; empty in normal use
	mu        sync.Mutex
	sessions  map[string]*session
	transport http.RoundTripper
}

// New reads its configuration from the two API Setu values; both empty means the public form is used.
func New(setuKey, setuClientID string) *Service {
	return &Service{
		Site: "https://www.dgft.gov.in/CP", Setu: "https://apisetu.gov.in/dgft/v1/iec/",
		setuKey: setuKey, setuID: setuClientID, saveRaw: os.Getenv("IEC_SAVE_RAW"),
		sessions: map[string]*session{},
	}
}

// Direct reports whether the official API is configured.
func (s *Service) Direct() bool { return s.setuKey != "" && s.setuID != "" }

var (
	csrfRe  = regexp.MustCompile(`name="_csrf"\s+content="([^"]+)"`)
	iecRe   = regexp.MustCompile(`^[A-Za-z0-9]{10}$`)
	codeRe  = regexp.MustCompile(`^[A-Za-z0-9]{1,8}$`)
	flagRe  = regexp.MustCompile(`id="crmCustResultSet"\s+value="(\d)"`)
	dropRe  = regexp.MustCompile(`(?is)<(script|style|select|head)\b.*?</(script|style|select|head)>|<!--.*?-->`)
	inputRe = regexp.MustCompile(`(?is)<(?:input|textarea)\b[^>]*?\bvalue="([^"]*)"[^>]*>`)
	hideRe  = regexp.MustCompile(`(?is)<input\b[^>]*\btype="hidden"[^>]*>`)
	tagRe   = regexp.MustCompile(`(?s)<[^>]*>`)
)

func (s *Service) get(ctx context.Context, c *http.Client, u string, form url.Values) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	method, body := http.MethodGet, io.Reader(nil)
	if form != nil {
		method, body = http.MethodPost, strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", agent)
	req.Header.Set("Referer", s.Site+"/")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
	}
	res, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("DGFT answered %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, 2<<20))
}

// picture fetches a new picture code for the session, as a data address the page can show.
func (s *Service) picture(ctx context.Context, se *session) (string, error) {
	// the page asks for the captcha block first, then for the picture inside it
	if _, err := s.get(ctx, se.client, s.Site+"/webHP?requestType=ApplicationRH&actionVal=commonCaptcha&screenId=90000512&_csrf="+url.QueryEscape(se.csrf), url.Values{"portal": {"CAS"}}); err != nil {
		return "", err
	}
	png, err := s.get(ctx, se.client, fmt.Sprintf("%s/SimpleCaptcha?%d", s.Site, time.Now().UnixMilli()), nil)
	if err != nil {
		return "", err
	}
	if len(png) < 8 || string(png[1:4]) != "PNG" {
		return "", errors.New("DGFT did not send a picture")
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}

// Start opens a visit to DGFT's form and returns its id with the first picture code.
func (s *Service) Start(ctx context.Context) (id, picture string, err error) {
	jar, _ := cookiejar.New(nil)
	se := &session{client: &http.Client{Jar: jar, Transport: s.transport}, made: time.Now()}
	page, err := s.get(ctx, se.client, s.Site+"/", nil)
	if err != nil {
		return "", "", err
	}
	m := csrfRe.FindSubmatch(page)
	if m == nil {
		return "", "", errors.New("DGFT's page has changed: no form token")
	}
	se.csrf = string(m[1])
	if picture, err = s.picture(ctx, se); err != nil {
		return "", "", err
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	id = hex.EncodeToString(raw)
	s.mu.Lock()
	for k, old := range s.sessions {
		if time.Since(old.made) > sessionLife {
			delete(s.sessions, k)
		}
	}
	if len(s.sessions) >= maxSessions {
		s.mu.Unlock()
		return "", "", errors.New("too many lookups in progress")
	}
	s.sessions[id] = se
	s.mu.Unlock()
	return id, picture, nil
}

func (s *Service) session(id string) *session {
	s.mu.Lock()
	defer s.mu.Unlock()
	se := s.sessions[id]
	if se == nil || time.Since(se.made) > sessionLife {
		delete(s.sessions, id)
		return nil
	}
	return se
}

// Again returns a new picture code for a visit already started.
func (s *Service) Again(ctx context.Context, id string) Result {
	se := s.session(id)
	if se == nil {
		return Result{Result: "expired"}
	}
	pic, err := s.picture(ctx, se)
	if err != nil {
		return Result{Result: "unavailable"}
	}
	return Result{Result: "again", Picture: pic}
}

// Check submits the visitor's IEC, firm name and their reading of the picture code.
func (s *Service) Check(ctx context.Context, id, iec, firm, code string) Result {
	se := s.session(id)
	if se == nil {
		return Result{Result: "expired"}
	}
	page, err := s.get(ctx, se.client, s.Site+"/webHP?requestType=ApplicationRH&actionVal=viewAnonymousIEC&screenId=50001&appId=2&_csrf="+url.QueryEscape(se.csrf),
		url.Values{"panNumber": {strings.ToUpper(iec)}, "entityName": {firm}, "captcha_val": {code}})
	if err != nil {
		return Result{Result: "unavailable"}
	}
	if s.saveRaw != "" {
		_ = os.WriteFile(s.saveRaw, page, 0o600)
	}
	r := Read(string(page))
	switch r.Result {
	case "found":
		s.mu.Lock()
		delete(s.sessions, id)
		s.mu.Unlock()
	case "wrong_code", "not_found":
		// DGFT's own page loads a new picture after either answer
		if r.Picture, err = s.picture(ctx, se); err != nil {
			return Result{Result: "unavailable"}
		}
	}
	return r
}

// Read turns DGFT's answer page into a Result. DGFT reports a failed lookup in a hidden field:
// 1 = wrong picture code, 2 = no such IEC, 3 = its own error.
func Read(page string) Result {
	if m := flagRe.FindStringSubmatch(page); m != nil {
		switch m[1] {
		case "1":
			return Result{Result: "wrong_code"}
		case "2":
			return Result{Result: "not_found"}
		case "3":
			return Result{Result: "unavailable"}
		}
	}
	f := fields(page)
	status := f["iec status"]
	if status == "" {
		return Result{Result: "unreadable"}
	}
	return Result{
		Result: "found", Status: status, Active: isActive(status),
		Firm: f["firm name"], Issued: f["iec issuance date"], DEL: f["del status"],
		Cancelled: f["iec cancelled date"], Suspended: f["iec suspended date"],
	}
}

func isActive(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "valid", "active":
		return true
	}
	return false
}

// The labels DGFT prints on its "View Any IEC Details" result, as shown in its IEC help file (v4.1, screen 148).
var labels = []string{
	"iec number", "pan number", "date of birth / incorporation", "date of birth/incorporation", "iec issuance date",
	"iec status", "del status", "iec cancelled date", "iec suspended date", "file number", "file date",
	"dgft ra office", "nature of concern/firm", "nature of concern / firm", "category of exporters", "firm name", "address",
}

// fields reads label and value pairs out of the page whether the values are written as text or
// held in form boxes: the page is flattened to pieces of text, and the piece after a known label is its value.
func fields(page string) map[string]string {
	page = dropRe.ReplaceAllString(page, " ")
	page = hideRe.ReplaceAllString(page, " ")
	page = inputRe.ReplaceAllString(page, "\x00$1\x00")
	page = tagRe.ReplaceAllString(page, "\x00")
	var parts []string
	for _, p := range strings.Split(page, "\x00") {
		p = strings.Join(strings.Fields(html.UnescapeString(p)), " ")
		if p = strings.TrimSpace(strings.Trim(p, ":*")); p != "" && p != ":" {
			parts = append(parts, p)
		}
	}
	known := map[string]bool{}
	for _, l := range labels {
		known[l] = true
	}
	key := func(p string) string { return strings.ToLower(strings.TrimSpace(strings.TrimRight(p, " :*"))) }
	out := map[string]string{}
	for i, p := range parts {
		k := key(p)
		// "IEC Status : Valid" in one piece
		if at := strings.Index(p, ":"); at > 0 && known[key(p[:at])] {
			if _, seen := out[key(p[:at])]; !seen {
				out[key(p[:at])] = strings.TrimSpace(p[at+1:])
			}
			continue
		}
		if !known[k] {
			continue
		}
		if _, seen := out[k]; seen {
			continue
		}
		if i+1 < len(parts) && !known[key(parts[i+1])] && !strings.Contains(parts[i+1], ":") {
			out[k] = parts[i+1]
		} else {
			out[k] = ""
		}
	}
	return out
}

// CheckDirect asks DGFT's API on API Setu. Status codes there are numbers; 0 is taken as active,
// following the convention of the Customs system. REVIEW: confirm with the first real answer.
func (s *Service) CheckDirect(ctx context.Context, iec string) Result {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.Setu+url.PathEscape(strings.ToUpper(iec)), nil)
	if err != nil {
		return Result{Result: "unavailable"}
	}
	req.Header.Set("X-APISETU-APIKEY", s.setuKey)
	req.Header.Set("X-APISETU-CLIENTID", s.setuID)
	req.Header.Set("Accept", "application/json")
	res, err := (&http.Client{Transport: s.transport}).Do(req)
	if err != nil {
		return Result{Result: "unavailable"}
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return Result{Result: "not_found"}
	}
	if res.StatusCode != http.StatusOK {
		return Result{Result: "unavailable"}
	}
	var d struct {
		Name   string `json:"entityName"`
		Status any    `json:"iecStatus"`
		Issued string `json:"iecIssueDate"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&d); err != nil || d.Name == "" {
		return Result{Result: "unreadable"}
	}
	code := strings.TrimSuffix(fmt.Sprint(d.Status), ".0")
	return Result{Result: "found", Status: code, Active: code == "0", Firm: d.Name, Issued: d.Issued}
}

// Routes: POST /start, /again and /check, all JSON.
func (s *Service) Handler() http.Handler {
	type in struct {
		ID   string `json:"id"`
		IEC  string `json:"iec"`
		Firm string `json:"firm"`
		Code string `json:"code"`
	}
	send := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	read := func(w http.ResponseWriter, r *http.Request) (in, bool) {
		var body in
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&body); err != nil {
			send(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
			return body, false
		}
		body.IEC, body.Firm, body.Code = strings.TrimSpace(body.IEC), strings.TrimSpace(body.Firm), strings.TrimSpace(body.Code)
		return body, true
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /start", func(w http.ResponseWriter, r *http.Request) {
		if s.Direct() {
			send(w, http.StatusOK, map[string]string{"mode": "direct"})
			return
		}
		id, pic, err := s.Start(r.Context())
		if err != nil {
			send(w, http.StatusOK, Result{Result: "unavailable"})
			return
		}
		send(w, http.StatusOK, map[string]string{"mode": "picture", "id": id, "picture": pic})
	})
	mux.HandleFunc("POST /again", func(w http.ResponseWriter, r *http.Request) {
		if body, ok := read(w, r); ok {
			send(w, http.StatusOK, s.Again(r.Context(), body.ID))
		}
	})
	mux.HandleFunc("POST /check", func(w http.ResponseWriter, r *http.Request) {
		body, ok := read(w, r)
		if !ok {
			return
		}
		if !iecRe.MatchString(body.IEC) {
			send(w, http.StatusBadRequest, map[string]string{"error": "iec"})
			return
		}
		if s.Direct() {
			send(w, http.StatusOK, s.CheckDirect(r.Context(), body.IEC))
			return
		}
		if n := len([]rune(body.Firm)); n < 3 || n > 120 || !codeRe.MatchString(body.Code) {
			send(w, http.StatusBadRequest, map[string]string{"error": "fields"})
			return
		}
		send(w, http.StatusOK, s.Check(r.Context(), body.ID, body.IEC, body.Firm, body.Code))
	})
	return mux
}
