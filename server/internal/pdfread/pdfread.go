// Package pdfread turns a PDF into compact plain text that a language model
// can read instead of the page images. It is built for government notices:
// a page or three, often a scan with no text layer, usually holding one
// ruled table. Tables are rebuilt from the rules actually drawn on the page,
// so every cell's text lands in its own row and column.
//
// It shells out to poppler (pdfinfo, pdftotext, pdftoppm, pdfimages,
// pdftohtml) and, for scanned pages, to an OCR engine: Indra OCR or
// tesseract. PDFREAD_OCR chooses ("indra", "tesseract", or "auto", the
// default: Indra when its command is found, else tesseract); PDFREAD_INDRA
// and PDFREAD_TESSERACT are their commands. Either engine only reads the
// words: where the cells of a table are is always taken from the rules.
//
// The PDF goes to every tool on its standard input and nothing is written
// to disk, with one exception: Indra reads files, so the page it is to read
// is put in a temporary directory that is removed when the page is done.
//
// Nothing is "corrected": numbers, codes and dates come out as they were
// read. What OCR was unsure of, and whatever on a scan is written in
// coloured ink (the handwritten notification number and date, mostly), is
// marked in the text: see markDoubt.
package pdfread

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"image"
	"math"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// MaxPages is how many pages Read looks at; a longer document is cut there
// and Doc.Note says so.
const MaxPages = 30

// MaxBytes is the largest PDF Read accepts. A notice is a few hundred
// kilobytes; the limit only keeps a wrong upload from being held in memory
// and piped to every tool.
const MaxBytes = 64 << 20

// ReadLimit bounds one whole Read, whatever the caller's context allows:
// every external command has its own limit, but thirty pages of them in a
// row would otherwise add up to hours. When it runs out the pages not yet
// read come back with Method "none".
const ReadLimit = 10 * time.Minute

var readLimit = ReadLimit // shortened in tests

// Doc is a PDF as read.
type Doc struct {
	Pages []Page
	Note  string // set when something was left out, e.g. pages beyond MaxPages
}

// Page is one page. Method says where the words came from: "text" (the
// PDF's text layer), "ocr" (Engine says which one) or "none" (a scan that
// could not be read; Note says why). "none" is not the same as an empty page.
type Page struct {
	Number     int
	Method     string
	Engine     string // which OCR engine read an "ocr" page: "indra" or "tesseract"
	Blocks     []Block
	Confidence float64 // mean OCR word confidence, 0-100; 0 for "text". Indra scores lines, tesseract words: compare only within one engine
	Doubtful   int     // OCR words marked in the text as unsure or handwritten, see markDoubt
	Note       string  // why the page is unread, or less exact than usual
}

// Unread lists the numbers of the pages that could not be read (Method
// "none"). Read returns no error for those, so a caller that needs the
// whole document checks this.
func (d Doc) Unread() []int {
	var out []int
	for _, p := range d.Pages {
		if p.Method == "none" {
			out = append(out, p.Number)
		}
	}
	return out
}

// Block is a paragraph (Kind "text", in Text) or a table (Kind "table", in
// Rows; every row has the same number of cells).
type Block struct {
	Kind string
	Text string
	Rows [][]string

	// How the table was drawn, for joining a table that runs over a page
	// break: whether a rule closed it at the top and at the bottom, and the
	// widths of its columns in points.
	openTop, openBottom bool
	widths              []float64
}

