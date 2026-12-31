package pdfread

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// tesseractCmd is the command that runs tesseract, from PDFREAD_TESSERACT,
// so it can be a wrapper such as
//
//	docker run --rm -i --init some-image tesseract
//
// (--init so that a time limit stops the container, see run1). The page
// goes in on stdin and the TSV comes back on stdout, so a wrapper needs no
// file mounts. The value is split on spaces; a part that holds a space is
// put in single or double quotes ('/opt/my tools/tesseract'). No shell is
// involved.
func tesseractCmd() []string {
	if f := splitCommand(os.Getenv("PDFREAD_TESSERACT")); len(f) > 0 {
		return f
	}
	return []string{"tesseract"}
}

// splitCommand splits a command line into words the way a shell would for
// the plain cases: spaces separate, quotes group, a backslash outside
// single quotes takes the next character as it is.
func splitCommand(s string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	open := false // a word has started, even if it is empty ("")
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch {
		case quote != 0 && c == quote:
			quote = 0
		case c == '\\' && quote != '\'' && i+1 < len(r):
			i++
			cur.WriteRune(r[i])
			open = true
		case quote != 0:
			cur.WriteRune(c)
		case c == '\'' || c == '"':
			quote, open = c, true
		case c == ' ' || c == '\t' || c == '\n':
			if open {
				out = append(out, cur.String())
				cur.Reset()
				open = false
			}
		default:
			cur.WriteRune(c)
			open = true
		}
	}
	if open {
		out = append(out, cur.String())
	}
	return out
}

// tesseract reads one image and returns its words. psm is tesseract's page
// segmentation mode: 3 for a whole page, 6 for one block of text.
func tesseract(ctx context.Context, img *image.Gray, dpi, psm int) ([]word, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	cmd := tesseractCmd()
	args := append(cmd[1:len(cmd):len(cmd)], "stdin", "stdout", "--dpi", strconv.Itoa(dpi), "--psm", strconv.Itoa(psm), "tsv")
	out, err := command(ctx, 3*time.Minute, buf.Bytes(), cmd[0], args...)
	if err != nil {
		return nil, err
	}
	return parseTSV(string(out)), nil
}

// parseTSV reads tesseract's TSV. Each word takes its left and right from
// its own box but its top and bottom from the box of the text line it is
// on: a comma, a dash and a capital letter then share one vertical centre,
// which is what line grouping needs.
func parseTSV(tsv string) []word {
	var out []word
	var top, bottom float64
	for _, row := range strings.Split(tsv, "\n") {
		f := strings.Split(strings.TrimRight(row, "\r"), "\t")
		if len(f) < 12 {
			continue
		}
		n := make([]float64, 11)
		ok := true
		for i := range n {
			v, err := strconv.ParseFloat(f[i], 64)
			if err != nil {
				ok = false // the header row
				break
			}
			n[i] = v
		}
		if !ok {
			continue
		}
		switch int(n[0]) {
		case 4:
			top, bottom = n[7], n[7]+n[9]
		case 5:
			text := strings.Join(strings.Fields(strings.Join(f[11:], " ")), " ")
			if text == "" {
				continue
			}
			w := word{x0: n[6], y0: n[7], x1: n[6] + n[8], y1: n[7] + n[9], text: text, conf: n[10]}
			if bottom > top {
				w.y0, w.y1 = top, bottom
			}
			out = append(out, w)
		}
	}
	return out
}

func cloneGray(img *image.Gray) *image.Gray {
	c := image.NewGray(img.Rect)
	copy(c.Pix, img.Pix)
	return c
}

func blankGray(w, h int, shade uint8) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = shade
	}
	return img
}

// slot is where one cell sits in a stack image: rows y0..y1 of the stack,
// and the shift that takes stack coordinates back to the page.
type slot struct {
	y0, y1 int
	dx, dy float64
	crop   image.Rectangle // the cell on the page
	words  int             // how many words OCR found in it
}

