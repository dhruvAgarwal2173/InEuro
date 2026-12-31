package lookup

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const jpeg = "\xff\xd8\xff\xe0\x00\x10JFIFxxxx"
const png = "\x89PNG\r\n\x1a\nxxxx"

func TestVeilIsThePagesOwnWrapping(t *testing.T) {
	// btoa(reverse(btoa("ab12"))) worked by hand: btoa("ab12") = "YWIxMg==", reversed "==gMxIWY"
	if got, want := veil("ab12"), base64.StdEncoding.EncodeToString([]byte("==gMxIWY")); got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

// ---- reading answers ----

const drugTable = `<form><legend>Licence Details</legend><span style="color: #db3a09"> </span>
<table><thead><tr><th>Firm Name</th><th>Licence Number</th><th>Licence Type</th><th>Valid Upto</th><th>Status</th></tr></thead>
<tbody><tr><td>ACME PHARMA &amp; CO</td><td>GJ-25-123</td><td>Form 25</td><td>31-12-2028</td><td> Active </td></tr></tbody></table>
<input type="hidden" name="_csrf" value="t"/></form><footer>Status: fine</footer>`

const drugPairs = `<legend>Licence Details</legend><div><label>Name of Firm :</label><span>ACME PHARMA</span>
<label>Licence No.</label><input readonly value="GJ-25-123"><p>Licence Status: Suspended</p><label>Expiry Date</label><p>01/02/2027</p>
<label>Address</label><p>1 Road</p></div></form>`

func TestReadsADrugLicenceAnswer(t *testing.T) {
	r := ReadDrugs(drugTable)
	if r.Result != "found" || r.Name != "ACME PHARMA & CO" || r.Number != "GJ-25-123" || r.Type != "Form 25" || r.Valid != "31-12-2028" || r.Status != "Active" {
		t.Fatalf("table layout: %+v", r)
	}
	r = ReadDrugs(drugPairs)
	if r.Result != "found" || r.Name != "ACME PHARMA" || r.Number != "GJ-25-123" || r.Status != "Suspended" || r.Valid != "01/02/2027" {
		t.Fatalf("label layout: %+v", r)
	}
	for said, want := range map[string]string{
		"No Record Found":               "not_found",
		"Licence number does not exist": "not_found",
		"Invalid Captcha":               "wrong_code",
		"Something else entirely":       "unreadable",
		" ":                             "unreadable",
		"<script>alert('Status: Active')</script>": "unreadable",
	} {
		if r := ReadDrugs(`<legend>Licence Details</legend><span style="color: #db3a09">` + said + `</span></form>`); r.Result != want {
			t.Errorf("%q: got %s, want %s", said, r.Result, want)
		}
	}
	// the page as it is before anything is submitted, and a page that is not the form at all
	if r := ReadDrugs(fixture(t, "ondls.html")); r.Result != "unreadable" {
		t.Errorf("empty form: %+v", r)
	}
	if r := ReadDrugs("<html><body>Status: Active. Firm Name: X</body></html>"); r.Result != "unreadable" {
		t.Errorf("another page: %+v", r)
	}
}

func TestAnEmptyCellIsNotFilledFromTheNextRow(t *testing.T) {
	r := ReadDrugs(`<legend>Licence Details</legend><table><tr><th>Firm Name</th><th>Status</th></tr><tr><td>ACME</td><td></td></tr></table><p>Page 1</p>`)
	if r.Result != "found" || r.Name != "ACME" || r.Status != "" {
		t.Fatalf("%+v", r)
	}
}

func udyamSays(said string) string {
	return `<form><input type="hidden" name="__VIEWSTATE" value="v2" /><label>Udyam Registration Number</label>
<input name="ctl00$ContentPlaceHolder1$txtUdyamNo" type="text" /><span style="display:none;">Required</span>
<li> Enter valid Verification Code as given in Captcha Image.</li>
<span id="ctl00_ContentPlaceHolder1_lblMessage" style="color:Red;">` + said + `</span><span id="ctl00_ContentPlaceHolder1_Label1" style="color:Red;"></span></form>`
}

const udyamFound = `<form><input type="hidden" name="__VIEWSTATE" value="v3" /><table>
<tr><td>Udyam Registration Number</td><td><span id="l1">UDYAM-GJ-01-0001234</span></td></tr>
<tr><td>Name of Enterprise</td><td><span>M/S ACME COIR</span></td></tr><tr><td>Type of Enterprise</td><td>MICRO</td></tr>
<tr><td>Date of Udyam Registration</td><td>12/03/2021</td></tr><tr><td>Mobile</td><td>98*****210</td></tr></table></form>`

func TestReadsAUdyamAnswer(t *testing.T) {
	r := ReadUdyam(udyamFound)
	if r.Result != "found" || r.Name != "M/S ACME COIR" || r.Number != "UDYAM-GJ-01-0001234" || r.Type != "MICRO" || r.Issued != "12/03/2021" {
		t.Fatalf("%+v", r)
	}
	if b, _ := json.Marshal(r); strings.Contains(string(b), "98") {
		t.Errorf("a label outside the list was read: %s", b)
	}
	for said, want := range map[string]string{
		"Please enter valid verification code": "wrong_code",
		"Invalid Captcha":                      "wrong_code",
		"Udyam Registration Number not found":  "not_found",
		"Record does not exist":                "not_found",
		"":                                     "unreadable",
		"Service under maintenance":            "unreadable",
	} {
		if r := ReadUdyam(udyamSays(said)); r.Result != want {
			t.Errorf("%q: got %s, want %s", said, r.Result, want)
		}
	}
	if r := ReadUdyam(`<script>alert('Incorrect Verification Code');</script>` + udyamSays("")); r.Result != "wrong_code" {
		t.Errorf("message in an alert: %+v", r)
	}
	if r := ReadUdyam(fixture(t, "udyam.html")); r.Result != "unreadable" {
		t.Errorf("empty form: %+v", r)
	}
}

// ---- whole visits, against stand-ins for the two sites ----

func TestADrugLicenceVisit(t *testing.T) {
	page := fixture(t, "ondls.html")
	const token = "ed3ce1b6-c98c-46d5-937b-faa69a3f110f" // the one in the saved page
	var asked, submitted []string
	pictures := 0
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/SFDA/third-part-licence-verification.html" || r.Method != http.MethodGet {
			if c, _ := r.Cookie("JSESSIONID"); c == nil || c.Value != "s1" {
				t.Errorf("%s: session cookie not sent back", r.URL.Path)
			}
		}
		switch r.URL.Path {
		case "/SFDA/third-part-licence-verification.html":
			if r.Method == http.MethodGet {
				http.SetCookie(w, &http.Cookie{Name: "JSESSIONID", Value: "s1", Path: "/"})
				w.Write([]byte(page))
				return
			}
			r.ParseForm()
			if r.PostForm.Get("_csrf") != token || len(r.PostForm) != 3 {
				t.Errorf("form sent: %v", r.PostForm)
			}
			submitted = append(submitted, r.PostForm.Get("licenceNumber")+"|"+r.PostForm.Get("j_captcha_response"))
			if r.PostForm.Get("licenceNumber") == "NONE-1" {
				w.Write([]byte(strings.Replace(page, `<span style="color: #db3a09;font-size: 1.1em"> </span>`, `<span style="color: #db3a09;font-size: 1.1em">No Record Found</span>`, 1)))
				return
			}
			w.Write([]byte(strings.Replace(page, "<!-- start for table	 -->", drugTable[strings.Index(drugTable, "<table>"):strings.Index(drugTable, "<input")], 1)))
		case "/SFDA/jcaptcha.jpg":
			pictures++
			w.Write([]byte(jpeg))
		case "/SFDA/AppJCaptcha":
			if r.Header.Get("X-CSRF-TOKEN") != token || r.Method != http.MethodPost {
				t.Errorf("picture-code check without the token header")
			}
			raw := new(bytes.Buffer)
			raw.ReadFrom(r.Body)
			asked = append(asked, raw.String())
			switch raw.String() {
			case "jcaptcha=" + veil("ab12"):
				w.Write([]byte(base64.StdEncoding.EncodeToString([]byte(veil("This is a truevalue") + veil("ab12")))))
			case "jcaptcha=" + veil("odd1"):
				w.Write([]byte("<html>maintenance</html>"))
			default:
				w.Write([]byte(veil("This is a falsevalue")))
			}
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	}))
	defer site.Close()
	s := New()
	s.Drugs = site.URL + "/SFDA"
	ctx := context.Background()

	id, pic, err := s.Start(ctx, DrugLicence)
	if err != nil || !strings.HasPrefix(pic, "data:image/jpeg;base64,") {
		t.Fatalf("start: %v %q", err, pic)
	}
	if r := s.Again(ctx, DrugLicence, id); r.Result != "again" || r.Picture == "" || pictures != 2 {
		t.Fatalf("again: %+v", r)
	}
	if r := s.Check(ctx, Udyam, id, "UDYAM-GJ-01-0001234", "ab12"); r.Result != "expired" {
		t.Fatalf("a visit to one site was used for the other: %+v", r)
	}
	if id, _, err = s.Start(ctx, DrugLicence); err != nil {
		t.Fatal(err)
	}
	if r := s.Check(ctx, DrugLicence, id, "GJ-25-123", "zzzz"); r.Result != "wrong_code" || r.Picture == "" {
		t.Fatalf("wrong code: %+v", r)
	}
	if len(submitted) != 0 {
		t.Fatalf("the form was submitted with a wrong picture code")
	}
	r := s.Check(ctx, DrugLicence, id, "GJ-25-123", "ab12")
	if r.Result != "found" || r.Name != "ACME PHARMA & CO" || r.Status != "Active" || r.Valid != "31-12-2028" {
		t.Fatalf("right code: %+v", r)
	}
	if len(submitted) != 1 || submitted[0] != "GJ-25-123|ab12" {
		t.Errorf("submitted %q", submitted)
	}
	if r := s.Check(ctx, DrugLicence, id, "GJ-25-123", "ab12"); r.Result != "expired" {
		t.Errorf("a finished visit can be reused: %+v", r)
	}

	id, _, _ = s.Start(ctx, DrugLicence)
	if r := s.Check(ctx, DrugLicence, id, "NONE-1", "ab12"); r.Result != "not_found" {
		t.Fatalf("not found: %+v", r)
	}
	id, _, _ = s.Start(ctx, DrugLicence)
	if r := s.Check(ctx, DrugLicence, id, "GJ-25-123", "odd1"); r.Result != "unreadable" || len(submitted) != 2 {
		t.Fatalf("an answer we do not know: %+v, submitted %d", r, len(submitted))
	}
}

