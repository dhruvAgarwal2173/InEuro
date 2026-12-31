package pdfread

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// indraCmd is the command that runs Indra OCR (github.com/datalab-to/indra,
// "pip install indra-ocr"), from PDFREAD_INDRA, split as PDFREAD_TESSERACT
// is. Indra reads files and writes files, so a wrapper must see the
// directory the system keeps temporary files in (os.TempDir).
//
// Indra fetches its models from Hugging Face on its first run. Nothing here
// forbids or forces that: the environment is passed on as it is, so
// HF_HUB_OFFLINE=1 in the caller's environment keeps it off the network.
func indraCmd() []string {
	if f := splitCommand(os.Getenv("PDFREAD_INDRA")); len(f) > 0 {
		return f
	}
	return []string{"indra-ocr"}
}

// indraPage is one line of Indra's "--format json --words" output: one page.
// Only what is used is named. Its own blocks, markdown and table structure
// are left alone: on these notices it merges neighbouring columns, and the
// rules on the page say where the cells are.
type indraPage struct {
	Source   string      `json:"source"`
	Rotation int         `json:"rotation"` // quarter turns Indra undid, in degrees
	Note     string      `json:"note"`
	Lines    []indraLine `json:"lines"`
}

type indraLine struct {
	Box   []float64   `json:"box"` // x0, y0, x1, y1 in pixels of the image
	Text  string      `json:"text"`
	Conf  *float64    `json:"conf"` // 0-1 for the whole line
	Words []indraWord `json:"words"`
}

type indraWord struct {
	Box  []float64 `json:"box"`
	Text string    `json:"text"`
}

// parseIndra reads Indra's JSON lines, one page each.
func parseIndra(jsonl []byte) ([]indraPage, error) {
	var out []indraPage
	for _, row := range bytes.Split(jsonl, []byte("\n")) {
		if len(bytes.TrimSpace(row)) == 0 {
			continue
		}
		var p indraPage
		if err := json.Unmarshal(row, &p); err != nil {
			return nil, fmt.Errorf("indra: output is not JSON: %w", err)
		}
		out = append(out, p)
	}
	return out, nil
}

// words turns a page of Indra's lines into words. Every word keeps its own
// left and right and, as with tesseract, the top and bottom of its line.
// Indra scores a line, not a word, so each word carries its line's
// confidence, brought to tesseract's 0-100.
//
// A word is always placed by its own box, never by its line's: one detected
// line can run through two cells of a table. Should a line come without
// words, its text is cut at the spaces and each piece takes its share of the
// line's width by its length.
func (p indraPage) words() []word {
	var out []word
	for _, l := range p.Lines {
		if len(l.Box) < 4 {
			continue
		}
		conf := -1.0
		if l.Conf != nil {
			conf = clampFloat(*l.Conf*100, 0, 100)
		}
		y0, y1 := l.Box[1], l.Box[3]
		n := len(out)
		for _, w := range l.Words {
			text := strings.Join(strings.Fields(w.Text), " ")
			if text == "" || len(w.Box) < 4 {
				continue
			}
			out = append(out, word{x0: w.Box[0], y0: y0, x1: w.Box[2], y1: y1, text: text, conf: conf})
		}
		if len(out) > n {
			continue
		}
		parts := strings.Fields(l.Text)
		total := len(parts) - 1 // the spaces between
		for _, s := range parts {
			total += len([]rune(s))
		}
		at := 0
		for _, s := range parts {
			k := len([]rune(s))
			x0 := l.Box[0] + (l.Box[2]-l.Box[0])*float64(at)/float64(total)
			x1 := l.Box[0] + (l.Box[2]-l.Box[0])*float64(at+k)/float64(total)
			out = append(out, word{x0: x0, y0: y0, x1: x1, y1: y1, text: s, conf: conf})
			at += k + 1
		}
	}
	return out
}

func clampFloat(v, lo, hi float64) float64 { return max(lo, min(hi, v)) }

