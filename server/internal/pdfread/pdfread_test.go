package pdfread

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"
)

// drawH and drawV rule a test bitmap, three pixels thick.
func drawH(b *bitmap, y, x0, x1 int) {
	for t := 0; t < 3; t++ {
		for x := x0; x <= x1; x++ {
			b.pix[(y+t)*b.w+x] = 1
		}
	}
}

func drawV(b *bitmap, x, y0, y1 int) {
	for t := 0; t < 3; t++ {
		for y := y0; y <= y1; y++ {
			b.pix[y*b.w+x+t] = 1
		}
	}
}

func TestFindLines(t *testing.T) {
	b := newBitmap(900, 600)
	drawH(b, 100, 50, 850)
	// A skewed rule: it steps down a pixel every 200.
	for x := 50; x <= 850; x++ {
		for th := 0; th < 3; th++ {
			b.pix[(300+x/200+th)*b.w+x] = 1
		}
	}
	// A broken rule: two pieces with a small gap.
	drawH(b, 500, 50, 400)
	drawH(b, 500, 406, 850)
	drawV(b, 50, 100, 500)
	drawV(b, 850, 100, 500)
	// Things that are not rules: letter-sized strokes and a solid block.
	for i := 0; i < 20; i++ {
		drawH(b, 200, 100+i*30, 100+i*30+12)
		drawV(b, 100+i*30, 205, 235)
	}
	for y := 380; y < 440; y++ {
		for x := 300; x < 500; x++ {
			b.pix[y*b.w+x] = 1
		}
	}

	hs, vs := findLines(b, 300)
	if len(hs) != 3 || len(vs) != 2 {
		t.Fatalf("found %d horizontal and %d vertical lines, want 3 and 2: %+v %+v", len(hs), len(vs), hs, vs)
	}
	for i, want := range []int{101, 303, 501} {
		if d := hs[i].pos - want; d < -2 || d > 2 {
			t.Errorf("horizontal %d at y=%d, want about %d", i, hs[i].pos, want)
		}
		if hs[i].a > 52 || hs[i].b < 848 {
			t.Errorf("horizontal %d spans %d..%d, want 50..850 in one piece", i, hs[i].a, hs[i].b)
		}
	}
	if s := hs[1].slope; s < 0.003 || s > 0.007 {
		t.Errorf("skewed line slope %.4f, want about 0.005", s)
	}
	if vs[0].pos < 49 || vs[0].pos > 53 || vs[1].pos < 849 || vs[1].pos > 853 {
		t.Errorf("verticals at %d and %d, want 51 and 851", vs[0].pos, vs[1].pos)
	}
}

func TestSkewOf(t *testing.T) {
	hs := []seg{{a: 0, b: 2000, slope: -0.02}, {a: 0, b: 50, slope: 0.5}} // the short one is noise
	vs := []seg{{a: 0, b: 1000, slope: 0.02}}
	if got := skewOf(hs, vs, 300); got > -0.019 || got < -0.021 {
		t.Errorf("skew %.4f, want -0.02", got)
	}
	r := newRotation(1000, 1000, 0.02)
	x, y := r.source(700, 300)
	if bx, by := r.level(x, y); bx < 699.9 || bx > 700.1 || by < 299.9 || by > 300.1 {
		t.Errorf("level(source(p)) = %.2f,%.2f, want 700,300", bx, by)
	}
}

func h(y, x0, x1 int) seg { return seg{a: x0, b: x1, pos: y} }
func v(x, y0, y1 int) seg { return seg{a: y0, b: y1, pos: x} }

// A 3x3 grid, 900 wide and 600 high at (100,100). The rule between rows 2
// and 3 stops short of the last column, so that column's two lower cells are
// one merged cell.
func mergedGrid() ([]seg, []seg) {
	hs := []seg{h(100, 100, 1000), h(300, 100, 1000), h(500, 100, 700), h(700, 100, 1000)}
	vs := []seg{v(100, 100, 700), v(400, 100, 700), v(700, 100, 700), v(1000, 100, 700)}
	return hs, vs
}