// Read reads a PDF. It returns an error only when the file cannot be read as
// a PDF at all or ctx ends; a page that cannot be read comes back with
// Method "none" (see Doc.Unread).
func Read(ctx context.Context, pdf []byte) (Doc, error) {
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		return Doc{}, errors.New("pdfread: not a PDF")
	}
	if len(pdf) > MaxBytes {
		return Doc{}, fmt.Errorf("pdfread: PDF is %d bytes, more than the %d allowed", len(pdf), MaxBytes)
	}
	caller := ctx
	ctx, cancel := context.WithTimeout(ctx, readLimit)
	defer cancel()

	info, err := command(ctx, time.Minute, pdf, "pdfinfo", "-")
	if err != nil {
		return Doc{}, fmt.Errorf("pdfread: pdfinfo (is poppler-utils installed?): %w", err)
	}
	total := 0
	if m := regexp.MustCompile(`(?m)^Pages:\s+(\d+)`).FindSubmatch(info); m != nil {
		total, _ = strconv.Atoi(string(m[1]))
	}
	last := strconv.Itoa(MaxPages)
	xml, err := command(ctx, 2*time.Minute, pdf, "pdftotext", "-bbox-layout", "-l", last, "-", "-")
	if err != nil {
		return Doc{}, fmt.Errorf("pdfread: pdftotext: %w", err)
	}
	layers := parseBBox(string(xml))
	// These two only refine the choice between text layer and OCR, so a
	// failure here is not a failure to read. pdftohtml wants an output name
	// when it reads standard input; with -stdout it never writes to it.
	images, _ := command(ctx, time.Minute, pdf, "pdfimages", "-list", "-l", last, "-")
	shown, err := command(ctx, time.Minute, pdf, "pdftohtml", "-xml", "-i", "-stdout", "-l", last, "-", "unused")
	markScans(layers, string(images), visibleChars(string(shown)), err == nil)

	var doc Doc
	if total > MaxPages {
		doc.Note = fmt.Sprintf("only the first %d of %d pages were read", MaxPages, total)
	}
	for i, layer := range layers {
		if err := caller.Err(); err != nil {
			return Doc{}, err
		}
		if ctx.Err() != nil { // our own limit: say so, keep what was read
			doc.Pages = append(doc.Pages, Page{Number: i + 1, Method: "none",
				Note: fmt.Sprintf("the time limit of %s for one document ran out before this page", ReadLimit)})
			continue
		}
		doc.Pages = append(doc.Pages, readPage(ctx, pdf, i+1, layer))
	}
	if err := caller.Err(); err != nil {
		return Doc{}, err
	}
	joinAcrossPages(doc.Pages)
	for _, p := range doc.Pages {
		for i := range p.Blocks {
			p.Blocks[i].Rows = dropEmptyColumns(p.Blocks[i].Rows)
		}
	}
	return doc, nil
}

// ReadFile reads the PDF at path.
func ReadFile(ctx context.Context, path string) (Doc, error) {
	if st, err := os.Stat(path); err == nil && st.Size() > MaxBytes {
		return Doc{}, fmt.Errorf("pdfread: %s is %d bytes, more than the %d allowed", path, st.Size(), MaxBytes)
	}
	pdf, err := os.ReadFile(path)
	if err != nil {
		return Doc{}, err
	}
	return Read(ctx, pdf)
}

// textLayer is one page of pdftotext -bbox-layout: the page size and the
// words, in points.
type textLayer struct {
	w, h  float64
	words []word
	// scanned: the page is a picture of a sheet of paper. Any text layer
	// on it was put there by the scanner's own OCR.
	scanned bool
}

// markScans marks the pages that are a picture of a sheet of paper: one
// image covers the page (from "pdfimages -list") and none of the page's text
// is drawn visibly. A scanner's OCR layer is invisible text laid over the
// picture, while a born-digital page with a full-page letterhead or
// watermark behind it draws its text for the eye, and that text is exact
// and must not be swapped for OCR. Without pdftohtml (known false) the
// image alone decides.
//
// pdfimages columns: page num type width height color comp bpc enc interp
// object ID x-ppi y-ppi ...
func markScans(layers []textLayer, list string, visible map[int]int, known bool) {
	for _, row := range strings.Split(list, "\n") {
		f := strings.Fields(row)
		if len(f) < 14 || f[2] != "image" {
			continue
		}
		var n [5]float64 // page, width, height, x-ppi, y-ppi
		ok := true
		for i, col := range []int{0, 3, 4, 12, 13} {
			v, err := strconv.ParseFloat(f[col], 64)
			n[i], ok = v, ok && err == nil && v > 0
		}
		p := int(n[0]) - 1
		if !ok || p >= len(layers) || layers[p].w == 0 || layers[p].h == 0 {
			continue
		}
		if known && visible[p+1] >= scanChars {
			continue
		}
		if area := (n[1] / n[3] * 72) * (n[2] / n[4] * 72); area >= 0.7*layers[p].w*layers[p].h {
			layers[p].scanned = true
		}
	}
}

var (
	htmlPageRe = regexp.MustCompile(`<page number="(\d+)"`)
	htmlTextRe = regexp.MustCompile(`<text [^>]*>(.*)</text>`)
	htmlTagRe  = regexp.MustCompile(`<[^>]*>`)
)

