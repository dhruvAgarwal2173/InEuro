package pdfread

import (
	"context"
	"errors"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Two pages as "indra-ocr --format json --words" writes them. On the first,
// one detected line runs through two cells of mergedGrid (the rule between
// them is at x=400), a second has no words, a third no text and a fourth no
// confidence. The second page was found turned.
const indraSample = `{"file": "/tmp/x/image-1.png", "page": 0, "source": "ocr", "rotation": 0, "skew": -0.3, "vertical": false, "note": "order=model", "lines": [` +
	`{"box": [120.0, 380.5, 560.2, 410.0], "text": "1701 14 90 Raw sugar", "conf": 0.9856, "words": [` +
	`{"box": [120.0, 380.5, 180.0, 410.0], "text": "1701"}, {"box": [190.0, 380.5, 215.0, 410.0], "text": "14"}, {"box": [225.0, 380.5, 250.0, 410.0], "text": "90"}, ` +
	`{"box": [420.0, 380.5, 470.0, 410.0], "text": "Raw"}, {"box": [480.0, 380.5, 560.2, 410.0], "text": "sugar"}]}, ` +
	`{"box": [100.0, 800.0, 400.0, 830.0], "text": "No. 16 /2026", "conf": 0.5}, ` +
	`{"box": [100.0, 900.0, 400.0, 930.0], "text": "", "conf": 0.2, "words": []}, ` +
	`{"box": [100.0, 950.0, 160.0, 980.0], "text": "लागू", "conf": null, "words": [{"box": [100.0, 950.0, 160.0, 980.0], "text": "लागू"}]}` +
	`], "markdown": "| a | b |", "blocks": [{"label": "Table", "bbox": [0, 0, 1, 1], "text": "x"}], "timings": {"total_ms": 1042.1}}` + "\n" +
	`{"file": "/tmp/x/image-1.png", "page": 1, "source": "ocr", "rotation": 90, "skew": 0.0, "lines": []}` + "\n\n"

func TestParseIndra(t *testing.T) {
	pages, err := parseIndra([]byte(indraSample))
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 2 || pages[0].Rotation != 0 || pages[1].Rotation != 90 || pages[0].Source != "ocr" {
		t.Fatalf("pages %+v", pages)
	}
	got := pages[0].words()
	want := []word{
		// A word's left and right are its own, its top and bottom its line's.
		{x0: 120, y0: 380.5, x1: 180, y1: 410, text: "1701", conf: 98.56},
		{x0: 190, y0: 380.5, x1: 215, y1: 410, text: "14", conf: 98.56},
		{x0: 225, y0: 380.5, x1: 250, y1: 410, text: "90", conf: 98.56},
		{x0: 420, y0: 380.5, x1: 470, y1: 410, text: "Raw", conf: 98.56},
		{x0: 480, y0: 380.5, x1: 560.2, y1: 410, text: "sugar", conf: 98.56},
		// A line without words is cut at its spaces: 12 characters, 300 wide.
		{x0: 100, y0: 800, x1: 175, y1: 830, text: "No.", conf: 50},
		{x0: 200, y0: 800, x1: 250, y1: 830, text: "16", conf: 50},
		{x0: 275, y0: 800, x1: 400, y1: 830, text: "/2026", conf: 50},
		// No confidence given: not counted, not doubted.
		{x0: 100, y0: 950, x1: 160, y1: 980, text: "लागू", conf: -1},
	}
	if len(got) != len(want) {
		t.Fatalf("%d words, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		g, w := got[i], want[i]
		near := func(a, b float64) bool { return a-b < 1e-9 && b-a < 1e-9 }
		if g.text != w.text || !near(g.x0, w.x0) || !near(g.y0, w.y0) || !near(g.x1, w.x1) || !near(g.y1, w.y1) || !near(g.conf, w.conf) {
			t.Errorf("word %d: got %+v, want %+v", i, g, w)
		}
	}

	// The line through two cells is split between them by its words' boxes:
	// the code keeps its spaces and the description starts the next cell.
	hs, vs := mergedGrid()
	tables := buildTables(hs, vs, 300, nil)
	blocks := layoutPage(got[:5], tables)
	if len(blocks) != 1 || !reflect.DeepEqual(blocks[0].Rows, [][]string{{"1701 14 90", "Raw sugar", ""}}) {
		t.Errorf("blocks %+v, want one row with the code and the description in their cells", blocks)
	}

	if _, err := parseIndra([]byte("Traceback (most recent call last):\n")); err == nil {
		t.Error("text that is not JSON was accepted")
	}
	if pages, err := parseIndra(nil); err != nil || len(pages) != 0 {
		t.Errorf("empty output: %v pages, err %v", len(pages), err)
	}
}

func TestChooseEngines(t *testing.T) {
	defer func(f func(string) (string, error)) { lookPath = f }(lookPath)
	found := map[string]bool{}
	lookPath = func(name string) (string, error) {
		if found[name] {
			return name, nil
		}
		return "", exec.ErrNotFound
	}
	t.Setenv("PDFREAD_INDRA", "")
	for _, c := range []struct {
		ocr, indra string // PDFREAD_OCR, and the command that exists
		want       []string
	}{
		{"", "", []string{"tesseract"}},
		{"auto", "", []string{"tesseract"}},
		{"", "indra-ocr", []string{"indra", "tesseract"}},
		{" Auto ", "indra-ocr", []string{"indra", "tesseract"}},
		{"indra", "", []string{"indra"}}, // asked for by name: no silent swap
		{"tesseract", "indra-ocr", []string{"tesseract"}},
		{"TESSERACT", "", []string{"tesseract"}},
		{"easyocr", "indra-ocr", nil},
	} {
		found = map[string]bool{c.indra: true}
		t.Setenv("PDFREAD_OCR", c.ocr)
		got, err := chooseEngines()
		if !reflect.DeepEqual(got, c.want) || (err != nil) != (c.want == nil) {
			t.Errorf("PDFREAD_OCR=%q with %q installed: %v, %v; want %v", c.ocr, c.indra, got, err, c.want)
		}
	}
	// auto looks for the command PDFREAD_INDRA names, not for "indra-ocr".
	found = map[string]bool{"/opt/venv/bin/indra-ocr": true}
	t.Setenv("PDFREAD_OCR", "")
	t.Setenv("PDFREAD_INDRA", "/opt/venv/bin/indra-ocr --cores 2")
	if got, _ := chooseEngines(); !reflect.DeepEqual(got, []string{"indra", "tesseract"}) {
		t.Errorf("with PDFREAD_INDRA set: %v", got)
	}
	if got := indraCmd(); !reflect.DeepEqual(got, []string{"/opt/venv/bin/indra-ocr", "--cores", "2"}) {
		t.Errorf("indraCmd() = %q", got)
	}
}

func TestDoubtBelow(t *testing.T) {
	if doubtBelow("indra") <= doubtBelow("tesseract") || doubtBelow("") != doubtBelow("tesseract") {
		t.Errorf("doubtBelow: indra %v, tesseract %v", doubtBelow("indra"), doubtBelow("tesseract"))
	}
}

func TestShrink(t *testing.T) {
	// 6 wide, 3 high: a white page with a black column two pixels wide,
	// which covers one pixel of the smaller page and a third of the next.
	img := blankGray(6, 3, 255)
	for y := 0; y < 3; y++ {
		img.Pix[y*img.Stride+3], img.Pix[y*img.Stride+4] = 0, 0
	}
	got := shrink(img)
	if got.Rect.Dx() != 4 || got.Rect.Dy() != 2 || !reflect.DeepEqual(got.Pix, []uint8{255, 255, 0, 170, 255, 255, 0, 170}) {
		t.Errorf("shrink: %dx%d %v", got.Rect.Dx(), got.Rect.Dy(), got.Pix)
	}
	if e := shrink(blankGray(2, 2, 0)); e.Rect.Dx() != 0 {
		t.Errorf("an image too small to shrink came out %d wide", e.Rect.Dx())
	}
}

func TestMarkDisagreed(t *testing.T) {
	at := func(x0, x1, y float64, text string) word { return word{x0: x0, y0: y, x1: x1, y1: y + 30, text: text} }
	words := []word{
		at(300, 500, 90, "Dated:"), at(520, 600, 90, "241h"), at(620, 800, 90, "February,"),
		at(300, 400, 150, "‘Free’"), at(420, 500, 150, "Cont"), at(520, 560, 150, "of"),
	}
	// The second reading, in its own pixels (two thirds): the same words
	// with boxes a little off, another reading of the ordinal, another kind
	// of quote, nothing where the scribble was, and "of" only on another line.
	again := []word{
		at(202, 330, 60, "Dated:"), at(348, 399, 60, "24th"), at(415, 530, 60, "February,"),
		at(201, 268, 100, "'Free'"), at(347, 373, 140, "of"),
	}
	markDisagreed(words, again)
	var got []string
	for _, w := range words {
		if w.doubt {
			got = append(got, w.text)
		}
	}
	if want := []string{"241h", "Cont", "of"}; !reflect.DeepEqual(got, want) {
		t.Errorf("marked %q, want %q", got, want)
	}
}

func TestTurnGray(t *testing.T) {
	// 3 wide, 2 high:   1 2 3
	//                   4 5 6
	img := &image.Gray{Pix: []uint8{1, 2, 3, 4, 5, 6}, Stride: 3, Rect: image.Rect(0, 0, 3, 2)}
	for deg, want := range map[int][]uint8{
		90:  {4, 1, 5, 2, 6, 3}, // 2 wide, 3 high
		180: {6, 5, 4, 3, 2, 1},
		270: {3, 6, 2, 5, 1, 4},
	} {
		got := turnGray(img, deg)
		w, h := 2, 3
		if deg == 180 {
			w, h = 3, 2
		}
		if got.Rect.Dx() != w || got.Rect.Dy() != h || !reflect.DeepEqual(got.Pix, want) {
			t.Errorf("turned %d: %dx%d %v, want %dx%d %v", deg, got.Rect.Dx(), got.Rect.Dy(), got.Pix, w, h, want)
		}
	}
}

// indraText is the fake scan as the fake Indra reads it. The line above
// the table scores as clean print; the number in it is marked because the
// two readings of the page differ there.
const indraText = doubtLegend + "\n" +
	"[page 1]\n" +
	"Notification No. [?: 4?] /2026-27\n" +
	"| ITC(HS) Code | Description | Revised Policy |\n" +
	"| --- | --- | --- |\n" +
	"| 4401 31 00 | Wood pellets | Restricted |\n" +
	"| 4401 32 00 | Wood briquettes | Restricted |\n"

// Read with Indra, end to end, with every tool a stand-in.
func TestFakeIndra(t *testing.T) {
	var dirs []string // where Indra was given its images
	watch := func(t *testing.T) {
		inner := command
		command = func(ctx context.Context, limit time.Duration, stdin []byte, name string, args ...string) ([]byte, error) {
			if name == "indra-ocr" {
				if stdin != nil || limit <= 0 || limit > 10*time.Minute {
					t.Errorf("indra-ocr run with stdin %v and limit %v", stdin != nil, limit)
				}
				for _, a := range args {
					if strings.HasSuffix(a, ".png") {
						if _, err := os.Stat(a); err != nil {
							t.Errorf("image not there when Indra runs: %v", err)
						}
						dirs = append(dirs, filepath.Dir(a))
					}
				}
				if got := strings.Join(args[len(args)-8:], " "); !strings.HasPrefix(got, "--mode ocr --no-math --format json --words --out ") {
					t.Errorf("indra-ocr options: %q", got)
				}
			}
			return inner(ctx, limit, stdin, name, args...)
		}
	}
	fakeTools(t, "", "", nil)
	watch(t)
	t.Setenv("PDFREAD_OCR", "indra")
	doc, err := Read(context.Background(), fakePDF)
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.Text(); got != indraText {
		t.Errorf("Text()\n got %q\nwant %q", got, indraText)
	}
	p := doc.Pages[0]
	if p.Method != "ocr" || p.Engine != "indra" || p.Doubtful != 1 || p.Confidence < 97 || p.Confidence > 98.5 || p.Note != "" {
		t.Errorf("page: method %q, engine %q, doubtful %d, confidence %v, note %q", p.Method, p.Engine, p.Doubtful, p.Confidence, p.Note)
	}
	// One run for the page and its table, each at two sizes, and nothing
	// left on disk.
	if len(dirs) != 4 || dirs[0] != dirs[3] {
		t.Errorf("images given to Indra in %q, want four in one directory", dirs)
	}
	for _, d := range dirs {
		if _, err := os.Stat(d); !os.IsNotExist(err) {
			t.Errorf("%s was left behind (%v)", d, err)
		}
	}
	if again, _ := Read(context.Background(), fakePDF); again.Text() != doc.Text() {
		t.Error("the same bytes read twice gave different text")
	}

	// Unset, the choice falls on Indra when its command is there.
	t.Setenv("PDFREAD_OCR", "")
	if doc, _ = Read(context.Background(), fakePDF); doc.Pages[0].Engine != "indra" || doc.Text() != indraText {
		t.Errorf("auto: engine %q, text %q", doc.Pages[0].Engine, doc.Text())
	}
}

// With no choice made, tesseract reads the page when Indra is not installed
// or its run fails. Asked for by name, Indra is not swapped for tesseract.
func TestFakeIndraFallback(t *testing.T) {
	ran := map[string]int{}
	fail := func(_ context.Context, name string) error {
		ran[name]++
		if name == "indra-ocr" {
			return errors.New("models are not downloaded")
		}
		return nil
	}
	fakeTools(t, "", "", fail)
	t.Setenv("PDFREAD_OCR", "auto")
	doc, err := Read(context.Background(), fakePDF)
	if err != nil {
		t.Fatal(err)
	}
	if p := doc.Pages[0]; p.Method != "ocr" || p.Engine != "tesseract" || ran["indra-ocr"] != 1 || !strings.Contains(doc.Text(), "Notification No. [?: 4?] /2026-27") {
		t.Errorf("Indra failing: method %q, engine %q, runs %v, text %q", p.Method, p.Engine, ran, doc.Text())
	}

	t.Setenv("PDFREAD_OCR", "indra")
	doc, err = Read(context.Background(), fakePDF)
	if err != nil {
		t.Fatal(err)
	}
	if p := doc.Pages[0]; p.Method != "none" || p.Engine != "" || !strings.Contains(p.Note, "models are not downloaded") {
		t.Errorf("Indra asked for and failing: %+v", p)
	}

	ran = map[string]int{}
	lookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	t.Setenv("PDFREAD_OCR", "")
	doc, err = Read(context.Background(), fakePDF)
	if err != nil {
		t.Fatal(err)
	}
	if p := doc.Pages[0]; p.Engine != "tesseract" || ran["indra-ocr"] != 0 {
		t.Errorf("Indra not installed: engine %q, runs %v", p.Engine, ran)
	}

	t.Setenv("PDFREAD_OCR", "paddle")
	doc, err = Read(context.Background(), fakePDF)
	if err != nil {
		t.Fatal(err)
	}
	if p := doc.Pages[0]; p.Method != "none" || !strings.Contains(p.Note, "PDFREAD_OCR") {
		t.Errorf("unknown engine: %+v", p)
	}
}

// A page Indra finds lying on its side is turned upright, its rules are
// looked for again and it is read again; if it still will not come out
// upright the page counts as unread. (The stand-in reads the same words
// whichever way the page lies, so only the turn itself is checked here;
// TestIndraTable checks the direction with Indra itself.)
func TestFakeIndraTurned(t *testing.T) {
	fakeTools(t, "", "", nil)
	t.Setenv("PDFREAD_OCR", "indra")
	inner := command
	var sizes []image.Point
	always := false
	command = func(ctx context.Context, limit time.Duration, stdin []byte, name string, args ...string) ([]byte, error) {
		if name != "indra-ocr" {
			return inner(ctx, limit, stdin, name, args...)
		}
		f, err := os.Open(args[0])
		if err != nil {
			return nil, err
		}
		cfg, _, err := image.DecodeConfig(f)
		f.Close()
		if err != nil {
			return nil, err
		}
		sizes = append(sizes, image.Pt(cfg.Width, cfg.Height))
		if len(sizes) == 1 || always {
			return nil, fakeIndra(args, 270)
		}
		return nil, fakeIndra(args, 0)
	}
	doc, err := Read(context.Background(), fakePDF)
	if err != nil {
		t.Fatal(err)
	}
	p := doc.Pages[0]
	if p.Method != "ocr" || p.Engine != "indra" || !strings.Contains(p.Note, "turned by 270 degrees") || !strings.Contains(doc.Text(), "| Wood pellets |") {
		t.Errorf("turned page: %+v, text %q", p, doc.Text())
	}
	if len(sizes) != 2 || sizes[0] != image.Pt(2550, 3300) || sizes[1] != image.Pt(3300, 2550) {
		t.Errorf("Indra was given pages of %v, want the page and then the page turned", sizes)
	}

	always, sizes = true, nil
	doc, err = Read(context.Background(), fakePDF)
	if err != nil {
		t.Fatal(err)
	}
	if p := doc.Pages[0]; p.Method != "none" || !strings.Contains(p.Note, "turned by 270 degrees") || len(sizes) != 2 {
		t.Errorf("page that stays turned: %+v after %d runs", p, len(sizes))
	}
}

// indraRuns skips a test when Indra cannot be run with its models (it is
// not installed, or the models are not downloaded and may not be fetched).
func indraRuns(t *testing.T) {
	t.Helper()
	cmd := indraCmd()
	if err := exec.Command(cmd[0], append(cmd[1:len(cmd):len(cmd)], "--version")...).Run(); err != nil {
		missing(t, "indra-ocr cannot be run (%v): %v", cmd, err)
	}
}

// TestIndraTable reads the test table as a scan would be read, with Indra
// itself (PDFREAD_INDRA; set HF_HUB_OFFLINE=1 to keep it off the network).
func TestIndraTable(t *testing.T) {
	needTools(t, "pdftoppm")
	indraRuns(t)
	ctx := context.Background()
	img, err := render(ctx, tablePDF(true), 1, 300)
	if err != nil {
		t.Fatal(err)
	}
	img, cut, tables, _ := findTables(img, 300)
	words, err := ocrWith(ctx, engineIndra, img, cut, tables, 300)
	if err != nil {
		missing(t, "indra-ocr did not read the page: %v", err)
	}
	want := [][]string{
		{"ITC(HS) Code", "Description", "Revised Policy"},
		{"4401 31 00", "Wood pellets", "Restricted"},
		{"4401 32 00", "Wood briquettes", "Restricted"},
	}
	found := false
	for _, b := range layoutPage(words, tables) {
		if b.Kind == "table" {
			found = true
			if !reflect.DeepEqual(b.Rows, want) {
				t.Errorf("rows %q, want %q", b.Rows, want)
			}
		}
	}
	if !found {
		t.Error("no table found")
	}

	// The same page lying on its side: Indra says so, and how.
	for _, deg := range []int{90, 180, 270} {
		side := turnGray(img, 360-deg) // turned back upright by deg clockwise
		_, err := ocrWith(ctx, engineIndra, side, cut, nil, 300)
		var turned turnedError
		if !errors.As(err, &turned) || turned.degrees != deg {
			t.Errorf("page turned so that %d degrees set it upright: err %v", deg, err)
		}
	}
}
