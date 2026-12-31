package pdfread

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"strconv"
	"testing"
	"time"
)

// These two are aids for looking at what the reader sees in a real PDF, not
// checks of it: they print and assert nothing about the result. They do fail
// when the file cannot be read or rendered, so an empty printout is never a
// pass.

// debugPages opens PDFREAD_FILE the way Read does and returns its bytes and
// its pages.
func debugPages(t *testing.T, ctx context.Context) ([]byte, []textLayer) {
	t.Helper()
	pdf, err := os.ReadFile(os.Getenv("PDFREAD_FILE"))
	if err != nil {
		t.Fatal(err)
	}
	xml, err := command(ctx, 2*time.Minute, pdf, "pdftotext", "-bbox-layout", "-l", strconv.Itoa(MaxPages), "-", "-")
	if err != nil {
		t.Fatal(err)
	}
	layers := parseBBox(string(xml))
	if len(layers) == 0 {
		t.Fatal("no pages found")
	}
	return pdf, layers
}

// TestDebugDump (PDFREAD_DEBUG=dir, PDFREAD_FILE=pdf) prints the grids found
// on each page, at the resolution Read uses, and writes the levelled page and
// the cell stacks that go to OCR.
func TestDebugDump(t *testing.T) {
	dir := os.Getenv("PDFREAD_DEBUG")
	if dir == "" || os.Getenv("PDFREAD_FILE") == "" {
		t.Skip("PDFREAD_DEBUG and PDFREAD_FILE not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), ReadLimit)
	defer cancel()
	pdf, layers := debugPages(t, ctx)
	for i, layer := range layers {
		n, dpi := i+1, pageDPI(layer)
		img, err := render(ctx, pdf, n, dpi)
		if err != nil {
			t.Fatalf("page %d: %v", n, err)
		}
		img, cut, tables, rot := findTables(img, float64(dpi))
		fmt.Printf("page %d: %d dpi, cut %d, turned %v\n", n, dpi, cut, rot != nil)
		writePNG(t, fmt.Sprintf("%s/page-%d.png", dir, n), img)
		for i, tb := range tables {
			fmt.Printf("  table %d: xs %v ys %v open %v/%v owner %v\n", i, tb.xs, tb.ys, tb.openTop, tb.openBottom, tb.owner)
			for _, s := range tb.hs {
				fmt.Printf("    H y=%d x=%d..%d slope %.4f\n", s.pos, s.a, s.b, s.slope)
			}
			for _, s := range tb.vs {
				fmt.Printf("    V x=%d y=%d..%d slope %.4f\n", s.pos, s.a, s.b, s.slope)
			}
			clean, fill := cloneGray(img), paper(img, cut)
			eraseLines(clean, cut, fill, tb.hs, false)
			eraseLines(clean, cut, fill, tb.vs, true)
			if stack, _ := stackCells(clean, tb, cut, fill); stack != nil {
				writePNG(t, fmt.Sprintf("%s/stack-%d-%d.png", dir, n, i), stack)
			}
		}
	}
}

func writePNG(t *testing.T, path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// TestDebugLines prints every line found on page PDFREAD_PAGE, in a table or not.
func TestDebugLines(t *testing.T) {
	if os.Getenv("PDFREAD_FILE") == "" || os.Getenv("PDFREAD_PAGE") == "" {
		t.Skip("PDFREAD_FILE and PDFREAD_PAGE not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), ReadLimit)
	defer cancel()
	pdf, layers := debugPages(t, ctx)
	n, err := strconv.Atoi(os.Getenv("PDFREAD_PAGE"))
	if err != nil || n < 1 || n > len(layers) {
		t.Fatalf("PDFREAD_PAGE=%q: want a page from 1 to %d", os.Getenv("PDFREAD_PAGE"), len(layers))
	}
	dpi := pageDPI(layers[n-1])
	img, err := render(ctx, pdf, n, dpi)
	if err != nil {
		t.Fatal(err)
	}
	img, cut, _, _ := findTables(img, float64(dpi))
	for _, c := range []uint8{cut, ruleCut(cut, paper(img, cut))} {
		hs, vs := findLines(binarize(img, c), float64(dpi))
		fmt.Println("cut", c)
		for _, s := range hs {
			fmt.Printf("  H y=%d x=%d..%d\n", s.pos, s.a, s.b)
		}
		for _, s := range vs {
			fmt.Printf("  V x=%d y=%d..%d\n", s.pos, s.a, s.b)
		}
	}
}