// visibleChars counts, per page, the characters of "pdftohtml -xml", which
// leaves out invisible text unless asked for it.
func visibleChars(xml string) map[int]int {
	out := map[int]int{}
	page := 0
	for _, row := range strings.Split(xml, "\n") {
		if m := htmlPageRe.FindStringSubmatch(row); m != nil {
			page, _ = strconv.Atoi(m[1])
		} else if m := htmlTextRe.FindStringSubmatch(row); m != nil {
			text := html.UnescapeString(htmlTagRe.ReplaceAllString(m[1], ""))
			out[page] += len([]rune(strings.Join(strings.Fields(text), "")))
		}
	}
	return out
}

var (
	pageRe = regexp.MustCompile(`<page width="([\d.]+)" height="([\d.]+)"`)
	wordRe = regexp.MustCompile(`<word xMin="([-\d.]+)" yMin="([-\d.]+)" xMax="([-\d.]+)" yMax="([-\d.]+)">(.*?)</word>`)
)

func parseBBox(xhtml string) []textLayer {
	var out []textLayer
	for _, row := range strings.Split(xhtml, "\n") {
		if m := pageRe.FindStringSubmatch(row); m != nil {
			w, _ := strconv.ParseFloat(m[1], 64)
			h, _ := strconv.ParseFloat(m[2], 64)
			out = append(out, textLayer{w: w, h: h})
			continue
		}
		m := wordRe.FindStringSubmatch(row)
		if m == nil || len(out) == 0 {
			continue
		}
		var n [4]float64
		for i := range n {
			n[i], _ = strconv.ParseFloat(m[i+1], 64)
		}
		text := strings.Join(strings.Fields(html.UnescapeString(m[5])), " ")
		if text == "" {
			continue
		}
		p := &out[len(out)-1]
		p.words = append(p.words, word{x0: n[0], y0: n[1], x1: n[2], y1: n[3], text: text})
	}
	return out
}

// scanChars: a page whose text layer has fewer characters than this is
// treated as a scan (a stray page number or stamp is not a text layer).
const scanChars = 20

// doubtBelow: an OCR word with less confidence than this is marked in the
// text (see markDoubt). The two engines score differently, so each has its
// own mark on the same 0-100 scale.
//
// Tesseract scores a word. On the notices this was built against its
// misread handwritten numbers and dates score under 30 and clean print over
// 85, and about one word in twenty falls below 60.
//
// Indra scores a line, and every word of the line carries that score. On
// the same notices 95 printed lines in 100 score 93.6 or more. Below 92 lie
// what it made of signatures and rows of asterisks ("Cont", "de de de",
// 50 to 85), its misreadings "(ii)." for "(iii)." and "- Wood" for
// "-- Wood" (90, 89), a handwritten date (89), and three lines it read
// right. A line of clean print with one handwritten number in it scores as
// print (95 to 98), so this score alone leaves most of Indra's misread
// handwriting unmarked: see markDisagreed and markPen for what catches it.
func doubtBelow(engine string) float64 {
	if engine == engineIndra {
		return 92
	}
	return 60
}

// joinNotes joins two notes about a page; either may be empty.
func joinNotes(a, b string) string {
	if a == "" || b == "" {
		return a + b
	}
	return a + "; " + b
}

// lowConfidence: a page whose mean OCR confidence is below this says so in
// its Note.
const lowConfidence = 80

