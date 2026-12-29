package events

import (
	"encoding/json"
	"testing"
	"time"
)

func TestCleanKeepsOnlyAllowedShape(t *testing.T) {
	now := time.Now()
	b := Batch{SID: "abc123XYZ", Lang: "hi", App: "0.1.0", Device: "mobile", Conn: "4g", Events: []Event{
		{Name: "page_view", Screen: "/en/schemes/?q=my secret search", TS: now.UnixMilli(),
			Props: map[string]any{"lcp_ms": 900.0, "email": "a@b.c", "slug": "Has Spaces"}},
		{Name: "made_up_event", Screen: "/en/", TS: now.UnixMilli()},
		{Name: "scheme_opened", Screen: "/en/schemes/trace/", TS: 1, Props: map[string]any{"slug": "trace"}},
	}}
	rows, ok := Clean(b, now)
	if !ok || len(rows) != 2 {
		t.Fatalf("ok=%v rows=%d, want 2 valid rows", ok, len(rows))
	}
	if rows[0].Screen != "/en/schemes/" {
		t.Errorf("query string kept: %q", rows[0].Screen)
	}
	var props map[string]any
	json.Unmarshal(rows[0].Props, &props)
	if len(props) != 1 || props["lcp_ms"] != 900.0 {
		t.Errorf("unexpected props stored: %v", props)
	}
	if !rows[1].TS.Equal(now) {
		t.Errorf("implausible device time should be replaced with server time")
	}
}

func TestCleanRejectsBadEnvelope(t *testing.T) {
	now := time.Now()
	ev := []Event{{Name: "page_view", Screen: "/en/", TS: now.UnixMilli()}}
	for name, b := range map[string]Batch{
		"sid with email":  {SID: "someone@example.com", Device: "mobile", Events: ev},
		"unknown device":  {SID: "abc123XYZ", Device: "fridge", Events: ev},
		"no events":       {SID: "abc123XYZ", Device: "mobile"},
		"too many events": {SID: "abc123XYZ", Device: "mobile", Events: make([]Event, 51)},
	} {
		if _, ok := Clean(b, now); ok {
			t.Errorf("%s: accepted", name)
		}
	}
}