// stackCells copies every non-empty cell of a table into one tall image,
// one cell under the other with white between. Read that way a cell's text
// can never run into its neighbour's, however tightly the table is set, and
// the whole table still costs a single OCR call. img must already have the
// table's rules erased.
func stackCells(img *image.Gray, t *table, cut, fill uint8) (*image.Gray, []slot) {
	const inset, pad, gap = 1, 40, 60
	type crop struct{ x0, y0, x1, y1 int }
	var crops []crop
	width, height := 0, gap
	for _, id := range t.cells() {
		x0, y0, x1, y1 := t.cellRect(id)
		c := crop{x0 + inset, y0 + inset, x1 - inset, y1 - inset}
		c.x0, c.y0 = max(c.x0, 0), max(c.y0, 0)
		c.x1, c.y1 = min(c.x1, img.Rect.Dx()), min(c.y1, img.Rect.Dy())
		if c.x1 <= c.x0 || c.y1 <= c.y0 {
			continue
		}
		ink := 0
		for y := c.y0; y < c.y1; y++ {
			for _, v := range img.Pix[y*img.Stride+c.x0 : y*img.Stride+c.x1] {
				if v <= cut {
					ink++
				}
			}
		}
		if ink < 12 { // empty cell: nothing to read
			continue
		}
		crops = append(crops, c)
		width = max(width, c.x1-c.x0)
		height += c.y1 - c.y0 + gap
	}
	if len(crops) == 0 {
		return nil, nil
	}
	stack := blankGray(width+2*pad, height, fill)
	slots := make([]slot, len(crops))
	y := gap
	for i, c := range crops {
		for r := 0; r < c.y1-c.y0; r++ {
			copy(stack.Pix[(y+r)*stack.Stride+pad:], img.Pix[(c.y0+r)*img.Stride+c.x0:(c.y0+r)*img.Stride+c.x1])
		}
		slots[i] = slot{y0: y - gap/2, y1: y + c.y1 - c.y0 + gap/2, dx: float64(c.x0 - pad), dy: float64(c.y0 - y),
			crop: image.Rect(c.x0, c.y0, c.x1, c.y1)}
		y += c.y1 - c.y0 + gap
	}
	return stack, slots
}

// turnedError: the OCR engine found the page lying on its side or upside
// down. degrees is how far its content is turned counter-clockwise (90, 180
// or 270), so turning the image clockwise by as much sets it upright.
type turnedError struct{ degrees int }

func (e turnedError) Error() string {
	return fmt.Sprintf("the page is turned by %d degrees", e.degrees)
}

// turnGray turns an image clockwise by 90, 180 or 270 degrees.
func turnGray(img *image.Gray, degrees int) *image.Gray {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	var out *image.Gray
	if degrees == 180 {
		out = image.NewGray(image.Rect(0, 0, w, h))
	} else {
		out = image.NewGray(image.Rect(0, 0, h, w))
	}
	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+w]
		for x, v := range row {
			switch degrees {
			case 90:
				out.Pix[x*out.Stride+h-1-y] = v
			case 180:
				out.Pix[(h-1-y)*out.Stride+w-1-x] = v
			default:
				out.Pix[(w-1-x)*out.Stride+y] = v
			}
		}
	}
	return out
}

// The OCR engines.
const (
	engineIndra     = "indra"
	engineTesseract = "tesseract"
)

// lookPath finds a command; tests replace it.
var lookPath = exec.LookPath

// chooseEngines says which OCR engines to try, in order, from PDFREAD_OCR:
// "indra" or "tesseract" for that one alone; unset or "auto" for Indra when
// its command can be found, with tesseract behind it should the run fail,
// and tesseract alone otherwise.
func chooseEngines() ([]string, error) {
	switch v := strings.ToLower(strings.TrimSpace(os.Getenv("PDFREAD_OCR"))); v {
	case engineIndra, engineTesseract:
		return []string{v}, nil
	case "", "auto":
		if _, err := lookPath(indraCmd()[0]); err == nil {
			return []string{engineIndra, engineTesseract}, nil
		}
		return []string{engineTesseract}, nil
	default:
		return nil, fmt.Errorf("PDFREAD_OCR=%q: want indra, tesseract or auto", v)
	}
}

