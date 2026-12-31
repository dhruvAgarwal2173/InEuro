package pdfread

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The tests here run Read from end to end with the external tools replaced
// by stand-ins, so the read path is exercised on a machine that has neither
// poppler nor tesseract. The page is the table of tablePDF, drawn as a scan
// would show it: rules, and a blot of ink where each piece of text stands.

// px turns a PDF coordinate (points, y up) into pixels at 300 dpi (y down).
func px(x, y int) (int, int) { return x * 300 / 72, (792 - y) * 300 / 72 }

func fakeScan() *image.Gray {
	img := blankGray(2550, 3300, 255)
	dark := func(x0, y0, x1, y1 int) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				img.Pix[y*img.Stride+x] = 0
			}
		}
	}
	for _, y := range []int{600, 560, 520, 480} {
		x0, py := px(72, y)
		x1 := 522
		if y == 520 {
			x1 = 372 // stops short: merged cell on the right
		}
		x1, _ = px(x1, y)
		dark(x0, py-2, x1, py+2)
	}
	for _, x := range []int{72, 172, 372, 522} {
		pxx, y0 := px(x, 600)
		_, y1 := px(x, 480)
		dark(pxx-2, y0, pxx+2, y1)
	}
	for _, at := range [][2]int{{80, 575}, {180, 575}, {380, 575}, {80, 535}, {180, 535}, {380, 515}, {80, 495}, {180, 495}} {
		x, y := px(at[0], at[1])
		dark(x, y-30, x+60, y)
	}
	return img
}

// cellTexts are the table's cells in reading order, which is the order the
// cells are stacked in for OCR.
var cellTexts = []string{"ITC(HS) Code", "Description", "Revised Policy", "4401 31 00", "Wood pellets", "Restricted", "4401 32 00", "Wood briquettes"}

// fakeTesseract answers for tesseract. For a whole page (psm 3) it reads the
// line above the table, unsure of the handwritten number. For a stack of
// cells (psm 6) it finds the blots and reads the nth one as the nth cell.
func fakeTesseract(stdin []byte, psm string) ([]byte, error) {
	const head = "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n"
	if psm == "3" {
		return []byte(head +
			"4\t1\t1\t1\t1\t0\t300\t380\t900\t40\t-1\t\n" +
			"5\t1\t1\t1\t1\t1\t300\t380\t250\t40\t96\tNotification\n" +
			"5\t1\t1\t1\t1\t2\t570\t380\t60\t40\t95\tNo.\n" +
			"5\t1\t1\t1\t1\t3\t650\t375\t50\t50\t12.5\t4?\n" +
			"5\t1\t1\t1\t1\t4\t720\t380\t160\t40\t91\t/2026-27\n"), nil
	}
	rows, err := blots(stdin)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	b.WriteString(head)
	for n, r := range rows {
		fmt.Fprintf(&b, "4\t1\t1\t1\t%d\t0\t%d\t%d\t%d\t30\t-1\t\n", n, r[0], r[1], r[2]-r[0])
		fmt.Fprintf(&b, "5\t1\t1\t1\t%d\t1\t%d\t%d\t%d\t30\t93\t%s\n", n, r[0], r[1], r[2]-r[0], cellTexts[n])
	}
	return []byte(b.String()), nil
}

// blots finds the blots of ink in a stack of cells, top to bottom: the left
// edge, top and right edge of each. There must be no more of them than
// cellTexts has texts.
func blots(pngBytes []byte) ([][3]int, error) {
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return nil, err
	}
	g := img.(*image.Gray)
	var out [][3]int
	top := -1
	for y := 0; y <= g.Rect.Dy(); y++ {
		left, right := -1, -1
		if y < g.Rect.Dy() {
			for x := 0; x < g.Rect.Dx(); x++ {
				if g.Pix[y*g.Stride+x] < 128 {
					if left < 0 {
						left = x
					}
					right = x
				}
			}
		}
		switch {
		case left >= 0 && top < 0:
			top = y
			if len(out) >= len(cellTexts) {
				return nil, errors.New("more blots than cells")
			}
			out = append(out, [3]int{left, y, right})
		case left < 0:
			top = -1
		}
	}
	return out, nil
}

