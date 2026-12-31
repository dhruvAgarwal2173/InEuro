package pdfread

import (
	"fmt"
	"image"
	"reflect"
	"strings"
	"testing"
)

// ppm makes a binary PPM of a white page with the given rectangles painted.
func ppm(w, h int, paint map[image.Rectangle][3]uint8) []byte {
	pix := make([]byte, 3*w*h)
	for i := range pix {
		pix[i] = 250
	}
	for r, c := range paint {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				copy(pix[3*(y*w+x):], c[:])
			}
		}
	}
	return append([]byte(fmt.Sprintf("P6\n%d %d\n255\n", w, h)), pix...)
}

func TestPenMask(t *testing.T) {
	black, blue, pale := [3]uint8{25, 25, 30}, [3]uint8{40, 60, 170}, [3]uint8{225, 235, 255}
	mask := penMask(ppm(40, 10, map[image.Rectangle][3]uint8{
		image.Rect(2, 2, 10, 8):  black, // print
		image.Rect(12, 2, 20, 8): blue,  // pen
		image.Rect(22, 2, 30, 8): pale,  // a tint of the paper: coloured, but not ink
	}))
	if mask == nil {
		t.Fatal("no mask")
	}
	n := 0
	for i, v := range mask.Pix {
		if v != 0 {
			n++
			if x, y := i%40, i/40; x < 12 || x >= 20 || y < 2 || y >= 8 {
				t.Fatalf("pixel %d,%d marked as pen", x, y)
			}
		}
	}
	if n != 8*6 {
		t.Errorf("%d pixels of pen, want %d", n, 8*6)
	}
	for _, bad := range [][]byte{nil, []byte("P5\n2 2\n255\n0000"), []byte("P6\n2 2\n255\n000"), []byte("P6\n2 2\n65535\n" + strings.Repeat("0", 24))} {
		if penMask(bad) != nil {
			t.Errorf("penMask(%q) gave a mask", bad)
		}
	}
}

func TestMarkPen(t *testing.T) {
	at := func(x0, x1 float64, text string) word {
		return word{x0: x0, y0: 100, x1: x1, y1: 150, text: text, conf: 97}
	}
	line := func() []word {
		ws := []word{at(100, 350, "Notification"), at(360, 430, "No."), at(500, 700, "2/2025-26"), at(720, 800, "dated"), at(820, 860, "4"), at(880, 1000, "May")}
		for i := 0; i < 20; i++ { // the rest of the page, in print
			ws = append(ws, word{x0: 100, y0: 300 + 60*float64(i), x1: 300, y1: 350 + 60*float64(i), text: "print", conf: 97})
		}
		ws = append(ws, word{x0: 485, y0: 100, x1: 495, y1: 150, text: "-", conf: -1}) // not read by OCR
		return ws
	}
	marked := func(ws []word) []string {
		var out []string
		for _, w := range ws {
			if w.doubt {
				out = append(out, w.text)
			}
		}
		return out
	}
	pen := image.NewGray(image.Rect(0, 0, 1200, 1600))
	stroke := func(img *image.Gray, r image.Rectangle) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				img.Pix[y*img.Stride+x] = 255
			}
		}
	}
	// A handwritten "4" that OCR passed over, just left of the word it read
	// the "2" into; a handwritten "4" that it read; a speck of colour in "May".
	stroke(pen, image.Rect(478, 105, 490, 145))
	stroke(pen, image.Rect(830, 105, 850, 145))
	stroke(pen, image.Rect(900, 120, 905, 123))
	ws := line()
	markPen(ws, pen, nil, 300)
	if got, want := marked(ws), []string{"2/2025-26", "4"}; !reflect.DeepEqual(got, want) {
		t.Errorf("marked %q, want %q", got, want)
	}

	// Ink beside a word belongs to the neighbour that stands on it.
	pen2 := image.NewGray(pen.Rect)
	stroke(pen2, image.Rect(705, 105, 760, 145)) // over the start of "dated", next to "2/2025-26"
	ws = line()
	markPen(ws, pen2, nil, 300)
	if got, want := marked(ws), []string{"dated"}; !reflect.DeepEqual(got, want) {
		t.Errorf("marked %q, want %q", got, want)
	}

	// The page was levelled after it was rendered: the pen is looked for
	// where the word stood before.
	rot := newRotation(1200, 1600, 0.05)
	turned := image.NewGray(pen.Rect)
	sx, sy := rot.source(840, 125)
	stroke(turned, image.Rect(int(sx)-10, int(sy)-20, int(sx)+10, int(sy)+20))
	ws = line()
	markPen(ws, turned, &rot, 300)
	if got, want := marked(ws), []string{"4"}; !reflect.DeepEqual(got, want) {
		t.Errorf("levelled page: marked %q, want %q", got, want)
	}

	// A page printed in colour: nothing is marked. No colour render: nothing.
	all := image.NewGray(pen.Rect)
	stroke(all, all.Rect)
	ws = line()
	markPen(ws, all, nil, 300)
	markPen(ws, nil, nil, 300)
	if got := marked(ws); got != nil {
		t.Errorf("marked %q on a page all in colour", got)
	}
}

// drawDashes draws n hyphens, each bar wide with gap of paper between, from x
// on, and returns where the run ends.
func drawDashes(img *image.Gray, x, y, n, bar, gap int) int {
	for i := 0; i < n; i++ {
		for dy := 0; dy < 4; dy++ {
			for dx := 0; dx < bar; dx++ {
				img.Pix[(y+dy)*img.Stride+x+dx] = 30
			}
		}
		x += bar + gap
	}
	return x - gap
}

func TestDashRuns(t *testing.T) {
	img := blankGray(1200, 400, 250)
	block := func(x0, x1, y0, y1 int) { // a letter
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				img.Pix[y*img.Stride+x] = 30
			}
		}
	}
	word1 := func(x0, x1, y float64, text string) word {
		return word{x0: x0, y0: y, x1: x1, y1: y + 40, text: text, conf: 98}
	}
	// Line 1: "Onions: ---- Other", read as one hyphen with a box on the last bar.
	block(100, 190, 105, 135)
	drawDashes(img, 210, 122, 4, 13, 3)
	block(300, 380, 105, 135)
	// Line 2: "Wheat: - - Other": two hyphens a space apart, read as such.
	block(100, 190, 205, 235)
	drawDashes(img, 210, 222, 2, 13, 12)
	block(270, 350, 205, 235)
	// Line 3: three hyphens read as two words, the second box on the same run;
	// then a hyphen that touches a letter, and one the box of which holds no bar.
	drawDashes(img, 100, 322, 3, 13, 3)
	block(400, 420, 305, 335)
	drawDashes(img, 420, 322, 1, 13, 0)
	words := []word{
		word1(100, 190, 100, "Onions:"), word1(256, 270, 100, "-"), word1(300, 380, 100, "Other"),
		word1(100, 190, 200, "Wheat:"), word1(208, 224, 200, "-"), word1(234, 250, 200, "-"), word1(270, 350, 200, "Other"),
		word1(100, 115, 300, "-"), word1(130, 146, 300, "--"),
		word1(421, 434, 300, "-"),
		word1(700, 720, 300, "--"),
		{x0: 800, y0: 300, x1: 820, y1: 340, text: "-", conf: -1}, // found in the pixels already
	}
	var got []string
	for _, w := range dashRuns(img, words, 250, 300) {
		got = append(got, w.text)
	}
	want := []string{"Onions:", "----", "Other", "Wheat:", "-", "-", "Other", "---", "-", "--", "-"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
