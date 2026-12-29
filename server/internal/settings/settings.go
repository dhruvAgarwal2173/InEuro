// Package settings holds the few values an administrator can change while the app runs.
// Each has a default in code, so an empty table (or a database that cannot be reached) still
// gives a working app.
package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Setting describes one value: what it is for and what may be stored.
type Setting struct {
	Key     string `json:"key"`
	About   string `json:"about"`
	Default int    `json:"default"`
	Min     int    `json:"min"`
	Max     int    `json:"max"`
	Off     bool   `json:"zero_turns_it_off"` // 0 is allowed as well and switches the feature off
	// Private settings are for the administrator only: GET /v1/settings leaves them out.
	Private bool `json:"private,omitempty"`
}

// All lists every setting. Those not marked Private are served to every visitor's browser.
// Other packages add their own with Register (the spending caps and prices: internal/budget;
// what is kept about visitors and for how long: internal/visitor).
var All = []Setting{
	{
		Key:     "voice_silence_ms",
		About:   "Voice input: how long the speaker must be quiet, in milliseconds, before the recording stops by itself. 0 turns this off, so the speaker always taps stop.",
		Default: 2000, Min: 800, Max: 8000, Off: true,
	},
	{
		Key:     "voice_no_speech_ms",
		About:   "Voice input: if nobody has spoken this many milliseconds after recording starts, it stops and nothing is sent. 0 turns this off.",
		Default: 8000, Min: 3000, Max: 25000, Off: true,
	},
}

// Register adds settings owned by another package. Call it from that package's init only.
func Register(more ...Setting) {
	for _, m := range more {
		if _, taken := find(m.Key); taken {
			panic("settings: " + m.Key + " is registered twice")
		}
		All = append(All, m)
	}
}

func find(key string) (Setting, bool) {
	for _, s := range All {
		if s.Key == key {
			return s, true
		}
	}
	return Setting{}, false
}

// Check reports why a value cannot be stored, or nil.
func Check(key string, value int) error {
	s, ok := find(key)
	if !ok {
		return fmt.Errorf("there is no setting called %q", key)
	}
	if (value == 0 && s.Off) || (value >= s.Min && value <= s.Max) {
		return nil
	}
	if s.Off {
		return fmt.Errorf("%s must be 0 (off) or between %d and %d", key, s.Min, s.Max)
	}
	return fmt.Errorf("%s must be between %d and %d", key, s.Min, s.Max)
}

// Store reads and writes the settings, remembering them for a few seconds so that serving
// them to every page load does not mean a database query each time.
type Store struct {
	pool *pgxpool.Pool
	mu   sync.Mutex
	vals map[string]int
	at   time.Time
}

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Values returns every setting with its current value (the default where none is stored).
// The map is shared: read it, do not change it.
func (s *Store) Values(ctx context.Context) map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vals != nil && time.Since(s.at) < 15*time.Second {
		return s.vals
	}
	vals := map[string]int{}
	for _, d := range All {
		vals[d.Key] = d.Default
	}
	rows, err := s.pool.Query(ctx, `SELECT key, value FROM app.setting`)
	if err == nil {
		for rows.Next() {
			var key string
			var raw []byte
			var n int
			// a stored value that no longer passes the rules is ignored, not served
			if rows.Scan(&key, &raw) == nil && json.Unmarshal(raw, &n) == nil && Check(key, n) == nil {
				vals[key] = n
			}
		}
		rows.Close()
	}
	s.vals, s.at = vals, time.Now() // on an error the defaults are served and tried again shortly
	return vals
}

// Public returns the settings a visitor's browser may see.
func (s *Store) Public(ctx context.Context) map[string]int {
	vals := s.Values(ctx)
	out := make(map[string]int, len(vals))
	for _, d := range All {
		if !d.Private {
			out[d.Key] = vals[d.Key]
		}
	}
	return out
}

// Set stores a value after checking it.
func (s *Store) Set(ctx context.Context, key string, value int) error {
	if err := Check(key, value); err != nil {
		return err
	}
	raw, _ := json.Marshal(value)
	if _, err := s.pool.Exec(ctx, `INSERT INTO app.setting (key, value) VALUES ($1,$2)
ON CONFLICT (key) DO UPDATE SET value=$2, updated_at=now()`, key, raw); err != nil {
		return fmt.Errorf("could not save: %w", err)
	}
	s.mu.Lock()
	s.vals = nil
	s.mu.Unlock()
	return nil
}