// fakeIndra answers for indra-ocr: it reads the PNG files named in args and
// writes one .jsonl per file into the directory after --out, as Indra does.
// The files are the page and the stacks of cells, and then the same again
// at two thirds of the size. On the page it reads the line above the table,
// a clean line by its score, and the handwritten number in it differently
// at the two sizes. turned is the rotation it reports for the page.
func fakeIndra(args []string, turned int) error {
	var files []string
	out := ""
	for i, a := range args {
		switch {
		case strings.HasSuffix(a, ".png"):
			files = append(files, a)
		case a == "--out" && i+1 < len(args):
			out = args[i+1]
		}
	}
	if out == "" || len(files) == 0 || len(files)%2 != 0 {
		return fmt.Errorf("indra-ocr: unexpected arguments %q", args)
	}
	if err := os.MkdirAll(out, 0o700); err != nil {
		return err
	}
	for i, f := range files {
		var lines []string
		switch i {
		case 0:
			lines = append(lines, `{"box": [300, 380, 880, 420], "text": "Notification No. 4? /2026-27", "conf": 0.97, "words": [`+
				`{"box": [300, 380, 550, 420], "text": "Notification"}, {"box": [570, 380, 630, 420], "text": "No."}, `+
				`{"box": [650, 380, 700, 420], "text": "4?"}, {"box": [720, 380, 880, 420], "text": "/2026-27"}]}`)
		case len(files) / 2:
			lines = append(lines, `{"box": [200, 253, 587, 280], "text": "Notification No. 47 /2026-27", "conf": 0.98, "words": [`+
				`{"box": [200, 253, 367, 280], "text": "Notification"}, {"box": [380, 253, 420, 280], "text": "No."}, `+
				`{"box": [433, 253, 467, 280], "text": "47"}, {"box": [480, 253, 587, 280], "text": "/2026-27"}]}`)
		default:
			stack, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			rows, err := blots(stack)
			if err != nil {
				return err
			}
			for n, r := range rows {
				// One line per cell, its words side by side.
				parts := strings.Fields(cellTexts[n])
				var ws []string
				for k, p := range parts {
					x0 := r[0] + (r[2]-r[0])*k/len(parts)
					x1 := r[0] + (r[2]-r[0])*(k+1)/len(parts)
					ws = append(ws, fmt.Sprintf(`{"box": [%d, %d, %d, %d], "text": %q}`, x0, r[1], x1, r[1]+20, p))
				}
				lines = append(lines, fmt.Sprintf(`{"box": [%d, %d, %d, %d], "text": %q, "conf": 0.985, "words": [%s]}`,
					r[0], r[1], r[2], r[1]+20, cellTexts[n], strings.Join(ws, ", ")))
			}
		}
		rot := 0
		if i == 0 {
			rot = turned
		}
		page := fmt.Sprintf(`{"file": %q, "page": 0, "source": "ocr", "rotation": %d, "skew": 0.0, "lines": [%s], "markdown": "", "blocks": []}`+"\n",
			f, rot, strings.Join(lines, ", "))
		name := strings.TrimSuffix(filepath.Base(f), ".png") + ".jsonl"
		if err := os.WriteFile(filepath.Join(out, name), []byte(page), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// fakeTools stands in for poppler, tesseract and Indra. words is the text
// layer as pdftotext would give it; visible is what pdftohtml would show of
// it. The engine is tesseract unless a test sets PDFREAD_OCR after this;
// Indra's command is found unless a test replaces lookPath.
func fakeTools(t *testing.T, words, visible string, hook func(ctx context.Context, name string) error) {
	t.Helper()
	old, oldLook := command, lookPath
	t.Cleanup(func() { command, lookPath = old, oldLook })
	lookPath = func(name string) (string, error) { return name, nil }
	t.Setenv("PDFREAD_TESSERACT", "tesseract")
	t.Setenv("PDFREAD_INDRA", "indra-ocr")
	t.Setenv("PDFREAD_OCR", "tesseract")
	scan := fakeScan()
	command = func(ctx context.Context, limit time.Duration, stdin []byte, name string, args ...string) ([]byte, error) {
		if hook != nil {
			if err := hook(ctx, name); err != nil {
				return nil, err
			}
		}
		switch name {
		case "pdfinfo":
			return []byte("Title: x\nPages:           1\n"), nil
		case "pdftotext":
			return []byte("<page width=\"612.000000\" height=\"792.000000\">\n" + words + "</page>\n"), nil
		case "pdfimages":
			return []byte("   1     0 image    2550  3300  rgb     3   8  jpeg   no        10  0   300   300  745K 3.0%\n"), nil
		case "pdftohtml":
			return []byte("<page number=\"1\" position=\"absolute\">\n" + visible + "</page>\n"), nil
		case "pdftoppm":
			return append([]byte("P5\n2550 3300\n255\n"), scan.Pix...), nil
		case "tesseract":
			return fakeTesseract(stdin, args[len(args)-2])
		case "indra-ocr":
			return nil, fakeIndra(args, 0)
		}
		return nil, fmt.Errorf("unexpected command %s", name)
	}
}

var fakePDF = []byte("%PDF-1.4 stand-in")

func TestFakeScan(t *testing.T) {
	fakeTools(t, "", "", nil)
	doc, err := Read(context.Background(), fakePDF)
	if err != nil {
		t.Fatal(err)
	}
	want := doubtLegend + "\n" +
		"[page 1]\n" +
		"Notification No. [?: 4?] /2026-27\n" +
		"| ITC(HS) Code | Description | Revised Policy |\n" +
		"| --- | --- | --- |\n" +
		"| 4401 31 00 | Wood pellets | Restricted |\n" +
		"| 4401 32 00 | Wood briquettes | Restricted |\n"
	if got := doc.Text(); got != want {
		t.Errorf("Text()\n got %q\nwant %q", got, want)
	}
	p := doc.Pages[0]
	if p.Method != "ocr" || p.Doubtful != 1 || p.Confidence < 80 || p.Confidence > 93 || p.Note != "" {
		t.Errorf("page: method %q, doubtful %d, confidence %v, note %q", p.Method, p.Doubtful, p.Confidence, p.Note)
	}
	if again, _ := Read(context.Background(), fakePDF); again.Text() != doc.Text() {
		t.Error("the same bytes read twice gave different text")
	}
}

// layerWords is a scanner's text layer for the line above the table.
const layerWords = `<word xMin="72" yMin="85" xMax="140" yMax="97">Notification</word>
<word xMin="144" yMin="85" xMax="160" yMax="97">No.</word>
<word xMin="164" yMin="85" xMax="230" yMax="97">l6/2026-27</word>
`

// A page that is one picture with invisible text over it is a scan: it is
// read with tesseract, not from the scanner's layer.
func TestFakeScanWithLayer(t *testing.T) {
	fakeTools(t, layerWords, "", nil)
	doc, err := Read(context.Background(), fakePDF)
	if err != nil {
		t.Fatal(err)
	}
	if p := doc.Pages[0]; p.Method != "ocr" || !strings.Contains(doc.Text(), "[?: 4?] /2026-27") {
		t.Errorf("method %q, text %q; want the tesseract reading", p.Method, doc.Text())
	}

	// When tesseract cannot be run the layer is used, and the text says so.
	fakeTools(t, layerWords, "", func(_ context.Context, name string) error {
		if name == "tesseract" {
			return errors.New("not installed")
		}
		return nil
	})
	doc, err = Read(context.Background(), fakePDF)
	if err != nil {
		t.Fatal(err)
	}
	text := doc.Text()
	if p := doc.Pages[0]; p.Method != "text" || !strings.Contains(text, "[page 1] note: scanned page read from the scanner's own text layer") || !strings.Contains(text, "Notification No. l6/2026-27") {
		t.Errorf("method %q, text %q; want the layer and a note", p.Method, text)
	}
}

// A born-digital page with a full-page picture behind its text keeps its
// exact text layer: tesseract is not run at all.
func TestFakeBackgroundImage(t *testing.T) {
	fakeTools(t, layerWords, `<text top="100" left="90" width="300" height="17" font="0">Notification No. l6/2026-27</text>`+"\n",
		func(_ context.Context, name string) error {
			if name == "tesseract" {
				t.Error("tesseract was run on a page with a visible text layer")
			}
			return nil
		})
	doc, err := Read(context.Background(), fakePDF)
	if err != nil {
		t.Fatal(err)
	}
	if p := doc.Pages[0]; p.Method != "text" || p.Note != "" || !strings.Contains(doc.Text(), "Notification No. l6/2026-27") {
		t.Errorf("method %q, note %q, text %q", p.Method, p.Note, doc.Text())
	}
}

// Read stops by itself: when its own time limit runs out the page says it
// was not read, and that is not an error. A caller's cancellation is.
func TestFakeTimeLimit(t *testing.T) {
	defer func(d time.Duration) { readLimit = d }(readLimit)
	readLimit = 50 * time.Millisecond
	stuck := func(ctx context.Context, name string) error {
		if name == "pdftoppm" {
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	}
	fakeTools(t, "", "", stuck)
	doc, err := Read(context.Background(), fakePDF)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !reflect.DeepEqual(doc.Unread(), []int{1}) || !strings.Contains(doc.Text(), "[page 1] not read:") {
		t.Errorf("unread %v, text %q; want page 1 not read", doc.Unread(), doc.Text())
	}

	readLimit = time.Minute
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := Read(ctx, fakePDF); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Read with the caller's context ended: err = %v, want the deadline", err)
	}
}
