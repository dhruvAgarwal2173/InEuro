// Package lookup runs two official public lookups for a visitor, from our own page:
//
//   - drug-licence: "Third Party Licence Verification" on the national drugs licensing portal (ONDLS)
//   - udyam: "Verify Udyam Registration Number" on the Udyam (MSME) registration site
//
// Both forms are protected by a picture code. As with the IEC check (internal/iec), we open a
// visit to the official page, fetch the picture and show it; the visitor reads and types it, and
// we submit the official form once with their answer. The picture is never read by a program.
//
// The number typed is passed through and forgotten: nothing here stores or logs it.
//
// REVIEW: the result pages of both sites have not been seen (reading one means submitting the
// form). The readers below look for a short list of labels and answer "unreadable" when they find
// none, so the page offers the official link instead of guessing.
package lookup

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
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	sessionLife = 5 * time.Minute
	maxSessions = 500
	// One request of ours must end before the server's own 30-second limit on an answer.
	callLimit  = 10 * time.Second // one request of the official site
	visitLimit = 25 * time.Second // everything one request of ours does there
	// Visits opened a minute over the whole site, whoever asks. Each is two or three requests of an official site from our one address.
	maxOpenedPerMinute = 30
	maxPicture         = 200 << 10 // a picture code is a few kilobytes
	maxMessage         = 200       // characters of a "no record" or "wrong code" line
	agent              = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131 Safari/537.36"

	DrugLicence = "drug-licence"
	Udyam       = "udyam"
)

// Result is what the visitor is shown. The values are the official site's own words.
type Result struct {
	// found, not_found, wrong_code (the picture code was mistyped), expired (start again),
	// unreadable (the site answered in a shape we do not recognise), unavailable, or again (a new picture).
	Result  string `json:"result"`
	Name    string `json:"name,omitempty"`
	Number  string `json:"number,omitempty"`
	Type    string `json:"type,omitempty"`
	Status  string `json:"status,omitempty"`
	Valid   string `json:"valid,omitempty"`  // valid until
	Issued  string `json:"issued,omitempty"` // issued or registered on
	Picture string `json:"picture,omitempty"`
}

type session struct {
	kind   string
	client *http.Client
	made   time.Time
	// drug-licence: the page's form token and the header its script sends it in
	csrf, csrfHeader string
	// udyam: the hidden fields of the form, sent back as the page would
	hidden   url.Values
	pictures int
	busy     sync.Mutex // one request of the official site at a time inside a visit
}

type Service struct {
	Drugs     string // ONDLS, no trailing slash
	Udyam     string // Udyam registration site, no trailing slash
	mu        sync.Mutex
	sessions  map[string]*session
	transport http.RoundTripper
	// visits opened in the current minute, over the whole site: our one address must not flood an official site
	window time.Time
	opened int
}

func New() *Service {
	return &Service{Drugs: "https://statedrugs.gov.in/SFDA", Udyam: "https://udyamregistration.gov.in", sessions: map[string]*session{}}
}