func TestAUdyamVisit(t *testing.T) {
	page := fixture(t, "udyam.html")
	var forms []map[string]string
	state := "dmlld3N0YXRlLTE=" // the hidden state in the fixture
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _ := r.Cookie("ASP.NET_SessionId")
		switch r.URL.Path {
		case "/Default.aspx":
			http.SetCookie(w, &http.Cookie{Name: "ASP.NET_SessionId", Value: "u1", Path: "/"})
			w.Write([]byte("<html>home</html>"))
		case "/Udyam_Verify.aspx":
			if c == nil || c.Value != "u1" || !strings.HasSuffix(r.Header.Get("Referer"), ".aspx") {
				http.Redirect(w, r, "/Default.aspx", http.StatusFound) // as the real site does to a cold visitor
				return
			}
			if r.Method == http.MethodGet {
				w.Write([]byte(page))
				return
			}
			r.ParseForm()
			sent := map[string]string{}
			for k := range r.PostForm {
				sent[k] = r.PostForm.Get(k)
			}
			forms = append(forms, sent)
			if sent["__VIEWSTATE"] != state {
				t.Errorf("hidden state sent %q, want %q", sent["__VIEWSTATE"], state)
			}
			switch {
			case sent["ctl00$ContentPlaceHolder1$txtCaptcha"] != "ab12":
				state = "v2"
				w.Write([]byte(udyamSays("Please enter valid verification code")))
			case sent["ctl00$ContentPlaceHolder1$txtUdyamNo"] == "UDYAM-ZZ-00-0000000":
				w.Write([]byte(udyamSays("Udyam Registration Number not found")))
			default:
				w.Write([]byte(udyamFound))
			}
		case "/CaptchaControl.aspx":
			if c == nil {
				t.Errorf("picture asked for without the session")
			}
			w.Write([]byte(png))
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	}))
	defer site.Close()
	s := New()
	s.Udyam = site.URL
	ctx := context.Background()

	id, pic, err := s.Start(ctx, Udyam)
	if err != nil || !strings.HasPrefix(pic, "data:image/png;base64,") {
		t.Fatalf("start: %v %q", err, pic)
	}
	if r := s.Check(ctx, Udyam, id, "UDYAM-GJ-01-0001234", "zzzz"); r.Result != "wrong_code" || r.Picture == "" {
		t.Fatalf("wrong code: %+v", r)
	}
	r := s.Check(ctx, Udyam, id, "UDYAM-GJ-01-0001234", "ab12")
	if r.Result != "found" || r.Name != "M/S ACME COIR" || r.Type != "MICRO" {
		t.Fatalf("right code: %+v", r)
	}
	want := map[string]string{
		"__EVENTTARGET": "", "__EVENTARGUMENT": "", "__VIEWSTATE": "v2", "__VIEWSTATEGENERATOR": "", "__VIEWSTATEENCRYPTED": "",
		"ctl00$ContentPlaceHolder1$hdnSetPassword": "", "ctl00$ContentPlaceHolder1$txtUdyamNo": "UDYAM-GJ-01-0001234",
		"ctl00$ContentPlaceHolder1$txtCaptcha": "ab12", "ctl00$ContentPlaceHolder1$btnVerify": "Verify",
	}
	first := forms[0]
	if len(first) != len(want) || first["__VIEWSTATEGENERATOR"] != "953070DD" || first["ctl00$ContentPlaceHolder1$btnVerify"] != "Verify" {
		t.Errorf("first form: %v", first)
	}
	for k := range want {
		if _, ok := first[k]; !ok {
			t.Errorf("first form lacks %s", k)
		}
	}
	if forms[1]["__VIEWSTATE"] != "v2" || forms[1]["ctl00$ContentPlaceHolder1$txtUdyamNo"] != "UDYAM-GJ-01-0001234" {
		t.Errorf("second form: %v", forms[1])
	}
	if r := s.Check(ctx, Udyam, id, "UDYAM-GJ-01-0001234", "ab12"); r.Result != "expired" {
		t.Errorf("a finished visit can be reused: %+v", r)
	}
	state = "dmlld3N0YXRlLTE="
	id, _, _ = s.Start(ctx, Udyam)
	if r := s.Check(ctx, Udyam, id, "UDYAM-ZZ-00-0000000", "ab12"); r.Result != "not_found" {
		t.Fatalf("not found: %+v", r)
	}
}