// indra reads images with one run of Indra and returns the words of each,
// in the pixels of that image. The images go to it as PNG files in a
// directory of their own that is removed again whatever happens; one run
// for all of them loads the models once.
//
// Indra turns a page upright by itself and then gives its boxes in the
// upright page, not in the image. turns says by how many degrees each image
// was found turned (see turnedError); the words of such an image do not
// lie where its pixels do.
func indra(ctx context.Context, imgs []*image.Gray) (words [][]word, turns []int, err error) {
	dir, err := os.MkdirTemp("", "pdfread-indra-")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(dir)
	cmd := indraCmd()
	args := append([]string(nil), cmd[1:]...)
	names := make([]string, len(imgs))
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	for i, img := range imgs {
		names[i] = fmt.Sprintf("image-%d", i+1)
		var buf bytes.Buffer
		if err := enc.Encode(&buf, img); err != nil {
			return nil, nil, err
		}
		path := filepath.Join(dir, names[i]+".png")
		if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
			return nil, nil, err
		}
		args = append(args, path)
	}
	out := filepath.Join(dir, "out")
	args = append(args, "--mode", "ocr", "--no-math", "--format", "json", "--words", "--out", out)
	if _, err := command(ctx, 3*time.Minute, nil, cmd[0], args...); err != nil {
		return nil, nil, err
	}
	words, turns = make([][]word, len(imgs)), make([]int, len(imgs))
	for i, name := range names {
		b, err := os.ReadFile(filepath.Join(out, name+".jsonl"))
		if err != nil {
			return nil, nil, fmt.Errorf("indra: no output for image %d: %w", i+1, err)
		}
		pages, err := parseIndra(b)
		if err != nil {
			return nil, nil, err
		}
		if len(pages) != 1 {
			return nil, nil, fmt.Errorf("indra: %d pages of output for one image", len(pages))
		}
		p := pages[0]
		if p.Source == "error" {
			return nil, nil, fmt.Errorf("indra: %s", oneLine(p.Note))
		}
		words[i], turns[i] = p.words(), ((p.Rotation%360)+360)%360
	}
	return words, turns, nil
}

// Indra says how sure it is of a line, not of a word, and a line of clean
// print with one handwritten number in it scores as clean print. So every
// image is read twice in the same run, as it is and at two thirds of its
// size, and a word the two readings do not agree on is marked as unsure.
// On the notices this was built against the two readings differ in about
// one word in a hundred, and those are the handwritten notification numbers
// and dates ("241h" against "24th", "H November" against "4 November",
// "2/2025-26" against "12/2025-26" where "42" was written), what was made of
// signatures and rows of asterisks, and a few list numbers ("(ii)." against
// "(iii)."). Neither reading is the better one: each gets some of these
// right that the other gets wrong, so the first is kept and only marked.
// What both readings get wrong the same way (a handwritten "16" read as
// "|6" by both, "42" as "2") is not caught here; markPen catches it when
// the pen was not a black one.

// rereadScale is the size of the second reading.
const rereadNum, rereadDen = 2, 3

// shrink returns img at two thirds of its size, each pixel the average of
// the pixels it covers.
func shrink(img *image.Gray) *image.Gray {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	ow, oh := w/3*2, h/3*2
	out := image.NewGray(image.Rect(0, 0, ow, oh))
	if ow == 0 || oh == 0 {
		return out
	}
	// Three pixels become two: a, b, c -> (2a+b)/3, (b+2c)/3, first along
	// the rows and then down the columns.
	mid := make([]uint16, ow*h) // sums of three
	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+w]
		for x := 0; x+1 < ow; x += 2 {
			a, b, c := uint16(row[x/2*3]), uint16(row[x/2*3+1]), uint16(row[x/2*3+2])
			mid[y*ow+x], mid[y*ow+x+1] = 2*a+b, b+2*c
		}
	}
	for y := 0; y+1 < oh; y += 2 {
		for x := 0; x < ow; x++ {
			a, b, c := mid[(y/2*3)*ow+x], mid[(y/2*3+1)*ow+x], mid[(y/2*3+2)*ow+x]
			out.Pix[y*out.Stride+x] = uint8((2*a + b + 4) / 9)
			out.Pix[(y+1)*out.Stride+x] = uint8((b + 2*c + 4) / 9)
		}
	}
	return out
}

// sameReading makes the marks that OCR picks freely between look alike:
// the kinds of quote and of dash.
var sameReading = strings.NewReplacer("‘", "'", "’", "'", "“", `"`, "”", `"`, "–", "-", "—", "-")

// markDisagreed marks the words that a second reading of the same image, at
// rereadScale, does not confirm: no word with the same text stands in the
// same place on the same line. Indra works a word's box out from where its
// letters fall in the line, which is a few letters off for a short word
// ("of", "3"), so "the same place" is taken with a line's height to spare.
func markDisagreed(words, again []word) {
	const k = float64(rereadDen) / rereadNum
	for i, w := range words {
		text := sameReading.Replace(w.text)
		agreed, slack := false, w.y1-w.y0
		for _, v := range again {
			cy := v.cy() * k
			if cy < w.y0 || cy > w.y1 || v.x1*k <= w.x0-slack || v.x0*k >= w.x1+slack {
				continue
			}
			if sameReading.Replace(v.text) == text {
				agreed = true
				break
			}
		}
		words[i].doubt = !agreed
	}
}