var (
	numberRe = map[string]*regexp.Regexp{
		// what ONDLS's own page accepts before it submits
		DrugLicence: regexp.MustCompile(`^[a-zA-Z0-9?$@#()'!,+\-=_:.*%\s]{2,60}$`),
		Udyam:       regexp.MustCompile(`^UDYAM-[A-Z]{2}-[0-9]{2}-[0-9]{7}$`),
	}
	codeRe = regexp.MustCompile(`^[A-Za-z0-9]{1,10}$`)

	metaRe   = regexp.MustCompile(`name="_csrf"\s+content="([^"]+)"`)
	headerRe = regexp.MustCompile(`name="_csrf_header"\s+content="([^"]+)"`)
	hiddenRe = regexp.MustCompile(`(?is)<input\b[^>]*\btype="hidden"[^>]*>`)
	nameRe   = regexp.MustCompile(`(?i)\bname="([^"]*)"`)
	valueRe  = regexp.MustCompile(`(?i)\bvalue="([^"]*)"`)

	detailsRe = regexp.MustCompile(`(?is)<legend>\s*Licence Details\s*</legend>(.*)`)
	messageRe = regexp.MustCompile(`(?is)<span id="ctl00_ContentPlaceHolder1_(?:lblMessage|Label1)"[^>]*>(.*?)</span>`)
	alertRe   = regexp.MustCompile(`(?i)alert\(\s*['"]([^'"]{1,300})['"]`)
	codeSaid  = regexp.MustCompile(`(?i)captcha|verification code`)
	noneSaid  = regexp.MustCompile(`(?i)\bno (such )?(record|data|detail|licen[cs]e|udyam)|not (found|available|exist|registered|valid)|does not exist|(invalid|incorrect) (udyam|licen[cs]e|registration|number)`)

	dropRe  = regexp.MustCompile(`(?is)<(script|style|select|head)\b.*?</(script|style|select|head)>|<!--.*?-->`)
	inputRe = regexp.MustCompile(`(?is)<(?:input|textarea)\b[^>]*?\bvalue="([^"]*)"[^>]*>`)
	tagRe   = regexp.MustCompile(`(?s)<[^>]*>`)
	rowRe   = regexp.MustCompile(`(?is)<tr\b[^>]*>(.*?)</tr>`)
	cellRe  = regexp.MustCompile(`(?is)<t[hd]\b[^>]*>(.*?)</t[hd]>`)
)

// call makes one request of the official site inside a visit. body nil is a GET.
func (s *Service) call(ctx context.Context, se *session, u, referer string, body *string, header ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, callLimit)
	defer cancel()
	method, send := http.MethodGet, io.Reader(nil)
	if body != nil {
		method, send = http.MethodPost, strings.NewReader(*body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, send)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", agent)
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
		if at, err := url.Parse(u); err == nil {
			req.Header.Set("Origin", at.Scheme+"://"+at.Host)
		}
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	res, err := se.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the official site answered %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, 2<<20))
}

// asPicture turns the bytes of a picture code into a data address the page can show.
func asPicture(b []byte) (string, error) {
	kind := ""
	switch {
	case len(b) > 8 && string(b[1:4]) == "PNG":
		kind = "png"
	case len(b) > 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		kind = "jpeg"
	case len(b) > 6 && string(b[:3]) == "GIF":
		kind = "gif"
	default:
		return "", errors.New("the official site did not send a picture")
	}
	if len(b) > maxPicture {
		return "", errors.New("the official site sent a picture that is too large")
	}
	return "data:image/" + kind + ";base64," + base64.StdEncoding.EncodeToString(b), nil
}

// ---- drug licence (ONDLS) ----

func (s *Service) drugPage() string { return s.Drugs + "/third-part-licence-verification.html" }

func (s *Service) openDrugs(ctx context.Context, se *session) error {
	page, err := s.call(ctx, se, s.drugPage(), "", nil)
	if err != nil {
		return err
	}
	m := metaRe.FindSubmatch(page)
	if m == nil || !strings.Contains(string(page), `name="licenceNumber"`) || !strings.Contains(string(page), `name="j_captcha_response"`) {
		return errors.New("the drug licence page has changed: no form or token")
	}
	se.csrf, se.csrfHeader = html.UnescapeString(string(m[1])), "X-CSRF-TOKEN"
	if h := headerRe.FindSubmatch(page); h != nil {
		se.csrfHeader = string(h[1])
	}
	return nil
}

// veil is how ONDLS's page wraps what it sends to, and compares with, its picture-code check:
// base64, reversed, base64 again.
func veil(text string) string {
	b := []byte(base64.StdEncoding.EncodeToString([]byte(text)))
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return base64.StdEncoding.EncodeToString(b)
}