func TestASiteThatIsDownOrChanged(t *testing.T) {
	mode := "down"
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case mode == "down":
			w.WriteHeader(http.StatusServiceUnavailable)
		case mode == "changed":
			w.Write([]byte("<html>A new website</html>"))
		case strings.Contains(r.URL.Path, "aptcha"): // mode "no picture"
			w.Write([]byte("<html>login</html>"))
		case strings.HasPrefix(r.URL.Path, "/SFDA"):
			w.Write([]byte(fixture(t, "ondls.html")))
		default:
			w.Write([]byte(fixture(t, "udyam.html")))
		}
	}))
	defer site.Close()
	s := New()
	s.Drugs, s.Udyam = site.URL+"/SFDA", site.URL
	h := s.Handler()
	for _, mode = range []string{"down", "changed", "no picture"} {
		for _, kind := range []string{DrugLicence, Udyam} {
			if _, _, err := s.Start(context.Background(), kind); err == nil {
				t.Errorf("%s, %s: a visit was started", mode, kind)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, asJSON(httptest.NewRequest(http.MethodPost, "/"+kind+"/start", nil)))
			if w.Code != 200 || !strings.Contains(w.Body.String(), `"unavailable"`) {
				t.Errorf("%s, %s: %d %s", mode, kind, w.Code, w.Body)
			}
		}
	}
	if len(s.sessions) != 0 {
		t.Errorf("%d visits kept", len(s.sessions))
	}
	// the site goes down in the middle of a visit
	mode = "up"
	site2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case mode == "down":
			w.WriteHeader(http.StatusBadGateway)
		case r.URL.Path == "/SFDA/jcaptcha.jpg":
			w.Write([]byte(jpeg))
		default:
			w.Write([]byte(fixture(t, "ondls.html")))
		}
	}))
	defer site2.Close()
	s.Drugs = site2.URL + "/SFDA"
	id, _, err := s.Start(context.Background(), DrugLicence)
	if err != nil {
		t.Fatal(err)
	}
	mode = "down"
	if r := s.Again(context.Background(), DrugLicence, id); r.Result != "unavailable" {
		t.Errorf("again: %+v", r)
	}
	if r := s.Check(context.Background(), DrugLicence, id, "GJ-25-123", "ab12"); r.Result != "unavailable" {
		t.Errorf("check: %+v", r)
	}
}

