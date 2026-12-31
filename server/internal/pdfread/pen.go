package pdfread

import (
	"bytes"
	"context"
	"image"
	"strconv"
	"time"
)

// A notice is printed in black, and what is written on it by hand is
// written with a pen: the notification number and the date filled into the
// blanks left for them, and the signature. OCR reads the handwriting badly
// and, worse, is sure of what it read: Indra reads a handwritten "42" as "2"
// and "16" as "|6" at every size it was tried at, on a line it scores as
// clean print. But the pen is blue and the print is not, so the colour of
// the ink says which words to doubt, whatever the engine thought of them.
//
// A scan in gray, a black pen and a pencil give no such sign, and then only
// the engine's own doubt is left.

// penChroma is how far apart the red, green and blue of a pixel must lie
// for it to count as coloured ink, and penShade how dark it must be. On the
// scans this was built against, pen strokes are 60 to 150 apart; the colour
// fringes that JPEG leaves around black print stay under 40.
const penChroma, penShade = 40, 190

// renderPen draws a page in colour and returns where its coloured ink is:
// 255 at such a pixel, 0 elsewhere. nil when the page cannot be drawn in
// colour, which only means that nothing is marked.
func renderPen(ctx context.Context, pdf []byte, number, dpi int) *image.Gray {
	n := strconv.Itoa(number)
	out, err := command(ctx, 2*time.Minute, pdf, "pdftoppm", "-r", strconv.Itoa(dpi), "-f", n, "-l", n, "-")
	if err != nil {
		return nil
	}
	return penMask(out)
}

// penMask reads a binary 8-bit PPM ("P6", laid out as parsePGM's "P5") and
// marks its coloured ink.
func penMask(ppm []byte) *image.Gray {
	if !bytes.HasPrefix(ppm, []byte("P6")) {
		return nil
	}
	// The header is the same but for the magic number.
	i := 2
	var n [3]int
	for f := range n {
		for i < len(ppm) && (ppm[i] == ' ' || ppm[i] == '\n' || ppm[i] == '\r' || ppm[i] == '\t') {
			i++
		}
		start := i
		for i < len(ppm) && ppm[i] >= '0' && ppm[i] <= '9' {
			n[f] = n[f]*10 + int(ppm[i]-'0')
			i++
		}
		if i == start || i-start > 6 {
			return nil
		}
	}
	i++
	w, h := n[0], n[1]
	if n[2] != 255 || w == 0 || h == 0 || len(ppm)-i < 3*w*h {
		return nil
	}
	mask := image.NewGray(image.Rect(0, 0, w, h))
	for p, px := 0, ppm[i:i+3*w*h]; p < w*h; p++ {
		r, g, b := px[3*p], px[3*p+1], px[3*p+2]
		if int(max(r, g, b))-int(min(r, g, b)) >= penChroma && (299*int(r)+587*int(g)+114*int(b))/1000 < penShade {
			mask.Pix[p] = 255
		}
	}
	return mask
}

// markPen marks the OCR words that stand on coloured ink. pen is the page as
// it was rendered and rot the turn that levelled it afterwards (nil for
// none): the words are in the levelled page.
//
// Indra's boxes are a little off, and a handwritten digit it passed over
// lies just outside the word it did read ("42/2025-26" read as "2/2025-26").
// So a word is also marked for coloured ink within half a line's height of
// its ends, unless that ink is under a neighbour already marked for it.
//
// A page where a good part of the words are coloured is printed in colour
// (a letterhead, a form); there the colour says nothing and nothing is marked.
func markPen(words []word, pen *image.Gray, rot *rotation, dpi int) {
	if pen == nil {
		return
	}
	need := max(dpi*dpi/2250, 8) // 40 pixels at 300 dpi: a short pen stroke
	// inked reports whether columns x0..x1 of the word's line hold that much
	// coloured ink.
	inked := func(w word, x0, x1 float64) bool {
		dx, dy := 0.0, 0.0
		if rot != nil {
			sx, sy := rot.source(w.cx(), w.cy())
			dx, dy = sx-w.cx(), sy-w.cy()
		}
		box := image.Rect(int(x0+dx), int(w.y0+dy), int(x1+dx)+1, int(w.y1+dy)+1).Intersect(pen.Rect)
		n := 0
		for y := box.Min.Y; y < box.Max.Y && n < need; y++ {
			for _, v := range pen.Pix[y*pen.Stride+box.Min.X : y*pen.Stride+box.Max.X] {
				if v != 0 {
					n++
				}
			}
		}
		return n >= need
	}
	hit := make([]bool, len(words))
	read, hits := 0, 0
	for i, w := range words {
		if w.conf < 0 {
			continue
		}
		read++
		if inked(w, w.x0, w.x1) {
			hit[i] = true
			hits++
		}
	}
	// under: a word marked in the first round stands over columns x0..x1 of
	// w's line.
	under := func(w word, x0, x1 float64) bool {
		for i, v := range words {
			if hit[i] && v.cy() > w.y0 && v.cy() < w.y1 && v.x1 > x0 && v.x0 < x1 {
				return true
			}
		}
		return false
	}
	var more []int
	for i, w := range words {
		if w.conf < 0 || hit[i] {
			continue
		}
		slack := (w.y1 - w.y0) / 2
		for _, side := range [2][2]float64{{w.x0 - slack, w.x0}, {w.x1, w.x1 + slack}} {
			if !under(w, side[0], side[1]) && inked(w, side[0], side[1]) {
				more = append(more, i)
				break
			}
		}
	}
	for _, i := range more {
		hit[i] = true
	}
	if (hits+len(more))*4 > read {
		return
	}
	for i := range words {
		if hit[i] {
			words[i].doubt = true
		}
	}
}