// checkDrugs does what the page's "Get Licence Data" button does: asks whether the picture code
// is right, and only then submits the form.
func (s *Service) checkDrugs(ctx context.Context, se *session, number, code string) (Result, error) {
	body := "jcaptcha=" + veil(code) // sent as the page's script sends it, not escaped
	said, err := s.call(ctx, se, s.Drugs+"/AppJCaptcha", s.drugPage(), &body, se.csrfHeader, se.csrf, "X-Requested-With", "XMLHttpRequest")
	if err != nil {
		return Result{}, err
	}
	switch strings.TrimSpace(string(said)) {
	case veil("This is a falsevalue"):
		return Result{Result: "wrong_code"}, nil
	case base64.StdEncoding.EncodeToString([]byte(veil("This is a truevalue") + veil(code))):
	default:
		return Result{Result: "unreadable"}, nil
	}
	form := url.Values{"licenceNumber": {number}, "j_captcha_response": {code}, "_csrf": {se.csrf}}.Encode()
	page, err := s.call(ctx, se, s.drugPage(), s.drugPage(), &form)
	if err != nil {
		return Result{}, err
	}
	return ReadDrugs(string(page)), nil
}

var drugLabels = labels(map[string][]string{
	"name": {"firm name", "name of firm", "name of the firm", "firm", "licensee name", "name of licensee", "name of the licensee",
		"licence holder", "license holder", "licence holder name", "license holder name", "name"},
	"number": {"licence number", "license number", "licence no", "license no"},
	"type":   {"licence type", "license type", "type of licence", "type of license", "licence category", "license category", "form type"},
	"status": {"status", "licence status", "license status", "current status"},
	"valid": {"valid upto", "valid up to", "valid till", "valid to", "validity", "validity upto", "validity date", "licence validity",
		"license validity", "expiry date", "date of expiry"},
	"issued": {"issue date", "date of issue", "issued on", "date of grant", "grant date", "valid from"},
})

// ReadDrugs turns ONDLS's answer page into a Result. Only what is printed under "Licence Details" is read.
func ReadDrugs(page string) Result {
	m := detailsRe.FindStringSubmatch(page)
	if m == nil {
		return Result{Result: "unreadable"}
	}
	part := m[1]
	if end := strings.Index(strings.ToLower(part), "</form>"); end >= 0 {
		part = part[:end]
	}
	if r := fromFields(fields(part, drugLabels)); r.Result == "found" {
		return r
	}
	return fromMessage(strings.Join(pieces(part), " "))
}

// ---- Udyam ----

func (s *Service) udyamPage() string { return s.Udyam + "/Udyam_Verify.aspx" }

// hiddenFields reads the hidden boxes of a WebForms page; ok is false when it is not the verify form.
func hiddenFields(page string) (url.Values, bool) {
	out := url.Values{}
	for _, tag := range hiddenRe.FindAllString(page, -1) {
		n := nameRe.FindStringSubmatch(tag)
		if n == nil {
			continue
		}
		v := ""
		if m := valueRe.FindStringSubmatch(tag); m != nil {
			v = html.UnescapeString(m[1])
		}
		out.Set(html.UnescapeString(n[1]), v)
	}
	return out, out.Get("__VIEWSTATE") != "" && strings.Contains(page, `name="ctl00$ContentPlaceHolder1$txtUdyamNo"`)
}

func (s *Service) openUdyam(ctx context.Context, se *session) error {
	// the verify page sends a visitor without a session back to the front page, so that is opened first
	home := s.Udyam + "/Default.aspx"
	if _, err := s.call(ctx, se, home, "", nil); err != nil {
		return err
	}
	page, err := s.call(ctx, se, s.udyamPage(), home, nil)
	if err != nil {
		return err
	}
	hidden, ok := hiddenFields(string(page))
	if !ok {
		return errors.New("the Udyam verify page has changed: no form")
	}
	se.hidden = hidden
	return nil
}

func (s *Service) checkUdyam(ctx context.Context, se *session, number, code string) (Result, error) {
	form := url.Values{}
	for k, v := range se.hidden {
		form[k] = v
	}
	form.Set("ctl00$ContentPlaceHolder1$txtUdyamNo", number)
	form.Set("ctl00$ContentPlaceHolder1$txtCaptcha", code)
	form.Set("ctl00$ContentPlaceHolder1$btnVerify", "Verify")
	body := form.Encode()
	page, err := s.call(ctx, se, s.udyamPage(), s.udyamPage(), &body)
	if err != nil {
		return Result{}, err
	}
	// the form comes back with new hidden fields; a second try must send those
	se.hidden = nil
	if hidden, ok := hiddenFields(string(page)); ok {
		se.hidden = hidden
	}
	return ReadUdyam(string(page)), nil
}