func TestTheRoutesRefuseWhatTheSitesWouldNotTake(t *testing.T) {
	h := New().Handler() // nothing here may reach a site: every request is refused first
	post := func(path, body string) (int, string) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, asJSON(httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))))
		return w.Code, w.Body.String()
	}
	for _, c := range []struct {
		path, body string
		code       int
		says       string
	}{
		{"/gst/start", `{}`, 404, ""},
		{"/udyam/check", `{"id":"x","number":"UDYAM-GJ-01-123","code":"ab12"}`, 400, "number"},
		{"/udyam/check", `{"id":"x","number":"ABCDE-GJ-01-0001234","code":"ab12"}`, 400, "number"},
		{"/drug-licence/check", `{"id":"x","number":"<script>","code":"ab12"}`, 400, "number"},
		{"/drug-licence/check", `{"id":"x","number":"GJ/25/123","code":"ab12"}`, 400, "number"}, // the official page refuses a slash too
		{"/drug-licence/check", `{"id":"x","number":"GJ-25-123","code":"a b"}`, 400, "code"},
		{"/drug-licence/check", `{"id":"x","number":"GJ-25-123","code":""}`, 400, "code"},
		{"/drug-licence/check", `not json`, 400, "bad request"},
		{"/drug-licence/check", `{"id":"` + strings.Repeat("x", 3000) + `"}`, 400, "bad request"},
		{"/udyam/check", `{"id":"nobody","number":" udyam-gj-01-0001234 ","code":"ab12"}`, 200, "expired"},
		{"/drug-licence/again", `{"id":"nobody"}`, 200, "expired"},
	} {
		if code, body := post(c.path, c.body); code != c.code || !strings.Contains(body, c.says) {
			t.Errorf("%s %s: got %d %s", c.path, c.body, code, body)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/udyam/start", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET: %d", w.Code)
	}
}

