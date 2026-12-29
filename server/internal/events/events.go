// Package events receives usage events from the web app.
// It stores no free text: every field is validated against a fixed shape, and anything
// unexpected is dropped rather than stored. Beside each event it stores which visitor sent it
// (the cookie id), their network address, the kind of device and the country, as
// internal/visitor decides: none of them for a browser that asks not to be tracked, when the
// page says the visitor did not agree, or when the administrator has switched it off.
package events

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"sarvam-hackathon26/server/internal/visitor"
)

// Names is the complete set of events the app may send. Adding an event means adding it here.
var Names = map[string]bool{
	"page_view": true, "cta_clicked": true, "scheme_opened": true,
	"intake_started": true, "profile_confirmed": true, "results_viewed": true,
	"checklist_opened": true, "sheet_opened": true, "sheet_completed": true,
	"voice_started": true, "voice_failed": true, "voice_no_speech": true, "voice_retried": true, "switched_to_typing": true,
	"profile_field_corrected": true, "hs_code_changed": true,
	"field_copied": true, "step_done": true, "step_stuck": true,
	"question_asked": true, "answer_rated": true,
	"lookup_searched": true, "lookup_empty": true, // a product-list search was made / found nothing (the text typed is never sent)
}

// Props that may accompany an event: timings as numbers, short identifiers as strings.
var numberProps = map[string]bool{"ttfb_ms": true, "fcp_ms": true, "lcp_ms": true, "dcl_ms": true, "load_ms": true, "first_word_ms": true, "rating": true}
var labelProps = map[string]bool{"slug": true, "id": true, "field": true, "form": true, "topic": true}

var (
	reSID    = regexp.MustCompile(`^[A-Za-z0-9_-]{6,40}$`)
	reLang   = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z]{2})?$`)
	reLabel  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,59}$`)
	reScreen = regexp.MustCompile(`^/[A-Za-z0-9/._\[\]-]{0,119}$`)
	devices  = map[string]bool{"mobile": true, "tablet": true, "desktop": true}
	conns    = map[string]bool{"": true, "slow-2g": true, "2g": true, "3g": true, "4g": true}
)

type Batch struct {
	SID    string  `json:"sid"`
	Lang   string  `json:"lang"`
	App    string  `json:"app"`
	Device string  `json:"device"`
	Conn   string  `json:"conn"`
	Events []Event `json:"events"`
	// Client is what only the browser knows about the device: screen and window size, memory, time zone.
	Client *visitor.Hints `json:"client,omitempty"`
	// Consent, when the page sends false, stores the events with nothing that identifies the visitor.
	Consent *bool `json:"consent,omitempty"`
}

type Event struct {
	Name   string         `json:"name"`
	Screen string         `json:"screen"`
	Step   string         `json:"step"`
	TS     int64          `json:"ts"` // milliseconds since epoch, from the device
	DurMS  int64          `json:"dur_ms"`
	Props  map[string]any `json:"props"`
}

// Row is a validated event ready to store.
type Row struct {
	SID, Lang, App, Device, Conn, Name, Screen, Step string
	TS                                               time.Time
	DurMS                                            int
	Props                                            []byte
}

// Clean validates a batch and returns only the events that fit the allowed shape.
// ok is false when the batch envelope itself is invalid.
func Clean(b Batch, now time.Time) (rows []Row, ok bool) {
	if !reSID.MatchString(b.SID) || !devices[b.Device] || !conns[b.Conn] || len(b.Events) == 0 || len(b.Events) > 50 {
		return nil, false
	}
	if b.Lang != "" && !reLang.MatchString(b.Lang) {
		return nil, false
	}
	if len(b.App) > 16 || (b.App != "" && !reLabel.MatchString(b.App)) {
		return nil, false
	}
	for _, e := range b.Events {
		if !Names[e.Name] {
			continue
		}
		screen := e.Screen
		if i := strings.IndexAny(screen, "?#"); i >= 0 { // never keep query strings or fragments
			screen = screen[:i]
		}
		if screen != "" && !reScreen.MatchString(screen) {
			continue
		}
		if e.Step != "" && !reLabel.MatchString(e.Step) {
			continue
		}
		ts := time.UnixMilli(e.TS)
		if ts.Before(now.Add(-24*time.Hour)) || ts.After(now.Add(5*time.Minute)) {
			ts = now // device clock is off; the event is still worth keeping
		}
		dur := e.DurMS
		if dur < 0 || dur > 3_600_000 {
			dur = 0
		}
		props := map[string]any{}
		for k, v := range e.Props {
			switch {
			case numberProps[k]:
				if n, isNum := v.(float64); isNum && n >= 0 && n < 3_600_000 {
					props[k] = int64(n)
				}
			case labelProps[k]:
				if s, isStr := v.(string); isStr && reLabel.MatchString(s) {
					props[k] = s
				}
			}
		}
		pj, _ := json.Marshal(props)
		rows = append(rows, Row{b.SID, b.Lang, b.App, b.Device, b.Conn, e.Name, screen, e.Step, ts, int(dur), pj})
	}
	return rows, true
}

type copier interface {
	CopyFrom(ctx context.Context, table pgx.Identifier, cols []string, src pgx.CopyFromSource) (int64, error)
}

// Handler accepts POST /e. The body is JSON sent as text/plain by navigator.sendBeacon.
// who, when given, says which visitor sent the batch (visitor.Service.Analytics); it may set the
// visitor cookie, and it returns an empty Tag when the events are to be stored without one.
func Handler(db copier, who func(http.ResponseWriter, *http.Request, Batch) visitor.Tag) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Honour the browser's privacy signals even if the page sent the event anyway.
		if !visitor.MayDescribe(r) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		var b Batch
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&b); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		rows, ok := Clean(b, time.Now())
		if !ok {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if len(rows) > 0 {
			var tag visitor.Tag
			if who != nil {
				tag = who(w, r, b)
			}
			var id, addr any // NULL when the events are stored without the visitor
			if tag.Visitor != "" {
				id = tag.Visitor
				if tag.Addr.IsValid() {
					addr = tag.Addr
				}
			}
			src := pgx.CopyFromSlice(len(rows), func(i int) ([]any, error) {
				x := rows[i]
				return []any{x.SID, x.Lang, x.App, x.Device, x.Conn, x.Name, x.Screen, x.Step, x.TS, x.DurMS, x.Props, id, addr, tag.Device, tag.Country}, nil
			})
			cols := []string{"sid", "lang", "app", "device", "conn", "name", "screen", "step", "ts", "dur_ms", "props", "visitor", "addr", "device_class", "country"}
			if _, err := db.CopyFrom(r.Context(), pgx.Identifier{"analytics", "event"}, cols, src); err != nil {
				http.Error(w, "unavailable", http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
