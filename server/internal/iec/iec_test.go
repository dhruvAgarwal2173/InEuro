package iec

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const asText = `<html><head><title>x</title></head><body><script>var a = "IEC Status";</script>
<div class="row"><div class="col"><label>IEC Number : </label></div><div class="col"><span>ABCDE1234F</span></div></div>
<div><label>IEC Issuance Date</label><p>12/03/2019</p><label>IEC Status</label><p> Valid </p><label>DEL Status</label><p>N</p>
<label>IEC Cancelled Date</label><p></p><label>IEC Suspended Date</label><p></p><label>Firm Name</label><p>ACME COIR &amp; CO</p><label>Address</label><p>1 Road</p></div></body></html>`

const asBoxes = `<form><input type="hidden" id="x" value="9"/><table><tr><td>IEC Status</td><td><input type="text" readonly value="Suspended"></td>
<td>DEL Status</td><td><input value="Y"></td><td>Firm Name</td><td><input class="f" value="ACME COIR"></td></tr></table></form>`

func TestReadsTheResultPage(t *testing.T) {
	r := Read(asText)
	if r.Result != "found" || r.Status != "Valid" || !r.Active || r.DEL != "N" || r.Firm != "ACME COIR & CO" || r.Issued != "12/03/2019" || r.Cancelled != "" {
		t.Fatalf("text layout: %+v", r)
	}
	r = Read(asBoxes)
	if r.Result != "found" || r.Status != "Suspended" || r.Active || r.DEL != "Y" || r.Firm != "ACME COIR" {
		t.Fatalf("form layout: %+v", r)
	}
	if r := Read(`<p>IEC Status : Valid</p><p>Firm Name: ACME</p>`); r.Status != "Valid" || r.Firm != "ACME" {
		t.Fatalf("one-piece layout: %+v", r)
	}
}

func TestReadsDGFTsFailureFlag(t *testing.T) {
	for flag, want := range map[string]string{"1": "wrong_code", "2": "not_found", "3": "unavailable"} {
		if r := Read(`<input type="hidden" id="crmCustResultSet" value="` + flag + `" />`); r.Result != want {
			t.Errorf("flag %s: got %s, want %s", flag, r.Result, want)
		}
	}
	if r := Read("<html><body>Welcome</body></html>"); r.Result != "unreadable" {
		t.Errorf("unknown page: %+v", r)
	}
}

// A stand-in for DGFT's site: the whole visit, with a wrong picture code first.
func TestAVisitThroughThePublicForm(t *testing.T) {
	var sent []string
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/CP/":
			http.SetCookie(w, &http.Cookie{Name: "JSESSIONID", Value: "s1", Path: "/"})
			w.Write([]byte(`<meta name="_csrf" content="tok-1" />`))
		case r.URL.Path == "/CP/SimpleCaptcha":
			w.Write([]byte("\x89PNG\r\n\x1a\nxxxx"))
		case r.URL.Query().Get("actionVal") == "commonCaptcha":
			w.Write([]byte("<div></div>"))
		case r.URL.Query().Get("actionVal") == "viewAnonymousIEC":
			c, _ := r.Cookie("JSESSIONID")
			if c == nil || c.Value != "s1" || r.URL.Query().Get("_csrf") != "tok-1" {
				t.Errorf("cookie or token not sent back")
			}
			r.ParseForm()
			sent = append(sent, r.PostForm.Get("panNumber")+"|"+r.PostForm.Get("entityName"))
			if r.PostForm.Get("captcha_val") != "ab12" {
				w.Write([]byte(`<input type="hidden" id="crmCustResultSet" value="1" />`))
				return
			}
			w.Write([]byte(asText))
		}
	}))
	defer site.Close()
	s := New("", "")
	s.Site = site.URL + "/CP"
	id, pic, err := s.Start(context.Background())
	if err != nil || !strings.HasPrefix(pic, "data:image/png;base64,") {
		t.Fatalf("start: %v %q", err, pic)
	}
	if r := s.Check(context.Background(), id, "abcde1234f", "ACM", "zzzz"); r.Result != "wrong_code" || r.Picture == "" {
		t.Fatalf("wrong code: %+v", r)
	}
	if r := s.Check(context.Background(), id, "abcde1234f", "ACM", "ab12"); r.Result != "found" || !r.Active {
		t.Fatalf("right code: %+v", r)
	}
	if sent[1] != "ABCDE1234F|ACM" {
		t.Errorf("sent %q", sent[1])
	}
	if r := s.Check(context.Background(), id, "abcde1234f", "ACM", "ab12"); r.Result != "expired" {
		t.Errorf("a finished visit can be reused: %+v", r)
	}
}

func TestTheOfficialAPI(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-APISETU-APIKEY") != "k" || r.Header.Get("X-APISETU-CLIENTID") != "c" {
			w.WriteHeader(401)
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/ABCDE1234F") {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte(`{"entityName":"ACME","iecStatus":0,"iecIssueDate":"2019-03-12"}`))
	}))
	defer api.Close()
	s := New("k", "c")
	s.Setu = api.URL + "/dgft/v1/iec/"
	if r := s.CheckDirect(context.Background(), "abcde1234f"); r.Result != "found" || !r.Active || r.Firm != "ACME" {
		t.Fatalf("%+v", r)
	}
	if r := s.CheckDirect(context.Background(), "ZZZZZ0000Z"); r.Result != "not_found" {
		t.Fatalf("%+v", r)
	}
}