func TestNoMoreVisitsThanTheLimit(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/SFDA/jcaptcha.jpg" {
			w.Write([]byte(jpeg))
			return
		}
		w.Write([]byte(fixture(t, "ondls.html")))
	}))
	defer site.Close()
	s := New()
	s.Drugs = site.URL + "/SFDA"
	for i := 0; i < maxSessions; i++ {
		s.sessions[string(rune(i))] = &session{kind: Udyam, made: time.Now()}
	}
	if _, _, err := s.Start(context.Background(), DrugLicence); err == nil {
		t.Fatal("a visit was started over the limit")
	}
	for _, se := range s.sessions {
		se.made = time.Now().Add(-sessionLife - time.Second)
	}
	if _, _, err := s.Start(context.Background(), DrugLicence); err != nil || len(s.sessions) != 1 {
		t.Fatalf("old visits were not cleared: %v, %d kept", err, len(s.sessions))
	}
}

// With LOOKUP_LIVE=1: the two real sites still serve the form and a picture. Only pages and
// pictures are fetched; nothing is submitted.
func TestLiveSitesServeTheFormAndAPicture(t *testing.T) {
	if os.Getenv("LOOKUP_LIVE") == "" {
		t.Skip("set LOOKUP_LIVE=1 to fetch the two official pages")
	}
	s := New()
	for _, kind := range []string{DrugLicence, Udyam} {
		id, pic, err := s.Start(context.Background(), kind)
		if err != nil {
			t.Errorf("%s: %v", kind, err)
			continue
		}
		r := s.Again(context.Background(), kind, id)
		if r.Result != "again" || r.Picture == pic {
			t.Errorf("%s: a second picture: %s, same as the first: %v", kind, r.Result, r.Picture == pic)
		}
		t.Logf("%s: picture of %d characters, then a different one of %d", kind, len(pic), len(r.Picture))
	}
}