var udyamLabels = labels(map[string][]string{
	"name":   {"name of enterprise", "name of the enterprise", "enterprise name", "name of unit", "name of the unit"},
	"number": {"udyam registration number", "udyam registration no", "udyam number", "udyam no"},
	"type":   {"type of enterprise", "enterprise type", "enterprise category", "classification"},
	"status": {"udyam status", "registration status", "status of registration"},
	"issued": {"date of udyam registration", "date of registration", "registration date"},
})

// ReadUdyam turns the Udyam site's answer page into a Result.
func ReadUdyam(page string) Result {
	f := fields(page, udyamLabels)
	if !numberRe[Udyam].MatchString(strings.ToUpper(f["number"])) {
		delete(f, "number") // the empty form prints other words beside this label
	}
	if r := fromFields(f); r.Result == "found" {
		return r
	}
	var said []string
	for _, m := range messageRe.FindAllStringSubmatch(page, -1) {
		said = append(said, pieces(m[1])...)
	}
	for _, m := range alertRe.FindAllStringSubmatch(page, -1) {
		said = append(said, m[1])
	}
	return fromMessage(strings.Join(said, " "))
}

// ---- reading an answer ----

func fromFields(f map[string]string) Result {
	if f["name"] == "" && f["status"] == "" && f["valid"] == "" {
		return Result{Result: "unreadable"}
	}
	return Result{Result: "found", Name: f["name"], Number: f["number"], Type: f["type"], Status: f["status"], Valid: f["valid"], Issued: f["issued"]}
}

// fromMessage reads the sentence a site prints when it has no record to show.
func fromMessage(said string) Result {
	// A site's "no record" or "wrong code" line is one short sentence. Longer text is a page we
	// do not know: a record with unfamiliar labels can hold "not valid" as a status.
	if len(strings.TrimSpace(said)) > maxMessage {
		return Result{Result: "unreadable"}
	}
	switch {
	case codeSaid.MatchString(said):
		return Result{Result: "wrong_code"}
	case noneSaid.MatchString(said):
		return Result{Result: "not_found"}
	}
	return Result{Result: "unreadable"}
}

// labels turns "what we show → the labels a site may print for it" into label → what we show.
func labels(by map[string][]string) map[string]string {
	out := map[string]string{}
	for key, names := range by {
		for _, n := range names {
			out[n] = key
		}
	}
	return out
}

func label(p string) string {
	return strings.ToLower(strings.TrimSpace(strings.Trim(strings.TrimSpace(p), ":*.")))
}

// pieces flattens a page to its pieces of visible text; a form box counts as its value.
func pieces(page string) []string {
	page = dropRe.ReplaceAllString(page, " ")
	page = hiddenRe.ReplaceAllString(page, " ")
	page = inputRe.ReplaceAllString(page, "\x00$1\x00")
	page = tagRe.ReplaceAllString(page, "\x00")
	var parts []string
	for _, p := range strings.Split(page, "\x00") {
		p = strings.Join(strings.Fields(html.UnescapeString(p)), " ")
		if p = strings.TrimSpace(strings.Trim(p, ":*")); p != "" {
			parts = append(parts, p)
		}
	}
	return parts
}

