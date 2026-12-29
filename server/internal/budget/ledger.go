package budget

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DB is the part of the database pool the ledger uses.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Ledger is the spending ledger in PostgreSQL (usage.ledger, migration 0017).
type Ledger struct{ DB DB }

func (l Ledger) Spent(ctx context.Context, visitor, addrKey, day string) (byVisitor, byAddress, bySite int64, err error) {
	err = l.DB.QueryRow(ctx, `SELECT
		coalesce((SELECT sum(microcredits) FROM usage.ledger WHERE $1 <> '' AND visitor = $1), 0)::bigint,
		coalesce((SELECT sum(microcredits) FROM usage.ledger WHERE day = $3::date AND addr_key = $2), 0)::bigint,
		coalesce((SELECT sum(microcredits) FROM usage.ledger WHERE day = $3::date), 0)::bigint`,
		visitor, addrKey, day).Scan(&byVisitor, &byAddress, &bySite)
	return
}

func (l Ledger) Add(ctx context.Context, e Entry) error {
	var addr any
	if e.Addr.IsValid() {
		addr = e.Addr
	}
	_, err := l.DB.Exec(ctx, `INSERT INTO usage.ledger (day, visitor, addr, addr_key, route, device_class, microcredits)
		VALUES ($1::date, nullif($2, ''), $3, $4, $5, $6, $7)`, e.Day, e.Visitor, addr, e.AddrKey, e.Route, e.Device, e.Micro)
	return err
}

// Summary is one day's spending with nobody named in it.
type Summary struct {
	Day       string        `json:"day"` // in India
	Credits   float64       `json:"credits_used"`
	Calls     int64         `json:"paid_requests"`
	Visitors  int64         `json:"visitors"`
	Addresses int64         `json:"addresses"`
	AtCap     int64         `json:"visitors_at_their_cap"`
	Routes    []RouteSpend  `json:"by_route"`
	Devices   []DeviceSpend `json:"by_device"`
	micro     int64
}

type RouteSpend struct {
	Route   string  `json:"route"`
	Calls   int64   `json:"paid_requests"`
	Credits float64 `json:"credits_used"`
}

type DeviceSpend struct {
	Device  string  `json:"device"`
	Calls   int64   `json:"paid_requests"`
	Credits float64 `json:"credits_used"`
}

// Day sums one day of the ledger. visitorCap is the per-visitor budget in micro-credits (0 = off).
func (l Ledger) Day(ctx context.Context, day string, visitorCap int64) (Summary, error) {
	s := Summary{Day: day, Routes: []RouteSpend{}, Devices: []DeviceSpend{}}
	var micro int64
	err := l.DB.QueryRow(ctx, `SELECT coalesce(sum(microcredits), 0)::bigint, count(*), count(DISTINCT visitor), count(DISTINCT addr_key)
		FROM usage.ledger WHERE day = $1::date`, day).Scan(&micro, &s.Calls, &s.Visitors, &s.Addresses)
	if err != nil {
		return s, err
	}
	s.Credits, s.micro = credits(micro), micro
	if visitorCap > 0 {
		// visitors active today whose total, over all days, has reached their budget
		if err := l.DB.QueryRow(ctx, `SELECT count(*) FROM (
			SELECT visitor FROM usage.ledger WHERE visitor IN (SELECT DISTINCT visitor FROM usage.ledger WHERE day = $1::date AND visitor IS NOT NULL)
			GROUP BY visitor HAVING sum(microcredits) >= $2) t`, day, visitorCap).Scan(&s.AtCap); err != nil {
			return s, err
		}
	}
	rows, err := l.DB.Query(ctx, `SELECT route, count(*), sum(microcredits)::bigint FROM usage.ledger WHERE day = $1::date GROUP BY 1 ORDER BY 3 DESC`, day)
	if err != nil {
		return s, err
	}
	var name string
	var n int64
	if _, err := pgx.ForEachRow(rows, []any{&name, &n, &micro}, func() error {
		s.Routes = append(s.Routes, RouteSpend{name, n, credits(micro)})
		return nil
	}); err != nil {
		return s, err
	}
	rows, err = l.DB.Query(ctx, `SELECT device_class, count(*), sum(microcredits)::bigint FROM usage.ledger WHERE day = $1::date GROUP BY 1 ORDER BY 3 DESC`, day)
	if err != nil {
		return s, err
	}
	_, err = pgx.ForEachRow(rows, []any{&name, &n, &micro}, func() error {
		s.Devices = append(s.Devices, DeviceSpend{name, n, credits(micro)})
		return nil
	})
	return s, err
}

// credits turns micro-credits into credits for showing, to four decimal places.
func credits(micro int64) float64 { return float64(micro/100) / 10_000 }
