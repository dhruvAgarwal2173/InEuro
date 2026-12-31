package pdfread

import (
	"context"
	"fmt"
	"os"
	"testing"
)

// TestReadFile is the way to try the reader on a real PDF:
//
//	PDFREAD_FILE=/path/to/notice.pdf go test ./internal/pdfread/ -run TestReadFile -v
//
// It prints Doc.Text() (and writes it to PDFREAD_OUT when that is set), and
// fails when any page could not be read, so a script that uses it gets a
// failure status and not a file holding only "not read".
func TestReadFile(t *testing.T) {
	path := os.Getenv("PDFREAD_FILE")
	if path == "" {
		t.Skip("PDFREAD_FILE not set")
	}
	doc, err := ReadFile(context.Background(), path) // Read limits itself to ReadLimit
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range doc.Pages {
		fmt.Printf("# page %d: %s %s, confidence %.1f, %d doubtful words %s\n", p.Number, p.Method, p.Engine, p.Confidence, p.Doubtful, p.Note)
	}
	text := doc.Text()
	fmt.Print(text)
	if out := os.Getenv("PDFREAD_OUT"); out != "" {
		if err := os.WriteFile(out, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if len(doc.Pages) == 0 {
		t.Error("the PDF has no pages")
	}
	if n := doc.Unread(); len(n) > 0 {
		t.Errorf("pages %v could not be read", n)
	}
}