// ocrPage reads a scanned page with the engine PDFREAD_OCR asks for and
// says which one read it. A turnedError means the page must be turned
// upright first.
func ocrPage(ctx context.Context, img *image.Gray, cut uint8, tables []*table, dpi int) ([]word, string, error) {
	engines, err := chooseEngines()
	if err != nil {
		return nil, "", err
	}
	var errs []string
	for _, e := range engines {
		words, err := ocrWith(ctx, e, img, cut, tables, dpi)
		if err == nil {
			if len(errs) > 0 { // a broken first engine must not go unnoticed behind a working second one
				slog.Warn("pdfread: page read by the fallback engine", "engine", e, "earlier", strings.Join(errs, "; "))
			}
			return words, e, nil
		}
		if errors.As(err, new(turnedError)) {
			return nil, e, err // for the caller to turn the page and come back
		}
		errs = append(errs, err.Error())
		if ctx.Err() != nil {
			break
		}
	}
	return nil, "", errors.New(strings.Join(errs, "; "))
}

// ocrWith reads a scanned page with one engine. The running text is read
// from the page with the tables blanked out; each table is read from its
// stack of cells and its words are moved back to where they stood on the
// page. Tesseract takes one image a run, Indra all of them in one.
//
// Both engines read a table from the stack. Indra reads a whole page well,
// and its word boxes do line up with the grid, but where two columns are set
// tight it takes a row of both cells for one line and leaves out the space
// at the border: "Notification" and "Tonnes" in neighbouring cells came back
// as the single word "NotificationTonnes", "13," and "be" as "13,be". A word
// like that has one box and cannot be cut. That happened in four of the
// fifteen notices this was tried on and in none of them from the stack.
func ocrWith(ctx context.Context, engine string, img *image.Gray, cut uint8, tables []*table, dpi int) ([]word, error) {
	clean, fill := cloneGray(img), paper(img, cut)
	for _, t := range tables {
		eraseLines(clean, cut, fill, t.hs, false)
		eraseLines(clean, cut, fill, t.vs, true)
	}
	page := cloneGray(clean)
	for _, t := range tables {
		const grow = 6
		for y := max(t.ys[0]-grow, 0); y < min(t.ys[len(t.ys)-1]+grow, page.Rect.Dy()); y++ {
			x0, x1 := max(t.xs[0]-grow, 0), min(t.xs[len(t.xs)-1]+grow, page.Rect.Dx())
			for x := x0; x < x1; x++ {
				page.Pix[y*page.Stride+x] = fill
			}
		}
	}
	imgs := []*image.Gray{page}
	var stacks [][]slot // of the tables that have anything to read
	var owner []int     // the table each stack is of
	for i, t := range tables {
		if stack, slots := stackCells(clean, t, cut, fill); stack != nil {
			imgs, stacks, owner = append(imgs, stack), append(stacks, slots), append(owner, i)
		}
	}
	var read [][]word
	if engine == engineIndra {
		// Every image goes in twice, the second time smaller: see
		// markDisagreed.
		n := len(imgs)
		both := imgs[:n:n]
		for _, im := range imgs {
			both = append(both, shrink(im))
		}
		all, turns, err := indra(ctx, both)
		if err != nil {
			return nil, err
		}
		for i, deg := range turns[:n] {
			switch {
			case deg != 0 && i == 0:
				return nil, turnedError{deg}
			case deg != 0: // upright cells cut from an upright page: Indra misjudged
				return nil, fmt.Errorf("indra: table %d was read as if turned by %d degrees", owner[i-1]+1, deg)
			}
		}
		read = all[:n]
		for i := range read {
			if turns[n+i] == 0 {
				markDisagreed(read[i], all[n+i])
			}
		}
	} else {
		for i, im := range imgs {
			psm := 6
			if i == 0 {
				psm = 3
			}
			ws, err := tesseract(ctx, im, dpi, psm)
			if err != nil {
				if i > 0 {
					err = fmt.Errorf("table %d: %w", owner[i-1]+1, err)
				}
				return nil, err
			}
			read = append(read, ws)
		}
	}
	words := read[0]
	for k, slots := range stacks {
		for _, w := range read[k+1] {
			// What is left of a rule at a cell's edge reads as a bar,
			// an underscore or a tilde standing alone. Those are dropped;
			// a lone "-" or "." is kept, it can be a cell's whole content.
			if strings.Trim(w.text, "|_~") == "" {
				continue
			}
			for i, s := range slots {
				if cy := w.cy(); cy >= float64(s.y0) && cy < float64(s.y1) {
					w.x0, w.x1 = w.x0+s.dx, w.x1+s.dx
					w.y0, w.y1 = w.y0+s.dy, w.y1+s.dy
					words = append(words, w)
					slots[i].words++
					break
				}
			}
		}
		// Tesseract passes over a cell that holds nothing but a dash, and
		// "-" in a policy table is an answer ("no condition"), not a blank.
		for _, s := range slots {
			if s.words == 0 {
				if box, ok := loneDash(clean, s.crop, cut, dpi); ok {
					words = append(words, word{float64(box.Min.X), float64(box.Min.Y), float64(box.Max.X), float64(box.Max.Y), "-", -1, false})
				}
			}
		}
	}
	return dashRuns(clean, words, fill, dpi), nil
}

