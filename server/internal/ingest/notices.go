package ingest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// What official notices about export policy decided, read by hand (data/seed/notices.yaml).
// The plan shows the sentence in place of the notice's title, so the reader is told the
// outcome and is not sent to read a scanned PDF.

// NoticeNote is one notice of data/seed/notices.yaml.
type NoticeNote struct {
	Number     string   `yaml:"number"`
	Date       string   `yaml:"date"`
	Status     string   `yaml:"status"`
	Says       string   `yaml:"says"`
	Codes      []string `yaml:"codes"`
	ReplacedBy string   `yaml:"replaced_by"`
	Checked    string   `yaml:"checked"`
	// Look says where in the notice the decision is printed; Conditions, what it asks the exporter to do.
	Look       string   `yaml:"look"`
	Conditions []string `yaml:"conditions"`
}

var (
	noteDay    = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	noteCode   = regexp.MustCompile(`^(\d{2}|\d{4}|\d{6}|\d{8})$`)
	noteStatus = []string{"free", "free_with_conditions", "restricted", "prohibited", "mixed", "other"}
)

// checkNoticeNotes refuses a file that would mislead a reader: see data/seed/notices.yaml for the rules.
func checkNoticeNotes(list []NoticeNote) error {
	seen := map[string]bool{}
	numbers := map[string]bool{}
	for _, n := range list {
		numbers[n.Number] = true
	}
	for _, n := range list {
		at := fmt.Sprintf("notices.yaml: %s of %s", n.Number, n.Date)
		if strings.TrimSpace(n.Number) == "" || n.Number != strings.TrimSpace(n.Number) {
			return fmt.Errorf("notices.yaml: a notice has no number, or spaces around it")
		}
		if !noteDay.MatchString(n.Date) {
			return fmt.Errorf("%s: date must be YYYY-MM-DD, in quotes", at)
		}
		if seen[n.Number+"|"+n.Date] {
			return fmt.Errorf("%s: listed twice", at)
		}
		seen[n.Number+"|"+n.Date] = true
		if !oneOf(noteStatus, n.Status) {
			return fmt.Errorf("%s: status %q is not one of %s", at, n.Status, strings.Join(noteStatus, ", "))
		}
		if err := checkPointer(at, n.Look, n.Conditions); err != nil {
			return err
		}
		if c := utf8.RuneCountInString(n.Says); c < 20 || c > 320 || n.Says != strings.TrimSpace(n.Says) {
			return fmt.Errorf("%s: says must be 20 to 320 characters, with no space at either end (it has %d)", at, c)
		}
		if len(n.Codes) == 0 {
			return fmt.Errorf("%s: codes must list the tariff codes the notice prints", at)
		}
		for _, c := range n.Codes {
			if !noteCode.MatchString(c) {
				return fmt.Errorf("%s: code %q must be 2, 4, 6 or 8 digits, in quotes", at, c)
			}
		}
		if n.ReplacedBy != "" && (n.ReplacedBy == n.Number || !numbers[n.ReplacedBy]) {
			return fmt.Errorf("%s: replaced_by names %q, which is not another notice in this file", at, n.ReplacedBy)
		}
		if strings.TrimSpace(n.Checked) == "" {
			return fmt.Errorf("%s: checked must say the day the notice was read", at)
		}
	}
	return nil
}

// seedNoticeNotes replaces the notes with the contents of notices.yaml. The file is optional.
// The notes are joined to the notices held when the links are rebuilt (linkNotices).
func seedNoticeNotes(ctx context.Context, tx pgx.Tx, dir string) (int, error) {
	path := filepath.Join(dir, "notices.yaml")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return 0, nil
	}
	var f struct {
		Notices []NoticeNote `yaml:"notices"`
	}
	if err := readYAML(path, &f); err != nil {
		return 0, err
	}
	if err := checkNoticeNotes(f.Notices); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM catalog.notice_note`); err != nil {
		return 0, err
	}
	for _, n := range f.Notices {
		if _, err := tx.Exec(ctx, `
			INSERT INTO catalog.notice_note (number, item_date, status, says, codes, replaced_by, checked, look, conditions)
			VALUES ($1,$2::date,$3,$4,$5,$6,$7,$8,$9)`, n.Number, n.Date, n.Status, n.Says, n.Codes, n.ReplacedBy, n.Checked, n.Look, append([]string{}, n.Conditions...)); err != nil {
			return 0, fmt.Errorf("notices.yaml: %s of %s: %w", n.Number, n.Date, err)
		}
	}
	return len(f.Notices), nil
}

// joinNoticeNotes ties each note to the notice the watcher holds under the same number and date,
// and returns the codes of every notice that has a note, by source item.
func joinNoticeNotes(ctx context.Context, tx pgx.Tx) (map[int64][]string, error) {
	if _, err := tx.Exec(ctx, `UPDATE catalog.notice_note SET source_item_id = NULL WHERE source_item_id IS NOT NULL`); err != nil {
		return nil, err
	}
	// If DGFT lists one number and date twice, the note goes to the first: a note belongs to one notice.
	if _, err := tx.Exec(ctx, `
		UPDATE catalog.notice_note nn SET source_item_id = m.id
		FROM (SELECT number, item_date, min(id) AS id FROM catalog.source_item
		      WHERE source_id = 'dgft-notifications' AND item_date IS NOT NULL GROUP BY 1, 2) m
		WHERE m.number = nn.number AND m.item_date = nn.item_date`); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT source_item_id, codes FROM catalog.notice_note WHERE source_item_id IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]string{}
	for rows.Next() {
		var id int64
		var codes []string
		if err := rows.Scan(&id, &codes); err != nil {
			return nil, err
		}
		out[id] = codes
	}
	return out, rows.Err()
}

// checkPointer keeps the small print small: where to look is one short phrase, and a rule sets
// at most three things to do, each one sentence.
func checkPointer(at, look string, conditions []string) error {
	if utf8.RuneCountInString(look) > 70 || look != strings.TrimSpace(look) || strings.HasSuffix(look, ".") {
		return fmt.Errorf("%s: look must be at most 70 characters, with no space at either end and no full stop", at)
	}
	if len(conditions) > 3 {
		return fmt.Errorf("%s: at most 3 conditions", at)
	}
	for _, c := range conditions {
		if n := utf8.RuneCountInString(c); n < 10 || n > 170 || c != strings.TrimSpace(c) {
			return fmt.Errorf("%s: a condition must be 10 to 170 characters, with no space at either end", at)
		}
	}
	return nil
}