// readPage reads one page. Everything is worked out in the pixels of the
// page rendered at dpi: the ruled lines come from that image whether the
// words come from the text layer or from OCR.
func readPage(ctx context.Context, pdf []byte, number int, layer textLayer) Page {
	page := Page{Number: number, Method: "text"}
	chars := 0
	for _, w := range layer.words {
		chars += len([]rune(w.text))
	}
	scan := chars < scanChars

	dpi := pageDPI(layer)
	img, err := render(ctx, pdf, number, dpi)
	if err != nil {
		if scan {
			page.Method, page.Note = "none", "page could not be rendered: "+err.Error()
			return page
		}
		page.Note = "page could not be rendered, so ruled tables were not looked for: " + err.Error()
		page.Blocks = layoutPage(scaleWords(layer.words, float64(dpi)/72), nil)
		return page
	}
	img, cut, tables, rot := findTables(img, float64(dpi))
	words := scaleWords(layer.words, float64(dpi)/72)
	if rot != nil { // the page was turned level: move the text layer's words with it
		for i, w := range words {
			cx, cy := rot.level(w.cx(), w.cy())
			words[i].x0, words[i].x1 = w.x0+cx-w.cx(), w.x1+cx-w.cx()
			words[i].y0, words[i].y1 = w.y0+cy-w.cy(), w.y1+cy-w.cy()
		}
	}
	// A scanner's text layer is its own quick OCR. On the notices this was
	// built against it reads "lndia" for "India", "rrc (HS)" for "ITC (HS)",
	// "2.O1" for "2.01" and "[/ay,2026" for "May, 2026", and it gives no
	// confidence, so nothing in it can be marked as doubtful. So a scanned
	// page is read again with an OCR engine when one can be run, and the
	// scanner's layer is the fallback.
	if scan || layer.scanned {
		read, engine, err := ocrPage(ctx, img, cut, tables, dpi)
		turn := 0 // degrees the page was turned by to stand upright
		var turned turnedError
		if errors.As(err, &turned) {
			// The sheet went through the scanner sideways or upside down.
			// Turned upright it is a page like any other: its rules are
			// looked for again and it is read again. Only the scanner's
			// own text layer cannot follow, so the turn is kept only when
			// the reading succeeds.
			up, upCut, upTables, _ := findTables(turnGray(img, turned.degrees), float64(dpi))
			if read, engine, err = ocrPage(ctx, up, upCut, upTables, dpi); err == nil {
				tables, turn = upTables, turned.degrees
				page.Note = fmt.Sprintf("the page was scanned turned by %d degrees and was read upright", turned.degrees)
			}
		}
		switch {
		case err == nil:
			words, page.Method, page.Engine = read, "ocr", engine
			// What was written with a pen is doubted whatever the engine
			// made of it. Only an upright page is looked at: a sheet that
			// lay on its side was levelled twice, before and after the turn.
			if turn == 0 {
				markPen(words, renderPen(ctx, pdf, number, dpi), rot, dpi)
			}
			var sum float64
			n := 0
			for i, w := range words {
				if w.conf >= 0 { // -1: not read by OCR, a dash found in the pixels
					sum, n = sum+w.conf, n+1
					if w.conf < doubtBelow(engine) {
						words[i].doubt = true
					}
				}
				if words[i].doubt {
					page.Doubtful++
				}
			}
			if n > 0 {
				page.Confidence = math.Round(sum/float64(n)*10) / 10
				if page.Confidence < lowConfidence {
					page.Note = joinNotes(page.Note, fmt.Sprintf("OCR confidence is low (%.0f of 100)", page.Confidence))
				}
			}
		case scan:
			page.Method, page.Note = "none", "scanned page, and OCR could not be run: "+err.Error()
			return page
		default:
			page.Note = "scanned page read from the scanner's own text layer, which is less exact; OCR could not be run: " + err.Error()
		}
	}
	page.Blocks = layoutPage(words, tables)
	return page
}

// pageDPI is the resolution a page is rendered at: 300 dpi is what tesseract
// likes; an oversized sheet is rendered coarser so the image stays a
// workable size.
func pageDPI(layer textLayer) int {
	if long := math.Max(layer.w, layer.h); long > 0 && long/72*300 > 6000 {
		return int(6000 * 72 / long)
	}
	return 300
}

func scaleWords(ws []word, k float64) []word {
	out := make([]word, len(ws))
	for i, w := range ws {
		w.x0, w.y0, w.x1, w.y1 = w.x0*k, w.y0*k, w.x1*k, w.y1*k
		out[i] = w
	}
	return out
}

// render draws one page as a gray image. pdftoppm is asked for its native
// PGM: its PNG writer takes about twenty seconds a page on stdout, PGM a
// third of a second.
func render(ctx context.Context, pdf []byte, number, dpi int) (*image.Gray, error) {
	n := strconv.Itoa(number)
	out, err := command(ctx, 2*time.Minute, pdf, "pdftoppm", "-r", strconv.Itoa(dpi), "-gray", "-f", n, "-l", n, "-")
	if err != nil {
		return nil, err
	}
	return parsePGM(out)
}