// loneDash reports whether the only ink in a cell is one short flat bar,
// and where. The cell's edges are left out: rule residue lives there.
func loneDash(img *image.Gray, cell image.Rectangle, cut uint8, dpi int) (image.Rectangle, bool) {
	cell = cell.Inset(dpi / 40)
	box, ink := image.Rectangle{}, 0
	for y := cell.Min.Y; y < cell.Max.Y; y++ {
		for x := cell.Min.X; x < cell.Max.X; x++ {
			if img.Pix[y*img.Stride+x] <= cut {
				box = box.Union(image.Rect(x, y, x+1, y+1))
				ink++
			}
		}
	}
	w, h := box.Dx(), box.Dy()
	flat := h > 0 && h <= dpi/25 && w >= 2*h && w >= dpi/40 && w <= dpi/3
	return box, flat && ink*2 >= w*h
}

// dashRuns counts the dashes of every word that is nothing but hyphens in
// the pixels, and writes as many. OCR is poor at that count and it carries
// meaning: in a tariff schedule "-- Other" sits a level below "- Other".
// Indra reads any run of hyphens as one ("Onions: ---- Other" came back as
// "Onions: - Other" on three of the fifteen notices this was built against),
// tesseract adds or drops one ("---" for "--"). Hyphens set side by side
// are separate bars of ink with a sliver of paper between them, so they can
// be counted. Where the pixels are not that clear the word is left as read.
// img is the page with the rules of its tables erased.
func dashRuns(img *image.Gray, words []word, fill uint8, dpi int) []word {
	out := words[:0]
	var seen []image.Rectangle // the runs already counted
words:
	for _, w := range words {
		if w.conf < 0 || strings.Trim(w.text, "-") != "" {
			out = append(out, w)
			continue
		}
		n, run, ok := countDashes(img, w, fill, dpi)
		if !ok {
			out = append(out, w)
			continue
		}
		for _, s := range seen {
			if run.Overlaps(s) { // a second word read from the same run of ink
				continue words
			}
		}
		seen = append(seen, run)
		if n != len(w.text) {
			w.text = strings.Repeat("-", n)
			w.x0, w.x1 = float64(run.Min.X), float64(run.Max.X)
		}
		out = append(out, w)
	}
	return out
}

