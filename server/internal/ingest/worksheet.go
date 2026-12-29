package ingest

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5/pgxpool"

	"sarvam-hackathon26/server/internal/catalog"
)

// Worksheet writes a CSV of every detail still missing from the catalogue, one question per row,
// with the official contact to ask. The team fills in "Answer" and "Answered by / date / reference";
// answers then go back into data/seed.
func Worksheet(ctx context.Context, pool *pgxpool.Pool, path string) (int, error) {
	schemes, err := catalog.List(ctx, pool)
	if err != nil {
		return 0, err
	}
	rows := [][]string{{"Page", "Kind", "Run by", "Status of our information", "Question to ask", "Contact", "Phone", "Email", "Official page", "Answer", "Answered by / date / reference"}}
	add := func(page, kind, body, verification, question string, c *catalog.Contact, url string) {
		var name, phone, email string
		if c != nil {
			name, phone, email = c.Name, c.Phone, c.Email
		}
		rows = append(rows, []string{page, kind, body, verification, question, name, phone, email, url, "", ""})
	}
	status := map[string]string{
		"primary":    "Read on the official source",
		"secondary":  "From published reports only: confirm with the official source",
		"unverified": "Not confirmed: current terms unknown",
	}
	for _, s := range schemes {
		before := len(rows)
		if s.Verification != "primary" {
			add(s.Name, "Scheme", s.Body, status[s.Verification], "Is the scheme open now, and until what date? Please share the current guidelines.", s.Contact, s.PortalURL)
		}
		if s.Benefit == "" {
			add(s.Name, "Scheme", s.Body, status[s.Verification], "What exactly does an exporter receive (rates, caps, period)?", s.Contact, s.PortalURL)
		}
		if s.Eligibility == "" {
			add(s.Name, "Scheme", s.Body, status[s.Verification], "Who is eligible, and who is excluded?", s.Contact, s.PortalURL)
		}
		if s.Guide == nil || len(s.Guide.Steps) == 0 {
			add(s.Name, "Scheme", s.Body, status[s.Verification], "What are the application steps, in order, and where is each done?", s.Contact, s.PortalURL)
		}
		if s.Guide == nil || len(s.Guide.Documents) == 0 {
			add(s.Name, "Scheme", s.Body, status[s.Verification], "Which documents must the applicant keep ready?", s.Contact, s.PortalURL)
		}
		if s.Contact == nil {
			add(s.Name, "Scheme", s.Body, status[s.Verification], "Which helpdesk phone number and email should applicants use?", nil, s.PortalURL)
		}
		for _, q := range append(append([]string{}, s.NotPublished...), s.TeamQuestions...) {
			add(s.Name, "Scheme", s.Body, status[s.Verification], q, s.Contact, s.PortalURL)
		}
		_ = before
	}

	grows, err := pool.Query(ctx, `SELECT content FROM catalog.guide ORDER BY position`)
	if err != nil {
		return 0, err
	}
	defer grows.Close()
	for grows.Next() {
		var raw []byte
		if err := grows.Scan(&raw); err != nil {
			return 0, err
		}
		var g seedGuide
		if err := json.Unmarshal(raw, &g); err != nil {
			return 0, err
		}
		url := ""
		if len(g.Sources) > 0 {
			url = g.Sources[0].URL
		}
		for _, q := range append(append([]string{}, g.NotPublished...), g.TeamQuestions...) {
			add(g.Title, "Guide", "", status[g.Verification], q, g.Contact, url)
		}
	}
	if err := grows.Err(); err != nil {
		return 0, err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, err
	}
	f, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	f.WriteString("\ufeff") // so spreadsheet apps read the rupee sign and Indian scripts correctly
	w := csv.NewWriter(f)
	if err := w.WriteAll(rows); err != nil {
		return 0, err
	}
	return len(rows) - 1, w.Error()
}
