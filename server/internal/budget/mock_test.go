package budget

import (
	"context"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// These run the budget against the real ledger table (usage.ledger). No language service is
// called. They write under a day far in the past and remove what they wrote.
// They are skipped when no database is configured (run them with: make mocktest).

const testDay = "2001-01-01"

func ledgerDB(t *testing.T) *pgxpool.Pool {
	url := os.Getenv("API_DATABASE_URL")
	if url == "" {
		t.Skip("no database configured; run with: make mocktest")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skip("database not reachable: ", err)
	}
	clean := func() { pool.Exec(context.Background(), `DELETE FROM usage.ledger WHERE day = $1::date`, testDay) }
	if _, err := pool.Exec(context.Background(), `DELETE FROM usage.ledger WHERE day = $1::date`, testDay); err != nil {
		pool.Close()
		t.Skip("the ledger table is not there; run: make migrate (", err, ")")
	}
	t.Cleanup(func() { clean(); pool.Close() })
	return pool
}

func onTestDay(b *Budget) *Budget {
	b.now = func() time.Time { return time.Date(2001, 1, 1, 12, 0, 0, 0, India) }
	return b
}

func TestMockTheLedgerTableEnforcesTheCaps(t *testing.T) {
	pool := ledgerDB(t)
	ledger := Ledger{DB: pool}
	b := onTestDay(caps(ledger, 2, 3, 4))
	asha := Who{Visitor: "mocktestAAAAAAAAAAAAA1", Addr: netip.MustParseAddr("203.0.113.7"), AddrKey: "203.0.113.7", Device: "phone"}
	ravi := Who{Visitor: "mocktestAAAAAAAAAAAAA2", Addr: netip.MustParseAddr("203.0.113.7"), AddrKey: "203.0.113.7", Device: "desktop"}
	mina := Who{Visitor: "mocktestAAAAAAAAAAAAA3", Addr: netip.MustParseAddr("2405:201:abcd:1234::9"), AddrKey: "2405:201:abcd:1234::/64", Device: "phone"}

	if err := spend(t, b, asha, 2*Micro); err != nil {
		t.Fatal(err)
	}
	if got := scope(spend(t, b, asha, 1)); got != "visitor" {
		t.Errorf("got %q, want the visitor cap", got)
	}
	if err := spend(t, b, ravi, 1*Micro); err != nil {
		t.Fatal(err)
	}
	if got := scope(spend(t, b, ravi, 1)); got != "address" {
		t.Errorf("got %q, want the address cap", got)
	}
	if err := spend(t, b, mina, 1*Micro); err != nil {
		t.Fatal(err)
	}
	if got := scope(spend(t, b, mina, 1)); got != "site" {
		t.Errorf("got %q, want the site cap", got)
	}

	// what was written: who, when, route, credits
	var rows, micro int64
	var route, device, addr, key string
	if err := pool.QueryRow(context.Background(), `SELECT count(*), sum(microcredits)::bigint FROM usage.ledger WHERE day = $1::date`, testDay).Scan(&rows, &micro); err != nil || rows != 3 || micro != 4*Micro {
		t.Fatalf("ledger: %d rows, %d micro-credits (%v)", rows, micro, err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT route, device_class, host(addr), addr_key FROM usage.ledger WHERE visitor = $1`, mina.Visitor).Scan(&route, &device, &addr, &key); err != nil ||
		route != "speak" || device != "phone" || addr != "2405:201:abcd:1234::9" || key != "2405:201:abcd:1234::/64" {
		t.Errorf("row: %s %s %s %s (%v)", route, device, addr, key, err)
	}

	// an API that has just started reads the same totals back: restarting does not hand out a new allowance
	fresh := onTestDay(caps(ledger, 2, 3, 4))
	if got := scope(fresh.Admit(context.Background(), asha)); got != "visitor" {
		t.Errorf("after a restart asha is still at her cap: %q", got)
	}
	if got := scope(fresh.Admit(context.Background(), Who{Visitor: "mocktestAAAAAAAAAAAAA4", AddrKey: "198.51.100.1"})); got != "site" {
		t.Errorf("after a restart the site is still at its cap: %q", got)
	}

	sum, err := ledger.Day(context.Background(), testDay, 2*Micro)
	if err != nil || sum.Credits != 4 || sum.Calls != 3 || sum.Visitors != 3 || sum.Addresses != 2 || sum.AtCap != 1 || len(sum.Routes) != 1 || sum.Routes[0].Route != "speak" || len(sum.Devices) != 2 {
		t.Errorf("the day's summary: %+v (%v)", sum, err)
	}

	// an administrator removes asha's data: her rows lose their name, the day's total stays
	if _, err := pool.Exec(context.Background(), `UPDATE usage.ledger SET visitor = NULL, addr = NULL, addr_key = NULL WHERE visitor = $1`, asha.Visitor); err != nil {
		t.Fatal(err)
	}
	b.Forget()
	if got := scope(b.Admit(context.Background(), asha)); got != "site" {
		t.Errorf("her own total is gone, the site's is not: %q", got)
	}
}

func TestMockTwoRequestsRacingForTheLastCreditInTheRealTable(t *testing.T) {
	pool := ledgerDB(t)
	b := onTestDay(caps(Ledger{DB: pool}, 3, 0, 0))
	w := Who{Visitor: "mocktestAAAAAAAAAAAAA5", Addr: netip.MustParseAddr("203.0.113.9"), AddrKey: "203.0.113.9"}
	var wg sync.WaitGroup
	var won atomic.Int64
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if spend(t, b, w, 2_700_000) == nil {
				won.Add(1)
			}
		}()
	}
	wg.Wait()
	var micro int64
	pool.QueryRow(context.Background(), `SELECT coalesce(sum(microcredits), 0)::bigint FROM usage.ledger WHERE visitor = $1`, w.Visitor).Scan(&micro)
	if won.Load() != 1 || micro != 2_700_000 {
		t.Errorf("%d of 12 racing requests were allowed and %d micro-credits written; want 1 and 2,700,000", won.Load(), micro)
	}
}