// fields reads the values printed beside known labels, in the three layouts such pages use:
// a table with a row of headings over a row of values, a label followed by its value, and
// "Label : value" in one piece. Only the listed labels are read; a value is never longer than a line.
func fields(page string, known map[string]string) map[string]string {
	out := map[string]string{}
	tabled := map[string]bool{} // read from a table of headings: not to be read again from the text
	set := func(lab, value string) {
		key := known[lab]
		if value = strings.TrimSpace(value); key != "" && value != "" && len(value) <= 160 && out[key] == "" && !tabled[key] {
			out[key] = value
		}
	}
	page = dropRe.ReplaceAllString(page, " ")
	var heads []string
	for _, row := range rowRe.FindAllStringSubmatch(page, -1) {
		var cells []string
		hits := 0
		for _, c := range cellRe.FindAllStringSubmatch(row[1], -1) {
			text := strings.Join(pieces(c[1]), " ")
			cells = append(cells, text)
			if known[label(text)] != "" {
				hits++
			}
		}
		if len(heads) == len(cells) && hits == 0 {
			for i, h := range heads {
				set(label(h), cells[i])
			}
			for _, h := range heads {
				tabled[known[label(h)]] = true
			}
		}
		heads = nil
		if hits >= 2 {
			heads = cells
		}
	}
	parts := pieces(page)
	for i, p := range parts {
		if at := strings.Index(p, ":"); at > 0 && known[label(p[:at])] != "" {
			set(label(p[:at]), p[at+1:])
			continue
		}
		if known[label(p)] != "" && i+1 < len(parts) && known[label(parts[i+1])] == "" && !strings.Contains(parts[i+1], ":") {
			set(label(p), parts[i+1])
		}
	}
	return out
}

// ---- a visit ----

func (s *Service) open(ctx context.Context, se *session) error {
	if se.kind == Udyam {
		return s.openUdyam(ctx, se)
	}
	return s.openDrugs(ctx, se)
}

// picture fetches a new picture code for the visit.
func (s *Service) picture(ctx context.Context, se *session) (string, error) {
	se.pictures++
	at, referer := fmt.Sprintf("%s/jcaptcha.jpg?%d", s.Drugs, time.Now().UnixNano()), s.drugPage()
	if se.kind == Udyam {
		if se.hidden == nil { // the last answer was not the form: open it again
			if err := s.openUdyam(ctx, se); err != nil {
				return "", err
			}
		}
		at, referer = fmt.Sprintf("%s/CaptchaControl.aspx?id=%d", s.Udyam, se.pictures), s.udyamPage()
	}
	b, err := s.call(ctx, se, at, referer, nil)
	if err != nil {
		return "", err
	}
	return asPicture(b)
}

// Start opens a visit to the official form and returns its id with the first picture code.
func (s *Service) Start(ctx context.Context, kind string) (id, picture string, err error) {
	ctx, cancel := context.WithTimeout(ctx, visitLimit)
	defer cancel()
	if !s.admit() {
		return "", "", errors.New("too many lookups in progress")
	}
	jar, _ := cookiejar.New(nil)
	se := &session{kind: kind, made: time.Now(), client: &http.Client{Jar: jar, Transport: s.transport,
		// the official site may send us from one of its pages to another, never to another site
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 || req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme {
				return errors.New("the official site sent us elsewhere")
			}
			return nil
		}}}
	if err = s.open(ctx, se); err != nil {
		return "", "", err
	}
	if picture, err = s.picture(ctx, se); err != nil {
		return "", "", err
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	id = hex.EncodeToString(raw)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[id] = se
	return id, picture, nil
}

// admit says whether one more visit may be opened now: there is room for it, and the site as a
// whole has not opened too many this minute. It is asked before anything is fetched.
func (s *Service) admit() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, old := range s.sessions {
		if now.Sub(old.made) > sessionLife {
			delete(s.sessions, k)
		}
	}
	if now.Sub(s.window) >= time.Minute {
		s.window, s.opened = now, 0
	}
	if len(s.sessions) >= maxSessions || s.opened >= maxOpenedPerMinute {
		return false
	}
	s.opened++
	return true
}

func (s *Service) session(kind, id string) *session {
	s.mu.Lock()
	defer s.mu.Unlock()
	se := s.sessions[id]
	if se == nil || se.kind != kind || time.Since(se.made) > sessionLife {
		delete(s.sessions, id)
		return nil
	}
	return se
}

func (s *Service) end(id string) {
	s.mu.Lock()
	delete(s.sessions, id)
	s.mu.Unlock()
}