// parsePGM reads a binary 8-bit PGM: "P5", width, height and 255 separated
// by whitespace, one more whitespace byte, then the pixels.
func parsePGM(b []byte) (*image.Gray, error) {
	bad := errors.New("pdftoppm did not return an 8-bit PGM")
	if !bytes.HasPrefix(b, []byte("P5")) {
		return nil, bad
	}
	i := 2
	var n [3]int // width, height, maximum value
	for f := range n {
		for i < len(b) && (b[i] == ' ' || b[i] == '\n' || b[i] == '\r' || b[i] == '\t') {
			i++
		}
		start := i
		for i < len(b) && b[i] >= '0' && b[i] <= '9' {
			n[f] = n[f]*10 + int(b[i]-'0')
			i++
		}
		if i == start || i-start > 6 {
			return nil, bad
		}
	}
	i++
	w, h := n[0], n[1]
	if n[2] != 255 || w == 0 || h == 0 || len(b)-i < w*h {
		return nil, bad
	}
	return &image.Gray{Pix: b[i : i+w*h], Stride: w, Rect: image.Rect(0, 0, w, h)}, nil
}

// command runs one external command; tests replace it to stand in for the
// tools.
var command = run1

// waitDelay is how long a command gets to go away after it was told to
// stop, before it is killed and its pipes are closed.
var waitDelay = 5 * time.Second