func TestGridMergedCell(t *testing.T) {
	hs, vs := mergedGrid()
	tables := buildTables(hs, vs, 300, nil)
	if len(tables) != 1 {
		t.Fatalf("%d tables, want 1", len(tables))
	}
	tb := tables[0]
	if tb.rows() != 3 || tb.cols() != 3 {
		t.Fatalf("%dx%d grid, want 3x3", tb.rows(), tb.cols())
	}
	want := [][]int{{0, 1, 2}, {3, 4, 5}, {6, 7, 5}}
	if !reflect.DeepEqual(tb.owner, want) {
		t.Errorf("owner %v, want %v", tb.owner, want)
	}
	if x0, y0, x1, y1 := tb.cellRect(5); x0 != 700 || y0 != 300 || x1 != 1000 || y1 != 700 {
		t.Errorf("merged cell box %d,%d-%d,%d, want 700,300-1000,700", x0, y0, x1, y1)
	}
	if n := len(tb.cells()); n != 8 {
		t.Errorf("%d cells, want 8", n)
	}
}

func TestGridSpanningHeader(t *testing.T) {
	// The first row has no column rules: one header cell across the table.
	hs := []seg{h(100, 100, 1000), h(300, 100, 1000), h(500, 100, 1000)}
	vs := []seg{v(100, 100, 500), v(550, 300, 500), v(1000, 100, 500)}
	tb := buildTables(hs, vs, 300, nil)[0]
	if want := [][]int{{0, 0}, {2, 3}}; !reflect.DeepEqual(tb.owner, want) {
		t.Fatalf("owner %v, want %v", tb.owner, want)
	}
	rows := tb.grid(map[int]string{0: "Chapter 2", 2: "0201", 3: "Meat"})
	if want := [][]string{{"Chapter 2", ""}, {"0201", "Meat"}}; !reflect.DeepEqual(rows, want) {
		t.Errorf("rows %q, want %q", rows, want)
	}
}

func TestGridOpenSides(t *testing.T) {
	// No left or right border (the row rules run past the column rules) and
	// no bottom rule (the column rules run on below the last row rule).
	hs := []seg{h(100, 100, 1000), h(300, 100, 1000)}
	vs := []seg{v(400, 100, 600), v(700, 100, 600)}
	tables := buildTables(hs, vs, 300, nil)
	if len(tables) != 1 {
		t.Fatalf("%d tables, want 1", len(tables))
	}
	tb := tables[0]
	if !reflect.DeepEqual(tb.xs, []int{100, 400, 700, 1000}) || !reflect.DeepEqual(tb.ys, []int{100, 300, 600}) {
		t.Errorf("boundaries xs %v ys %v", tb.xs, tb.ys)
	}
	if tb.openTop || !tb.openBottom {
		t.Errorf("openTop %v openBottom %v, want false true", tb.openTop, tb.openBottom)
	}
}

func TestNotTables(t *testing.T) {
	cases := map[string][2][]seg{
		"underline":         {{h(100, 100, 900)}, nil},
		"box round text":    {{h(100, 100, 900), h(400, 100, 900)}, {v(100, 100, 400), v(900, 100, 400)}},
		"signature strokes": {{h(100, 100, 300)}, {v(200, 80, 140)}},
	}
	for name, c := range cases {
		if got := buildTables(c[0], c[1], 300, nil); len(got) != 0 {
			t.Errorf("%s: became %d table(s)", name, len(got))
		}
	}
	// A bracket's stem touching a rule ends in mid-cell: no extra column.
	hs, vs := mergedGrid()
	vs = append(vs, v(250, 105, 150))
	if tb := buildTables(hs, vs, 300, nil)[0]; tb.cols() != 3 {
		t.Errorf("a stray stroke made %d columns, want 3", tb.cols())
	}
}

// w makes a word 30 high whose box starts at x,y.
func w(x, y float64, text string) word {
	return word{x0: x, y0: y, x1: x + 12*float64(len(text)), y1: y + 30, text: text}
}