// Again returns a new picture code for a visit already started.
func (s *Service) Again(ctx context.Context, kind, id string) Result {
	se := s.session(kind, id)
	if se == nil {
		return Result{Result: "expired"}
	}
	if !se.busy.TryLock() { // a second request on a visit that is in use is not queued behind it
		return Result{Result: "unavailable"}
	}
	defer se.busy.Unlock()
	ctx, cancel := context.WithTimeout(ctx, visitLimit)
	defer cancel()
	pic, err := s.picture(ctx, se)
	if err != nil {
		slog.Warn("lookup: new picture", "kind", kind, "err", err) // the error names the official site, never the visitor's number
		return Result{Result: "unavailable"}
	}
	return Result{Result: "again", Picture: pic}
}

// Check submits the visitor's number and their reading of the picture code. A visit ends with
// its answer; only a mistyped picture code keeps it open, with a new picture.
func (s *Service) Check(ctx context.Context, kind, id, number, code string) Result {
	se := s.session(kind, id)
	if se == nil {
		return Result{Result: "expired"}
	}
	check := s.checkDrugs
	if kind == Udyam {
		check = s.checkUdyam
	}
	if !se.busy.TryLock() { // never the same number submitted twice to the official site
		return Result{Result: "unavailable"}
	}
	defer se.busy.Unlock()
	ctx, cancel := context.WithTimeout(ctx, visitLimit)
	defer cancel()
	r, err := check(ctx, se, number, code)
	if err != nil {
		slog.Warn("lookup: check", "kind", kind, "err", err)
		s.end(id)
		return Result{Result: "unavailable"}
	}
	if r.Result != "wrong_code" {
		s.end(id)
		return r
	}
	if r.Picture, err = s.picture(ctx, se); err != nil {
		s.end(id)
		return Result{Result: "unavailable"}
	}
	return r
}

// Routes: POST /{kind}/start, /{kind}/again and /{kind}/check, all JSON; kind is drug-licence or udyam.
func (s *Service) Handler() http.Handler {
	type in struct {
		ID     string `json:"id"`
		Number string `json:"number"`
		Code   string `json:"code"`
	}
	send := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	// read answers for an unknown kind or a bad body itself
	read := func(w http.ResponseWriter, r *http.Request, body *in) (string, bool) {
		kind := r.PathValue("kind")
		if numberRe[kind] == nil {
			send(w, http.StatusNotFound, map[string]string{"error": "not found"})
			return "", false
		}
		// Our page always says JSON. A form on another website cannot, so it cannot make a
		// visitor's browser open visits to the official sites through us.
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			send(w, http.StatusUnsupportedMediaType, map[string]string{"error": "send JSON"})
			return "", false
		}
		if body == nil {
			return kind, true
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(body); err != nil {
			send(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
			return "", false
		}
		body.Number, body.Code = strings.TrimSpace(body.Number), strings.TrimSpace(body.Code)
		return kind, true
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /{kind}/start", func(w http.ResponseWriter, r *http.Request) {
		kind, ok := read(w, r, nil)
		if !ok {
			return
		}
		id, pic, err := s.Start(r.Context(), kind)
		if err != nil {
			slog.Warn("lookup: start", "kind", kind, "err", err)
			send(w, http.StatusOK, Result{Result: "unavailable"})
			return
		}
		send(w, http.StatusOK, map[string]string{"id": id, "picture": pic})
	})
	mux.HandleFunc("POST /{kind}/again", func(w http.ResponseWriter, r *http.Request) {
		var body in
		if kind, ok := read(w, r, &body); ok {
			send(w, http.StatusOK, s.Again(r.Context(), kind, body.ID))
		}
	})
	mux.HandleFunc("POST /{kind}/check", func(w http.ResponseWriter, r *http.Request) {
		var body in
		kind, ok := read(w, r, &body)
		if !ok {
			return
		}
		if kind == Udyam {
			body.Number = strings.ToUpper(body.Number)
		}
		if !numberRe[kind].MatchString(body.Number) {
			send(w, http.StatusBadRequest, map[string]string{"error": "number"})
			return
		}
		if !codeRe.MatchString(body.Code) {
			send(w, http.StatusBadRequest, map[string]string{"error": "code"})
			return
		}
		send(w, http.StatusOK, s.Check(r.Context(), kind, body.ID, body.Number, body.Code))
	})
	return mux
}