// run1 runs one external command with its own time limit and returns its
// stdout. The error carries the first line of stderr, which is where these
// tools say what went wrong.
//
// When the time runs out or ctx ends the command is first asked to stop
// (SIGTERM) and killed waitDelay later. Asking matters for a wrapper: a
// killed "docker run" leaves its container running, while a terminated one
// passes the signal on (the container needs --init for tesseract, as its
// process 1, to act on it). The delay also bounds the wait for a wrapper
// whose child still holds the output pipe open.
func run1(ctx context.Context, limit time.Duration, stdin []byte, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	// Reading happens on this machine only. Indra fetches its models from Hugging Face when they
	// are missing; that is a set-up step (docs/SETUP.md), never something a read may do on its
	// own, so the tools are told to stay offline unless the environment says otherwise.
	if _, set := os.LookupEnv("HF_HUB_OFFLINE"); !set {
		cmd.Env = append(os.Environ(), "HF_HUB_OFFLINE=1")
	}
	cmd.Cancel = func() error {
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
	cmd.WaitDelay = waitDelay
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if ctx.Err() != nil { // whatever it managed to print is not the whole answer
		return nil, fmt.Errorf("%s: %w", name, ctx.Err())
	}
	if err != nil {
		if msg, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n"); msg != "" {
			return nil, fmt.Errorf("%s: %w: %s", name, err, msg)
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}

// joinAcrossPages stitches a table that runs over page breaks, however many.
// A table is carried on by the first table of the next page when both have
// the same column widths and either
//
//   - the next part has no top rule (its column lines start in mid-air),
//     which is how a row cut by the break is drawn; or
//   - the next part is the first thing on its page and nothing but a
//     footer follows the earlier part: the break fell between two rows.
//
// Only a cut row is put back together cell by cell, and only when the text
// agrees that it was cut: its second half has an empty cell where the first
// half has text (a cell that finished before the break). Two halves that
// both fill every cell are kept as two rows, since fusing two complete rows
// would put two tariff lines in one. The first page closes its part with a
// rule or not, depending on who drew the table, so that is not asked for.
func joinAcrossPages(pages []Page) {
	const footer = 40 // characters of text after a table that may be a page footer
	var tail *Block   // the table a later page may carry on
	after := 0        // characters of text after tail on its last page
	for p := range pages {
		blocks := pages[p].Blocks
		first := -1
		for i, b := range blocks {
			if b.Kind == "table" {
				first = i
				break
			}
		}
		if first < 0 {
			tail = nil
			continue
		}
		if b := blocks[first]; tail != nil && sameWidths(tail.widths, b.widths) && (b.openTop || (first == 0 && after <= footer)) {
			rows := b.Rows
			if last := tail.Rows[len(tail.Rows)-1]; b.openTop && cutRow(last, rows[0]) {
				for c := range last {
					last[c] = joinLines([]string{last[c], rows[0][c]})
				}
				rows = rows[1:]
			}
			tail.Rows = append(tail.Rows, rows...)
			tail.openBottom = b.openBottom
			blocks = append(blocks[:first:first], blocks[first+1:]...)
			pages[p].Blocks = blocks
		} else {
			tail = nil
		}
		// The table to carry on from here is the last one on this page; when
		// the page held nothing but a continuation it is still tail.
		at := -1
		for i, b := range blocks {
			if b.Kind == "table" {
				at = i
			}
		}
		if at >= 0 {
			tail = &blocks[at]
		} else {
			at = first - 1 // text from where the absorbed table stood
		}
		after = 0
		for _, b := range blocks[at+1:] {
			after += len([]rune(b.Text))
		}
	}
}

// cutRow reports whether b is the second half of row a rather than a row of
// its own: somewhere a has text and b has none.
func cutRow(a, b []string) bool {
	for c := range a {
		if c < len(b) && a[c] != "" && b[c] == "" {
			return true
		}
	}
	return false
}

// sameWidths compares the column widths (in points) of two tables. Two
// scans of the same table differ by a point or two.
func sameWidths(a, b []float64) bool {
	if len(a) != len(b) || len(a) < 2 {
		return false
	}
	for i := range a {
		if math.Abs(a[i]-b[i]) > 5 {
			return false
		}
	}
	return true
}

// dropEmptyColumns removes the columns of a table that hold no text in any
// row: they are spacing, not data. It runs after the parts of a table have
// been joined, because a part may leave a column empty that the whole table
// uses.
func dropEmptyColumns(rows [][]string) [][]string {
	if len(rows) == 0 {
		return rows
	}
	used := make([]bool, len(rows[0]))
	all := true
	for _, row := range rows {
		for c, s := range row {
			if c < len(used) && s != "" {
				used[c] = true
			}
		}
	}
	for _, u := range used {
		all = all && u
	}
	if all {
		return rows
	}
	out := make([][]string, len(rows))
	for i, row := range rows {
		out[i] = []string{}
		for c, s := range row {
			if c < len(used) && used[c] {
				out[i] = append(out[i], s)
			}
		}
	}
	return out
}

// sameAsAbove replaces, in Text, a long cell that repeats the cell above it
// (a cell merged across rows). It says the same thing in fewer tokens.
const sameAsAbove = "(as above)"

// doubtLegend explains the marks of markDoubt, once, at the top of Text.
const doubtLegend = "[note: [?: ...] holds words the OCR was unsure of, often handwriting; check them against the source]"

// Text is the compact form meant for a language model: a "[page N]" marker
// per page, one paragraph per line, tables as pipe rows with a separator
// after the first row. A page that was not read, or was read less exactly
// than usual, says so after its marker, so a reader of the text alone can
// tell it from a good one.
func (d Doc) Text() string {
	var b strings.Builder
	if d.Note != "" {
		fmt.Fprintf(&b, "[note: %s]\n", d.Note)
	}
	for _, p := range d.Pages {
		if p.Doubtful > 0 {
			b.WriteString(doubtLegend + "\n")
			break
		}
	}
	for _, p := range d.Pages {
		fmt.Fprintf(&b, "[page %d]", p.Number)
		switch {
		case p.Method == "none":
			fmt.Fprintf(&b, " not read: %s", oneLine(p.Note))
		case p.Note != "":
			fmt.Fprintf(&b, " note: %s", oneLine(p.Note))
		}
		b.WriteByte('\n')
		for _, blk := range p.Blocks {
			if blk.Kind != "table" {
				b.WriteString(oneLine(blk.Text))
				b.WriteByte('\n')
				continue
			}
			for r, row := range blk.Rows {
				b.WriteByte('|')
				for c, cell := range row {
					if r > 0 && len(cell) > 3*len(sameAsAbove) && c < len(blk.Rows[r-1]) && blk.Rows[r-1][c] == cell {
						cell = sameAsAbove
					}
					b.WriteByte(' ')
					// A pipe inside a cell would read as a column break.
					b.WriteString(strings.ReplaceAll(oneLine(cell), "|", `\|`))
					b.WriteString(" |")
				}
				b.WriteByte('\n')
				if r == 0 {
					b.WriteString("|" + strings.Repeat(" --- |", len(row)) + "\n")
				}
			}
		}
	}
	return b.String()
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
