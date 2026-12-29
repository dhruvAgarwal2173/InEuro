// Package budget keeps the language service's bill bounded. Every call that costs money is
// estimated, checked against three caps before it is made, and written to a ledger after it
// succeeds:
//
//	one visitor (a browser, known by its signed cookie)   budget_visitor_credits        default 5, in total
//	one network address, per day                          budget_address_daily_credits  default 50
//	the whole site, per day                               budget_site_daily_credits     default 200
//
// All three are settings an administrator can change while the API runs; 0 turns a cap off.
// A day is a day in India (IST). The prices are in prices.go.
//
// How a request is counted. The route's middleware (Guard) refuses a request outright when a
// cap is already reached. Inside the request, each call to the language service first holds
// its estimated cost against all three caps (Meter.Reserve); a call that would go past a cap
// is not made. When the call returns, the hold becomes the real estimate (Settle) or is given
// back (Release). When the request ends, one ledger row is written with what it used. Holds
// are kept in this process's memory, so two requests arriving together cannot both spend the
// last credit; this is exact for ONE running API. With several, each could overrun a cap by
// what its own requests have in flight.
package budget

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"sync"
	"time"
)

// Who is spending: a visitor's cookie id (may be empty), their address and the kind of device.
type Who struct {
	Visitor string
	Addr    netip.Addr
	AddrKey string // what the per-address cap counts by; see visitor.AddrKey
	Device  string
}

// Entry is one ledger row: who, when, which route and how much. Never any text or audio.
type Entry struct {
	Who
	Day   string // YYYY-MM-DD in India
	Route string
	Micro int64
}

// Store is the ledger.
type Store interface {
	// Spent returns micro-credits already used: by this visitor in total, by this address on
	// this day, and by the whole site on this day. An empty visitor has spent nothing.
	Spent(ctx context.Context, visitor, addrKey, day string) (byVisitor, byAddress, bySite int64, err error)
	Add(ctx context.Context, e Entry) error
}

// Exhausted is the refusal when a cap is reached. Scope says which one.
type Exhausted struct {
	Scope   string    // "visitor", "address" or "site"
	RetryAt time.Time // when the cap starts again: the next midnight in India; zero for the visitor's own budget
}

func (e *Exhausted) Error() string { return "spending budget reached (" + e.Scope + ")" }

// ErrUnavailable means the ledger could not be read, so nothing paid is allowed.
var ErrUnavailable = errors.New("budget: the spending ledger is unavailable")

// ErrNoMeter means a paid call was attempted outside a metered request. It is refused: a call
// nobody counts is a hole in the budget.
var ErrNoMeter = errors.New("budget: paid call outside a metered request")

// India is the time zone the daily caps turn over in.
var India = time.FixedZone("IST", 5*3600+30*60)

// Budget checks and records spending. Make one with New and share it.
type Budget struct {
	store  Store
	config func(context.Context) map[string]int // the settings; nil means the defaults
	now    func() time.Time

	mu      sync.Mutex
	pending map[string]int64 // held or used by requests still running, by cap key
	spent   map[string]total // what the ledger says, remembered briefly
}

type total struct {
	micro int64
	at    time.Time
}

// How long a ledger total is trusted before it is read again. Totals change in memory as this
// process spends, so this only matters for changes made elsewhere (an administrator deleting a
// visitor's data, the retention job, a second API).
const remember = 30 * time.Second

func New(store Store, config func(context.Context) map[string]int) *Budget {
	return &Budget{store: store, config: config, now: time.Now, pending: map[string]int64{}, spent: map[string]total{}}
}

func (b *Budget) settings(ctx context.Context) map[string]int {
	if b.config != nil {
		return b.config(ctx)
	}
	return defaults()
}

// Limits returns the three caps as they are set now.
func (b *Budget) Limits(ctx context.Context) Limits { return limitsFrom(b.settings(ctx)) }