func TestWordsToCells(t *testing.T) {
	hs, vs := mergedGrid()
	tables := buildTables(hs, vs, 300, nil)
	words := []word{
		w(120, 40, "Before"),
		w(120, 180, "Code"), w(420, 180, "Description"), w(720, 180, "Policy"),
		w(120, 380, "4401"), w(190, 380, "31"), w(240, 380, "00"),
		w(420, 360, "Wood"), w(500, 360, "pel-"), w(420, 400, "lets"), // two lines, hyphenated
		w(720, 480, "Restricted"), // in the merged cell
		w(120, 580, "4401"), w(190, 580, "32"), w(240, 580, "00"),
		w(420, 580, "Briquettes"),
		w(120, 760, "After"),
	}
	got := plain(layoutPage(words, tables))
	want := []Block{
		{Kind: "text", Text: "Before"},
		{Kind: "table", Rows: [][]string{
			{"Code", "Description", "Policy"},
			{"4401 31 00", "Wood pel-lets", "Restricted"},
			{"4401 32 00", "Briquettes", "Restricted"},
		}},
		{Kind: "text", Text: "After"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("blocks\n got %+v\nwant %+v", got, want)
	}
}

// plain strips what a Block remembers about how its table was drawn.
func plain(blocks []Block) []Block {
	out := make([]Block, len(blocks))
	for i, b := range blocks {
		out[i] = Block{Kind: b.Kind, Text: b.Text, Rows: b.Rows}
	}
	return out
}

// textLine lays words out left to right from x on the line at y.
func textLine(x, y float64, text string) []word {
	var out []word
	for _, f := range strings.Fields(text) {
		out = append(out, w(x, y, f))
		x += 12*float64(len(f)) + 12
	}
	return out
}

func TestParagraphs(t *testing.T) {
	var words []word
	add := func(x, y float64, text string) { words = append(words, textLine(x, y, text)...) }
	add(400, 100, "Government of India") // centred letterhead: one line each
	add(380, 140, "Ministry of Commerce")
	add(100, 240, "The Central Government hereby makes the following amendment to the Export Pol-")
	add(100, 280, "icy of Wheat under Chapter 10 of Schedule 2 of the ITC (HS) Export Policy and so")
	add(100, 320, "on to the end.")
	add(100, 420, "2. The second paragraph starts after a gap and runs to the right margin like so")
	add(100, 460, "and then stops.")
	add(700, 560, "(Lav Agarwal)") // signature block, right aligned
	add(560, 600, "Director General of Foreign Trade")
	var got []string
	for _, b := range layoutPage(words, nil) {
		got = append(got, b.Text)
	}
	want := []string{
		"Government of India",
		"Ministry of Commerce",
		"The Central Government hereby makes the following amendment to the Export Pol-icy of Wheat under Chapter 10 of Schedule 2 of the ITC (HS) Export Policy and so on to the end.",
		"2. The second paragraph starts after a gap and runs to the right margin like so and then stops.",
		"(Lav Agarwal)",
		"Director General of Foreign Trade",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("paragraphs\n got %q\nwant %q", got, want)
	}
}

func TestJoinLines(t *testing.T) {
	cases := []struct {
		in   []string
		want string
	}{
		{[]string{"Non-", "Basmati Rice"}, "Non-Basmati Rice"},
		{[]string{"Sandalwood De-", "oiled Spent Dust"}, "Sandalwood De-oiled Spent Dust"},
		{[]string{"pre-", "and post-shipment"}, "pre- and post-shipment"},
		{[]string{"Durum Wheat: --", "Other"}, "Durum Wheat: -- Other"},
		{[]string{"39/2015-", "2020"}, "39/2015- 2020"}, // a number is never rejoined
		{[]string{"1006 2000", "1006  3011"}, "1006 2000 1006 3011"},
	}
	for _, c := range cases {
		if got := joinLines(c.in); got != c.want {
			t.Errorf("joinLines(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestAlignedRows(t *testing.T) {
	var words []word
	add := func(y float64, a, b, c string) {
		words = append(words, textLine(100, y, a)...)
		words = append(words, textLine(500, y, b)...)
		words = append(words, textLine(900, y, c)...)
	}
	words = append(words, textLine(100, 100, "The rates are as under and apply from the first of the month")...)
	add(200, "0101 21 00", "Pure-bred horses", "30%")
	add(240, "0101 29 10", "Horses for polo", "30%")
	add(280, "0102 21 10", "Bulls, adult", "Free")
	words = append(words, textLine(100, 380, "This Notification comes into effect immediately and stays so")...)
	got := layoutPage(words, nil)
	if len(got) != 3 || got[1].Kind != "table" {
		t.Fatalf("blocks %+v, want text, table, text", got)
	}
	want := [][]string{
		{"0101 21 00", "Pure-bred horses", "30%"},
		{"0101 29 10", "Horses for polo", "30%"},
		{"0102 21 10", "Bulls, adult", "Free"},
	}
	if !reflect.DeepEqual(got[1].Rows, want) {
		t.Errorf("rows %q, want %q", got[1].Rows, want)
	}

	// Ordinary paragraphs must never become a table, even with a numbered
	// first line.
	words = nil
	words = append(words, textLine(100, 100, "2.")...)
	words = append(words, textLine(200, 100, "The export policy of the above items shall be Free with")...)
	words = append(words, textLine(100, 140, "immediate effect and until further orders are issued by the")...)
	words = append(words, textLine(100, 180, "Directorate General of Foreign Trade in this regard hereafter.")...)
	for _, b := range layoutPage(words, nil) {
		if b.Kind == "table" {
			t.Errorf("a paragraph became a table: %q", b.Rows)
		}
	}
}

func TestText(t *testing.T) {
	long := "Export is permitted subject to a certificate of inspection issued by the Export Inspection Council."
	d := Doc{
		Note: "only the first 30 of 31 pages were read",
		Pages: []Page{
			{Number: 1, Method: "ocr", Blocks: []Block{
				{Kind: "text", Text: "Notification  No. 47/2026-27\n"},
				{Kind: "table", Rows: [][]string{
					{"ITC(HS) Code", "Description", "Condition"},
					{"1006 2000", "Non-Basmati | Rice", long},
					{"1006 3012", "Basmati Rice", long},
				}},
			}},
			{Number: 2, Method: "none", Note: "scanned page, and OCR could not be run"},
			// A page read, but less exactly than usual, must say so too.
			{Number: 3, Method: "text", Note: "scanned page read from the scanner's own text layer",
				Blocks: []Block{{Kind: "text", Text: "Para 3"}}},
		},
	}
	want := "[note: only the first 30 of 31 pages were read]\n" +
		"[page 1]\n" +
		"Notification No. 47/2026-27\n" +
		"| ITC(HS) Code | Description | Condition |\n" +
		"| --- | --- | --- |\n" +
		"| 1006 2000 | Non-Basmati \\| Rice | " + long + " |\n" +
		"| 1006 3012 | Basmati Rice | (as above) |\n" +
		"[page 2] not read: scanned page, and OCR could not be run\n" +
		"[page 3] note: scanned page read from the scanner's own text layer\n" +
		"Para 3\n"
	if got := d.Text(); got != want {
		t.Errorf("Text()\n got %q\nwant %q", got, want)
	}
	if got := d.Unread(); !reflect.DeepEqual(got, []int{2}) {
		t.Errorf("Unread() = %v, want [2]", got)
	}

	// Doubtful words bring the legend, once, however many pages have them.
	d = Doc{Pages: []Page{
		{Number: 1, Method: "ocr", Doubtful: 1, Blocks: []Block{{Kind: "text", Text: "Dated: [?: 24] April"}}},
		{Number: 2, Method: "ocr", Doubtful: 2},
	}}
	want = doubtLegend + "\n[page 1]\nDated: [?: 24] April\n[page 2]\n"
	if got := d.Text(); got != want {
		t.Errorf("Text()\n got %q\nwant %q", got, want)
	}
}

func TestMarkDoubt(t *testing.T) {
	ws := []word{{text: "Notification"}, {text: "No."}, {text: "&?", doubt: true}, {text: "/", doubt: true}, {text: "2025-26"}, {text: "x", doubt: true}}
	if got, want := markDoubt(ws), "Notification No. [?: &? /] 2025-26 [?: x]"; got != want {
		t.Errorf("markDoubt = %q, want %q", got, want)
	}
	// In a cell the mark goes line by line, so the text stays in order.
	cell := []word{w(100, 100, "4401"), {x0: 160, y0: 100, x1: 200, y1: 130, text: "3l", doubt: true}, w(100, 140, "00")}
	if got, want := cellText(cell), "4401 [?: 3l] 00"; got != want {
		t.Errorf("cellText = %q, want %q", got, want)
	}
}

// part is a piece of a table on one page, with two columns of the given
// widths unless told otherwise.
func part(openTop bool, rows ...[]string) Block {
	return Block{Kind: "table", openTop: openTop, widths: []float64{80, 200}, Rows: rows}
}

func TestJoinAcrossPages(t *testing.T) {
	// A row cut by the break: its second half has no code.
	pages := []Page{
		{Number: 1, Blocks: []Block{
			part(false, []string{"Code", "Condition"}, []string{"44013100", "Sandalwood De-"}),
			{Kind: "text", Text: "signature"},
		}},
		{Number: 2, Blocks: []Block{
			part(true, []string{"", "oiled Spent Dust"}, []string{"44013200", "-"}),
			{Kind: "text", Text: "2. Effect"},
		}},
	}
	joinAcrossPages(pages)
	want := [][]string{{"Code", "Condition"}, {"44013100", "Sandalwood De-oiled Spent Dust"}, {"44013200", "-"}}
	if !reflect.DeepEqual(pages[0].Blocks[0].Rows, want) {
		t.Errorf("rows %q, want %q", pages[0].Blocks[0].Rows, want)
	}
	if len(pages[1].Blocks) != 1 || pages[1].Blocks[0].Text != "2. Effect" {
		t.Errorf("page 2 blocks %+v, want only the text", pages[1].Blocks)
	}

	// A break between two complete rows: two tariff lines stay two rows,
	// with or without a top rule on the second page.
	for _, openTop := range []bool{true, false} {
		pages = []Page{
			{Number: 1, Blocks: []Block{part(false, []string{"1001", "Free"})}},
			{Number: 2, Blocks: []Block{part(openTop, []string{"1002", "Prohibited"})}},
		}
		joinAcrossPages(pages)
		want = [][]string{{"1001", "Free"}, {"1002", "Prohibited"}}
		if !reflect.DeepEqual(pages[0].Blocks[0].Rows, want) || len(pages[1].Blocks) != 0 {
			t.Errorf("open top %v: rows %q, page 2 %+v; want %q and nothing", openTop, pages[0].Blocks[0].Rows, pages[1].Blocks, want)
		}
	}

	// Three pages: the third part joins the table the second was added to.
	pages = []Page{
		{Number: 1, Blocks: []Block{{Kind: "text", Text: "as under:"}, part(false, []string{"Code", "Item"}, []string{"1", "a"})}},
		{Number: 2, Blocks: []Block{part(true, []string{"", "b"}, []string{"2", "c"})}},
		{Number: 3, Blocks: []Block{part(true, []string{"", "d"}, []string{"3", "e"}), {Kind: "text", Text: "end"}}},
	}
	joinAcrossPages(pages)
	want = [][]string{{"Code", "Item"}, {"1", "a b"}, {"2", "c d"}, {"3", "e"}}
	if !reflect.DeepEqual(pages[0].Blocks[1].Rows, want) {
		t.Errorf("three pages: rows %q, want %q", pages[0].Blocks[1].Rows, want)
	}
	if len(pages[1].Blocks) != 0 || len(pages[2].Blocks) != 1 {
		t.Errorf("three pages: left %+v and %+v, want nothing and the text", pages[1].Blocks, pages[2].Blocks)
	}

	// A continuation whose page leaves a column empty still joins; the
	// column goes only if the whole table leaves it empty.
	pages = []Page{
		{Number: 1, Blocks: []Block{part(false, []string{"Code", "Item"}, []string{"1", "long text"})}},
		{Number: 2, Blocks: []Block{part(true, []string{"", "goes on"}, []string{"", "and on"})}},
	}
	joinAcrossPages(pages)
	want = [][]string{{"Code", "Item"}, {"1", "long text goes on"}, {"", "and on"}}
	if got := dropEmptyColumns(pages[0].Blocks[0].Rows); !reflect.DeepEqual(got, want) {
		t.Errorf("empty column: rows %q, want %q", got, want)
	}
	if got := dropEmptyColumns([][]string{{"a", "", "b"}, {"c", "", ""}}); !reflect.DeepEqual(got, [][]string{{"a", "b"}, {"c", ""}}) {
		t.Errorf("dropEmptyColumns = %q", got)
	}

	// Not a continuation: other columns, text between, or a page between.
	other := part(true, []string{"", "x"})
	other.widths = []float64{120, 160}
	for name, pages := range map[string][]Page{
		"other widths": {{Blocks: []Block{part(false, []string{"1", "a"})}}, {Blocks: []Block{other}}},
		"text after": {
			{Blocks: []Block{part(false, []string{"1", "a"}), {Kind: "text", Text: "3. A further paragraph of the notice that follows the table on its page."}}},
			{Blocks: []Block{part(false, []string{"2", "b"})}}},
		"text before": {
			{Blocks: []Block{part(false, []string{"1", "a"})}},
			{Blocks: []Block{{Kind: "text", Text: "Annexure II"}, part(false, []string{"2", "b"})}}},
		"page between": {
			{Blocks: []Block{part(false, []string{"1", "a"})}},
			{Blocks: []Block{{Kind: "text", Text: "text only"}}},
			{Blocks: []Block{part(true, []string{"", "b"})}}},
	} {
		joinAcrossPages(pages)
		if n := len(pages[0].Blocks[0].Rows); n != 1 {
			t.Errorf("%s: joined (%d rows), want the tables left apart", name, n)
		}
	}
}

func TestSplitCommand(t *testing.T) {
	for in, want := range map[string][]string{
		"":          nil,
		"tesseract": {"tesseract"},
		"docker run --rm -i --init  img tesseract":       {"docker", "run", "--rm", "-i", "--init", "img", "tesseract"},
		`"/opt/my tools/tesseract" --tessdata-dir 'a b'`: {"/opt/my tools/tesseract", "--tessdata-dir", "a b"},
		`/opt/my\ tools/tesseract -l ""`:                 {"/opt/my tools/tesseract", "-l", ""},
		`C:\tess\tesseract.exe`:                          {`C:tesstesseract.exe`}, // a backslash escapes: quote such paths
		`'C:\tess\tesseract.exe'`:                        {`C:\tess\tesseract.exe`},
	} {
		if got := splitCommand(in); !reflect.DeepEqual(got, want) {
			t.Errorf("splitCommand(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMarkScans(t *testing.T) {
	list := "page   num  type   width height color comp bpc  enc interp  object ID x-ppi y-ppi size ratio\n" +
		"--------------------------------------------------------------------------------------------\n" +
		"   1     0 image    2550  3300  rgb     3   8  jpeg   no        10  0   300   300  745K 3.0%\n" +
		"   2     1 image    2550  3300  rgb     3   8  jpeg   no        18  0   300   300  817K 3.3%\n" +
		"   3     2 image     300   300  rgb     3   8  jpeg   no        19  0   300   300   17K 3.3%\n"
	shown := visibleChars(`<page number="1" position="absolute" top="0" left="0" height="1188" width="918">
<fontspec id="0" size="17" family="Helvetica" color="#000000"/>
</page>
<page number="2" position="absolute" top="0" left="0" height="1188" width="918">
<text top="100" left="90" width="300" height="17" font="0">Notification <b>No. 16</b> /2026-27 &amp; so on</text>
</page>`)
	if shown[1] != 0 || shown[2] != len("NotificationNo.16/2026-27&soon") {
		t.Errorf("visibleChars = %v", shown)
	}
	scanned := func(known bool) []bool {
		layers := make([]textLayer, 3)
		for i := range layers {
			layers[i].w, layers[i].h = 612, 792
		}
		markScans(layers, list, shown, known)
		return []bool{layers[0].scanned, layers[1].scanned, layers[2].scanned}
	}
	// Page 1: a picture with invisible text over it, a scan. Page 2: a
	// full-page background behind text drawn for the eye, not a scan. Page
	// 3: a small logo.
	if got := scanned(true); !reflect.DeepEqual(got, []bool{true, false, false}) {
		t.Errorf("scanned = %v, want [true false false]", got)
	}
	// Without pdftohtml the picture alone decides.
	if got := scanned(false); !reflect.DeepEqual(got, []bool{true, true, false}) {
		t.Errorf("scanned without pdftohtml = %v, want [true true false]", got)
	}
}

func TestParseTSV(t *testing.T) {
	tsv := "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n" +
		"4\t1\t1\t1\t1\t0\t100\t200\t400\t40\t-1\t\n" +
		"5\t1\t1\t1\t1\t1\t100\t205\t80\t30\t96.5\t4401\n" +
		"5\t1\t1\t1\t1\t2\t200\t230\t10\t8\t91\t,\n" +
		"5\t1\t1\t1\t1\t3\t230\t205\t40\t30\t95\t \n"
	got := parseTSV(tsv)
	want := []word{
		{x0: 100, y0: 200, x1: 180, y1: 240, text: "4401", conf: 96.5},
		{x0: 200, y0: 200, x1: 210, y1: 240, text: ",", conf: 91},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseTSV\n got %+v\nwant %+v", got, want)
	}
}

func TestParseBBox(t *testing.T) {
	xhtml := `<page width="612.000000" height="792.000000">
          <word xMin="72.5" yMin="100" xMax="110" yMax="112">Wheat</word>
          <word xMin="115" yMin="100" xMax="130" yMax="112">&amp;</word>
</page>
<page width="595" height="842">
</page>`
	got := parseBBox(xhtml)
	if len(got) != 2 || got[0].w != 612 || got[1].h != 842 || len(got[1].words) != 0 {
		t.Fatalf("pages %+v", got)
	}
	want := []word{{x0: 72.5, y0: 100, x1: 110, y1: 112, text: "Wheat"}, {x0: 115, y0: 100, x1: 130, y1: 112, text: "&"}}
	if !reflect.DeepEqual(got[0].words, want) {
		t.Errorf("words %+v, want %+v", got[0].words, want)
	}
}

func TestParsePGM(t *testing.T) {
	img, err := parsePGM([]byte("P5\n3 2\n255\n\x00\x0a\xff\x01\x02\x03"))
	if err != nil || img.Rect.Dx() != 3 || img.Rect.Dy() != 2 || img.Pix[1] != 10 || img.Pix[5] != 3 {
		t.Errorf("parsePGM: %v %+v", err, img)
	}
	if _, err := parsePGM([]byte("P5\n3 2\n255\n\x00")); err == nil {
		t.Error("a short image was accepted")
	}
}

// makePDF builds a one-page letter-size PDF from a content stream.
func makePDF(content string) []byte {
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	var offsets []int
	for i, o := range objs {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return b.Bytes()
}

// tablePDF draws a ruled 3x3 table whose last column is merged over the two
// lower rows. With text it also has a text layer.
func tablePDF(text bool) []byte {
	var c strings.Builder
	rule := func(x0, y0, x1, y1 int) { fmt.Fprintf(&c, "%d %d m %d %d l S\n", x0, y0, x1, y1) }
	put := func(x, y int, s string) {
		if text {
			fmt.Fprintf(&c, "BT /F1 11 Tf %d %d Td (%s) Tj ET\n", x, y, s)
		}
	}
	c.WriteString("1 w\n")
	rule(72, 600, 522, 600)
	rule(72, 560, 522, 560)
	rule(72, 520, 372, 520) // stops short: merged cell on the right
	rule(72, 480, 522, 480)
	for _, x := range []int{72, 172, 372, 522} {
		rule(x, 480, x, 600)
	}
	put(72, 700, "Notification No. 46/2026 dated 30.10.2026")
	put(80, 575, "ITC(HS) Code")
	put(180, 575, "Description")
	put(380, 575, "Revised Policy")
	put(80, 535, "4401 31 00")
	put(180, 535, "Wood pellets")
	put(80, 495, "4401 32 00")
	put(180, 495, "Wood briquettes")
	put(380, 515, "Restricted")
	put(72, 420, "2. This Notification comes into effect immediately.")
	return makePDF(c.String())
}

// needTools skips a test whose external tools are missing. A machine that is
// meant to have them sets PDFREAD_REQUIRE_TOOLS=1 and the test fails
// instead, so "ok" there cannot mean "nothing was run". The read path as a
// whole is also run without any tool by the TestFake tests.
func needTools(t *testing.T, names ...string) {
	t.Helper()
	for _, n := range names {
		if _, err := exec.LookPath(n); err != nil {
			missing(t, "%s is not installed", n)
		}
	}
}

func missing(t *testing.T, format string, args ...any) {
	t.Helper()
	if os.Getenv("PDFREAD_REQUIRE_TOOLS") != "" {
		t.Fatalf(format, args...)
	}
	t.Skipf(format, args...)
}

const tableText = "[page 1]\n" +
	"Notification No. 46/2026 dated 30.10.2026\n" +
	"| ITC(HS) Code | Description | Revised Policy |\n" +
	"| --- | --- | --- |\n" +
	"| 4401 31 00 | Wood pellets | Restricted |\n" +
	"| 4401 32 00 | Wood briquettes | Restricted |\n" +
	"2. This Notification comes into effect immediately.\n"

func TestReadTextLayer(t *testing.T) {
	needTools(t, "pdfinfo", "pdftotext", "pdftoppm")
	doc, err := Read(context.Background(), tablePDF(true))
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.Text(); got != tableText {
		t.Errorf("Text()\n got %q\nwant %q", got, tableText)
	}
	if p := doc.Pages[0]; p.Method != "text" || p.Confidence != 0 {
		t.Errorf("method %q confidence %v, want text 0", p.Method, p.Confidence)
	}
	again, _ := Read(context.Background(), tablePDF(true))
	if again.Text() != doc.Text() {
		t.Error("the same bytes read twice gave different text")
	}
}

// A scan on a machine with no OCR engine at all.
func TestReadScanWithoutOCR(t *testing.T) {
	needTools(t, "pdfinfo", "pdftotext", "pdftoppm")
	t.Setenv("PDFREAD_OCR", "")
	t.Setenv("PDFREAD_INDRA", "/nonexistent/indra-ocr")
	t.Setenv("PDFREAD_TESSERACT", "/nonexistent/tesseract")
	doc, err := Read(context.Background(), tablePDF(false)) // rules only: no text layer
	if err != nil {
		t.Fatalf("a page that cannot be read must not be an error: %v", err)
	}
	p := doc.Pages[0]
	if p.Method != "none" || p.Note == "" || len(p.Blocks) != 0 {
		t.Errorf("page %+v, want method none with a note", p)
	}
	if !strings.Contains(doc.Text(), "[page 1] not read:") {
		t.Errorf("Text() does not say the page was not read: %q", doc.Text())
	}
	if !reflect.DeepEqual(doc.Unread(), []int{1}) {
		t.Errorf("Unread() = %v, want [1]", doc.Unread())
	}
}

func TestReadNotPDF(t *testing.T) {
	if _, err := Read(context.Background(), []byte("<html>")); err == nil {
		t.Error("HTML was accepted as a PDF")
	}
	big := make([]byte, MaxBytes+1)
	copy(big, "%PDF-1.4")
	if _, err := Read(context.Background(), big); err == nil {
		t.Error("a PDF over MaxBytes was accepted")
	}
}

// TestOCRTable reads the test table as a scan would be read: from the
// rendered image alone. It needs tesseract (PDFREAD_TESSERACT).
func TestOCRTable(t *testing.T) {
	needTools(t, "pdftoppm")
	cmd := tesseractCmd()
	if err := exec.Command(cmd[0], append(cmd[1:], "--version")...).Run(); err != nil {
		missing(t, "tesseract cannot be run (%v): %v", cmd, err)
	}
	ctx := context.Background()
	img, err := render(ctx, tablePDF(true), 1, 300)
	if err != nil {
		t.Fatal(err)
	}
	img, cut, tables, _ := findTables(img, 300)
	words, err := ocrWith(ctx, engineTesseract, img, cut, tables, 300)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"ITC(HS) Code", "Description", "Revised Policy"},
		{"4401 31 00", "Wood pellets", "Restricted"},
		{"4401 32 00", "Wood briquettes", "Restricted"},
	}
	for _, b := range layoutPage(words, tables) {
		if b.Kind == "table" {
			if !reflect.DeepEqual(b.Rows, want) {
				t.Errorf("rows %q, want %q", b.Rows, want)
			}
			return
		}
	}
	t.Error("no table found")
}

// TestRunStops: a command that outlives its time limit is told to stop, and
// a child of it that still holds the output pipe cannot keep run1 waiting.
func TestRunStops(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	defer func(d time.Duration) { waitDelay = d }(waitDelay)
	waitDelay = 200 * time.Millisecond
	start := time.Now()
	// The trap shows the shell was asked (SIGTERM) and not just killed; the
	// sleep it leaves behind keeps stdout open for six seconds.
	_, err := run1(context.Background(), 300*time.Millisecond, nil, "sh", "-c", "trap 'echo asked; exit 0' TERM; sleep 6 & wait")
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want the deadline", err)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("run1 took %v after a 300ms limit", took)
	}
}