// countDashes finds the run of hyphens that the word w was read from and
// counts its bars. It starts from the flat piece of ink nearest the middle
// of the word's box (Indra's boxes are a few letters off for a short word)
// and follows it left and right, over gaps narrower than half a bar, until
// paper or a letter. It gives up (ok false) when there is no such ink, when
// the run touches other ink, or when its bars are not alike.
func countDashes(img *image.Gray, w word, fill uint8, dpi int) (n int, run image.Rectangle, ok bool) {
	width, height := img.Rect.Dx(), img.Rect.Dy()
	y0, y1 := max(int(w.y0), 0), min(int(w.y1)+1, height)
	if y1-y0 < 4 {
		return 0, run, false
	}
	line := y1 - y0
	xa, xb := max(int(w.x0)-line/2, 0), min(int(w.x1)+line/2+1, width)
	dark := fill
	for y := y0; y < y1; y++ {
		for _, v := range img.Pix[y*img.Stride+xa : y*img.Stride+xb] {
			dark = min(dark, v)
		}
	}
	if fill-dark < 60 {
		return 0, run, false
	}
	// Ink is what is nearer the darkest shade than paper: the paper between
	// two hyphens is a pixel or two wide and scans gray.
	ink := dark + uint8(int(fill-dark)*2/5)
	maxThick, maxBar, minBar := max(dpi/25, 3), dpi/5, max(dpi/75, 3)
	// column reports the rows of ink in column x of the line, top < 0 for none.
	column := func(x int) (top, bottom int) {
		top = -1
		for y := y0; y < y1; y++ {
			if img.Pix[y*img.Stride+x] <= ink {
				if top < 0 {
					top = y
				}
				bottom = y
			}
		}
		return top, bottom
	}
	// The seed: the flat column nearest the middle of the box.
	seed, top, bottom := -1, 0, 0
	mid := int(w.cx())
	for d := 0; d <= xb-xa && seed < 0; d++ {
		for _, x := range [2]int{mid - d, mid + d} {
			if x < xa || x >= xb {
				continue
			}
			if t, b := column(x); t >= 0 && b-t < maxThick {
				seed, top, bottom = x, t, b
				break
			}
		}
	}
	if seed < 0 {
		return 0, run, false
	}
	// kind of a column: 0 paper, 1 part of a bar at the seed's height, 2 other ink.
	kind := func(x int) int {
		t, b := column(x)
		switch {
		case t < 0:
			return 0
		case b-t < maxThick && t >= top-2 && b <= bottom+2:
			return 1
		}
		return 2
	}
	// The bar the seed is in, then on to both sides.
	lo, hi := seed, seed
	for lo > 0 && kind(lo-1) == 1 {
		lo--
	}
	for hi < width-1 && kind(hi+1) == 1 {
		hi++
	}
	first := hi - lo + 1
	if first < minBar || first > maxBar || (lo > 0 && kind(lo-1) == 2) || (hi < width-1 && kind(hi+1) == 2) {
		return 0, run, false
	}
	bars := []int{first}
	extend := func(x, step int) (end int, ok bool) {
		end = x
		for {
			gap := 0
			x += step
			for x >= 0 && x < width && kind(x) == 0 && gap*2 <= first {
				gap++
				x += step
			}
			if x < 0 || x >= width || gap*2 > first {
				return end, true
			}
			if gap == 0 || kind(x) == 2 {
				// Ink that is not a bar. Close by it is a letter the run
				// touches; further off it is the next word.
				return end, gap >= 2
			}
			start := x
			for x+step >= 0 && x+step < width && kind(x+step) == 1 {
				x += step
			}
			if x+step >= 0 && x+step < width && kind(x+step) == 2 {
				return end, false
			}
			bars = append(bars, abs(x-start)+1)
			end = x
		}
	}
	left, okL := extend(lo, -1)
	right, okR := extend(hi, 1)
	if !okL || !okR {
		return 0, run, false
	}
	for _, b := range bars {
		if b < minBar || b > maxBar || b*2 < first || b > first*2 {
			return 0, run, false
		}
	}
	return len(bars), image.Rect(left, top, right+1, bottom+1), true
}