// Prices returns the price table as it is set now.
func (b *Budget) Prices(ctx context.Context) Prices { return pricesFrom(b.settings(ctx)) }

// Today is the current day in India, as the ledger writes it.
func (b *Budget) Today() string { return b.now().In(India).Format("2006-01-02") }

func (b *Budget) midnight() time.Time {
	n := b.now().In(India)
	return time.Date(n.Year(), n.Month(), n.Day()+1, 0, 0, 0, 0, India)
}

// Forget drops the remembered ledger totals, so the next check reads the ledger again.
func (b *Budget) Forget() {
	b.mu.Lock()
	b.spent = map[string]total{}
	b.mu.Unlock()
}

type keys struct{ visitor, address, site string }

func keysFor(w Who, day string) keys {
	k := keys{address: "a|" + day + "|" + w.AddrKey, site: "s|" + day}
	if w.Visitor != "" {
		k.visitor = "v|" + w.Visitor
	}
	return k
}

// used returns ledger total plus what running requests hold, for each cap. b.mu must be held.
func (b *Budget) used(ctx context.Context, w Who, day string) (k keys, byVisitor, byAddress, bySite int64, err error) {
	k = keysFor(w, day)
	now := b.now()
	fresh := func(key string) bool {
		t, ok := b.spent[key]
		return key == "" || (ok && now.Sub(t.at) < remember)
	}
	if !fresh(k.visitor) || !fresh(k.address) || !fresh(k.site) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		v, a, s, err := b.store.Spent(ctx, w.Visitor, w.AddrKey, day)
		cancel()
		if err != nil {
			return k, 0, 0, 0, ErrUnavailable
		}
		if len(b.spent) > 200_000 { // bound memory under abuse
			b.spent = map[string]total{}
		}
		if k.visitor != "" {
			b.spent[k.visitor] = total{v, now}
		}
		b.spent[k.address], b.spent[k.site] = total{a, now}, total{s, now}
	}
	if k.visitor != "" {
		byVisitor = b.spent[k.visitor].micro + b.pending[k.visitor]
	}
	return k, byVisitor, b.spent[k.address].micro + b.pending[k.address], b.spent[k.site].micro + b.pending[k.site], nil
}

// over reports the first cap that adding `more` would pass, most specific first: the visitor's
// own, then the address's, then the site's. With more = 0 it reports a cap already reached.
func (b *Budget) over(lim Limits, w Who, byVisitor, byAddress, bySite, more int64) *Exhausted {
	past := func(cap, used int64) bool {
		if cap <= 0 {
			return false
		}
		if more == 0 {
			return used >= cap
		}
		return used+more > cap
	}
	switch {
	case w.Visitor != "" && past(lim.Visitor, byVisitor):
		return &Exhausted{Scope: "visitor"}
	case past(lim.AddressDay, byAddress):
		return &Exhausted{Scope: "address", RetryAt: b.midnight()}
	case past(lim.SiteDay, bySite):
		return &Exhausted{Scope: "site", RetryAt: b.midnight()}
	}
	return nil
}

// Admit says whether a paid request may start: nil, *Exhausted when a cap is already reached,
// or ErrUnavailable.
func (b *Budget) Admit(ctx context.Context, w Who) error {
	lim := b.Limits(ctx)
	b.mu.Lock()
	defer b.mu.Unlock()
	_, v, a, s, err := b.used(ctx, w, b.Today())
	if err != nil {
		return err
	}
	if ex := b.over(lim, w, v, a, s, 0); ex != nil {
		return ex
	}
	return nil
}

// Used reports what a visitor has used of their own budget, and the budget, in micro-credits.
func (b *Budget) Used(ctx context.Context, w Who) (used, limit int64, err error) {
	lim := b.Limits(ctx)
	b.mu.Lock()
	defer b.mu.Unlock()
	_, v, _, _, err := b.used(ctx, w, b.Today())
	return v, lim.Visitor, err
}