func asJSON(r *http.Request) *http.Request {
	r.Header.Set("Content-Type", "application/json")
	return r
}

func TestAPostThatIsNotJSONIsRefusedBeforeAnythingIsFetched(t *testing.T) {
	hits := 0
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++ }))
	defer site.Close()
	s := New()
	s.Drugs, s.Udyam = site.URL, site.URL
	for _, kind := range []string{DrugLicence, Udyam} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/"+kind+"/start", strings.NewReader("a=b"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded") // what a form on another website sends
		s.Handler().ServeHTTP(w, r)
		if w.Code != http.StatusUnsupportedMediaType {
			t.Errorf("%s: %d", kind, w.Code)
		}
	}
	if hits != 0 {
		t.Errorf("the official site was asked %d times", hits)
	}
}

func TestOnlySoManyVisitsAreAdmittedAMinute(t *testing.T) {
	s := New()
	for i := 0; i < maxOpenedPerMinute; i++ {
		if !s.admit() {
			t.Fatalf("visit %d was refused", i+1)
		}
	}
	if s.admit() {
		t.Error("one more than the limit was admitted")
	}
	s.window = s.window.Add(-2 * time.Minute)
	if !s.admit() {
		t.Error("a new minute should admit again")
	}
}

func TestALongPageIsNeverReadAsNoRecord(t *testing.T) {
	if r := fromMessage("No record found for this licence number."); r.Result != "not_found" {
		t.Errorf("a short line: %+v", r)
	}
	long := "Firm Name of Holder ABC Pharma Category Retail Current State Not Valid " + strings.Repeat("Address line of the premises. ", 8)
	if r := fromMessage(long); r.Result != "unreadable" {
		t.Errorf("a long page: %+v", r)
	}
}

func TestAnOversizedPictureIsRefused(t *testing.T) {
	big := append([]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0}, make([]byte, maxPicture)...)
	if _, err := asPicture(big); err == nil {
		t.Error("accepted")
	}
}

func TestAShortLineThatOnlySaysIncorrectIsNotReadAsNoRecord(t *testing.T) {
	// Udyam has no separate check of the picture code: "Incorrect code" must not become "no record under this number".
	for said, want := range map[string]string{
		"Incorrect code.":              "unreadable",
		"Invalid input":                "unreadable",
		"Invalid Udyam number":         "not_found",
		"Please enter valid captcha":   "wrong_code",
		"Incorrect verification code.": "wrong_code",
		"No record found":              "not_found",
	} {
		if got := fromMessage(said).Result; got != want {
			t.Errorf("%q: got %s, want %s", said, got, want)
		}
	}
}