// Meter counts what one request spends.
type Meter struct {
	b     *Budget
	who   Who
	route string
	day   string

	mu      sync.Mutex
	held    int64 // held for calls not yet answered
	spent   int64 // estimated cost of calls that succeeded
	refused *Exhausted
	closed  bool
}

// Open starts counting a request. Close it when the request ends.
func (b *Budget) Open(w Who, route string) *Meter {
	return &Meter{b: b, who: w, route: route, day: b.Today()}
}

func (b *Budget) move(k keys, delta int64) {
	for _, key := range []string{k.visitor, k.address, k.site} {
		if key == "" {
			continue
		}
		if b.pending[key] += delta; b.pending[key] <= 0 {
			delete(b.pending, key)
		}
	}
}

// Reserve holds `micro` against every cap before a paid call. It returns *Exhausted, and holds
// nothing, when the call would take any cap past its limit.
func (m *Meter) Reserve(ctx context.Context, micro int64) error {
	if micro < 0 {
		micro = 0
	}
	lim := m.b.Limits(ctx)
	m.b.mu.Lock()
	defer m.b.mu.Unlock()
	k, v, a, s, err := m.b.used(ctx, m.who, m.day)
	if err != nil {
		return err
	}
	ex := m.b.over(lim, m.who, v, a, s, micro)
	m.mu.Lock()
	defer m.mu.Unlock()
	if ex != nil {
		if m.refused == nil {
			m.refused = ex
		}
		return ex
	}
	if m.closed {
		return ErrNoMeter
	}
	m.b.move(k, micro)
	m.held += micro
	return nil
}

// Settle turns a hold into the cost of a call that succeeded. actual may differ from what was
// held (the chat model reports its real token count afterwards).
func (m *Meter) Settle(reserved, actual int64) {
	if actual < 0 {
		actual = 0
	}
	m.b.mu.Lock()
	defer m.b.mu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	m.b.move(keysFor(m.who, m.day), actual-reserved)
	m.held -= reserved
	m.spent += actual
}

// Release gives back a hold for a call that failed and was not charged.
func (m *Meter) Release(reserved int64) { m.Settle(reserved, 0) }

// Refused returns the refusal if any paid call in this request was stopped by a cap, else nil.
func (m *Meter) Refused() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.refused == nil {
		return nil
	}
	return m.refused
}

// Spent is what the request has used so far, in micro-credits.
func (m *Meter) Spent() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.spent
}

// Close writes the request's ledger row (when it used anything) and lets go of its holds.
func (m *Meter) Close() {
	m.b.mu.Lock()
	defer m.b.mu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	m.closed = true
	k := keysFor(m.who, m.day)
	m.b.move(k, -(m.held + m.spent))
	if m.spent == 0 {
		return
	}
	// The total goes into memory first: if the row cannot be written, the spending still counts
	// here until the ledger is read again.
	for _, key := range []string{k.visitor, k.address, k.site} {
		if t, ok := m.b.spent[key]; ok && key != "" {
			t.micro += m.spent
			m.b.spent[key] = t
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := m.b.store.Add(ctx, Entry{Who: m.who, Day: m.day, Route: m.route, Micro: m.spent}); err != nil {
		slog.Error("budget: a ledger row could not be written; the spending is counted in memory only", "route", m.route, "microcredits", m.spent)
	}
}

type meterKey struct{}

// With puts a meter into a request's context, where the metered language service finds it.
func With(ctx context.Context, m *Meter) context.Context {
	return context.WithValue(ctx, meterKey{}, m)
}

// From returns the request's meter, or nil.
func From(ctx context.Context) *Meter {
	m, _ := ctx.Value(meterKey{}).(*Meter)
	return m
}

// Stopped returns the refusal if any paid call in this request was stopped by a cap.
func Stopped(ctx context.Context) error {
	if m := From(ctx); m != nil {
		return m.Refused()
	}
	return nil
}
