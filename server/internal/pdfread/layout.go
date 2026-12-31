package pdfread

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

// word is one word with its box in page pixels. conf is the OCR confidence
// (0-100), 0 for words from a text layer. doubt marks an OCR word that is
// probably misread.
type word struct {
	x0, y0, x1, y1 float64
	text           string
	conf           float64
	doubt          bool
}

func (w word) cx() float64 { return (w.x0 + w.x1) / 2 }
func (w word) cy() float64 { return (w.y0 + w.y1) / 2 }

// line is a row of words that sit on the same baseline, left to right.
type line struct {
	x0, y0, x1, y1 float64
	words          []word
}

func (l line) cy() float64     { return (l.y0 + l.y1) / 2 }
func (l line) height() float64 { return l.y1 - l.y0 }

func (l line) text() string { return markDoubt(l.words) }

// markDoubt joins words with spaces and wraps each run of doubtful ones as
// "[?: ...]". The words inside are exactly as read: the mark only tells the
// reader not to trust them, which matters most where it happens most, in
// the handwritten number and date of a notice. One mark per run keeps a
// line of badly read Devanagari from costing a mark a word.
func markDoubt(ws []word) string {
	var b strings.Builder
	for i, w := range ws {
		if i > 0 {
			b.WriteByte(' ')
		}
		if w.doubt && (i == 0 || !ws[i-1].doubt) {
			b.WriteString("[?: ")
		}
		b.WriteString(w.text)
		if w.doubt && (i+1 == len(ws) || !ws[i+1].doubt) {
			b.WriteByte(']')
		}
	}
	return b.String()
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	return s[len(s)/2]
}

// groupLines clusters words into lines by vertical centre. The tolerance is
// a fraction of the typical word height, so a superscript ("13th") stays on
// its line while the next line of text does not get pulled in.
func groupLines(ws []word) []line {
	if len(ws) == 0 {
		return nil
	}
	ws = append([]word(nil), ws...)
	heights := make([]float64, len(ws))
	for i, w := range ws {
		heights[i] = w.y1 - w.y0
	}
	tol := 0.4 * median(heights)
	sort.SliceStable(ws, func(i, j int) bool {
		if ws[i].cy() != ws[j].cy() {
			return ws[i].cy() < ws[j].cy()
		}
		return ws[i].x0 < ws[j].x0
	})
	var out []line
	var sum float64 // of the centres in the current line
	for _, w := range ws {
		if n := len(out); n > 0 {
			cur := &out[n-1]
			if math.Abs(w.cy()-sum/float64(len(cur.words))) <= tol {
				cur.words = append(cur.words, w)
				cur.x0, cur.x1 = math.Min(cur.x0, w.x0), math.Max(cur.x1, w.x1)
				cur.y0, cur.y1 = math.Min(cur.y0, w.y0), math.Max(cur.y1, w.y1)
				sum += w.cy()
				continue
			}
		}
		out = append(out, line{w.x0, w.y0, w.x1, w.y1, []word{w}})
		sum = w.cy()
	}
	for i := range out {
		l := out[i].words
		sort.SliceStable(l, func(a, b int) bool { return l[a].x0 < l[b].x0 })
	}
	return out
}

// joinLines joins the lines of a paragraph or cell with spaces. A line that
// ends in letter-hyphen and is followed by a letter is a word broken at the
// line end ("Non-" / "Basmati", "De-" / "oiled"): it is rejoined, keeping
// the hyphen, because whether the hyphen belongs to the word cannot be
// known. "pre- and post-shipment" is left alone.
func joinLines(parts []string) string {
	var b strings.Builder
	for i, p := range parts {
		if i > 0 && !hyphenBreak(parts[i-1], p) {
			b.WriteByte(' ')
		}
		b.WriteString(p)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func hyphenBreak(prev, next string) bool {
	p, n := []rune(prev), []rune(next)
	if len(p) < 2 || len(n) == 0 || p[len(p)-1] != '-' || !unicode.IsLetter(p[len(p)-2]) || !unicode.IsLetter(n[0]) {
		return false
	}
	switch strings.ToLower(strings.Fields(next)[0]) {
	case "and", "or", "to":
		return false
	}
	return true
}

// cellText is the text of one table cell: its words, line by line.
func cellText(ws []word) string {
	lines := groupLines(ws)
	parts := make([]string, len(lines))
	for i, l := range lines {
		parts[i] = l.text()
	}
	return joinLines(parts)
}

// flowStats describes the running text of a page: its margins and the usual
// distance between one line and the next.
type flowStats struct{ left, right, pitch float64 }

func measureFlow(lines []line) flowStats {
	var lefts, rights, pitches, heights []float64
	for i, l := range lines {
		heights = append(heights, l.height())
		if len(l.words) >= 3 {
			lefts, rights = append(lefts, l.x0), append(rights, l.x1)
		}
		if i > 0 {
			pitches = append(pitches, l.cy()-lines[i-1].cy())
		}
	}
	h := median(heights)
	var usual []float64
	for _, p := range pitches {
		if p < 3*h {
			usual = append(usual, p)
		}
	}
	st := flowStats{pitch: 1.5 * h}
	if len(usual) >= 3 {
		st.pitch = median(usual)
	}
	if len(lefts) > 0 {
		sort.Float64s(lefts)
		sort.Float64s(rights)
		st.left, st.right = lefts[len(lefts)/10], rights[len(rights)*9/10]
	}
	return st
}

// continues reports whether line b carries on the paragraph of line a: no
// blank gap between them, a runs to the right margin and b starts where a
// paragraph line would. Letterhead lines, headings and signature blocks fail the margin
// test and so stay one per line.
func (st flowStats) continues(a, b line) bool {
	width := st.right - st.left
	if b.cy()-a.cy() > 1.3*st.pitch || a.x1 < st.right-0.12*width {
		return false
	}
	// b starts at the margin, or under a (an indented list item, whose
	// later lines may hang a little further in).
	return b.x0 <= st.left+0.12*width || (b.x0 >= a.x0-0.01*width && b.x0 <= a.x0+0.1*width)
}

// alignedRows looks for a table drawn without rules at the start of lines:
// at least three consecutive lines that all have a wide gap at the same
// place. It returns how many lines the table takes (0 for none) and its
// rows. It is deliberately strict; a paragraph of justified text never has
// a gap wider than a line and a half is tall in the same place three times
// running.
func alignedRows(lines []line, st flowStats) (int, [][]string) {
	type span struct{ a, b float64 }
	gaps := func(l line) []span {
		var out []span
		for i := 1; i < len(l.words); i++ {
			if a, b := l.words[i-1].x1, l.words[i].x0; b-a > 1.5*l.height() {
				out = append(out, span{a, b})
			}
		}
		return out
	}
	if len(lines) < 3 {
		return 0, nil
	}
	corridors := gaps(lines[0])
	n := 0
	for i, l := range lines {
		if len(corridors) == 0 {
			break
		}
		if i > 0 {
			if l.cy()-lines[i-1].cy() > 1.6*st.pitch {
				break
			}
			var keep []span
			for _, c := range corridors {
				for _, g := range gaps(l) {
					if a, b := math.Max(c.a, g.a), math.Min(c.b, g.b); b-a >= 0.5*l.height() {
						keep = append(keep, span{a, b})
					}
				}
			}
			if len(keep) == 0 {
				break
			}
			corridors = keep
		}
		n++
	}
	if n < 3 {
		return 0, nil
	}
	rows := make([][]string, n)
	for i, l := range lines[:n] {
		cells := make([][]word, len(corridors)+1)
		for _, w := range l.words {
			c := 0
			for c < len(corridors) && w.cx() > corridors[c].b {
				c++
			}
			cells[c] = append(cells[c], w)
		}
		for _, c := range cells {
			rows[i] = append(rows[i], markDoubt(c))
		}
	}
	return n, rows
}

// textBlocks turns consecutive lines of running text into blocks: ruleless
// tables where the columns line up, paragraphs otherwise.
func textBlocks(lines []line, st flowStats) []Block {
	var out []Block
	for i := 0; i < len(lines); {
		if n, rows := alignedRows(lines[i:], st); n > 0 {
			out = append(out, Block{Kind: "table", Rows: rows})
			i += n
			continue
		}
		parts := []string{lines[i].text()}
		j := i + 1
		for j < len(lines) && st.continues(lines[j-1], lines[j]) {
			if n, _ := alignedRows(lines[j:], st); n > 0 {
				break
			}
			parts = append(parts, lines[j].text())
			j++
		}
		if s := joinLines(parts); s != "" {
			out = append(out, Block{Kind: "text", Text: s})
		}
		i = j
	}
	return out
}

// layoutPage puts a page's words in reading order: words inside a table go
// to their cell (by the centre of the word), the rest become paragraphs, and
// each table is emitted where it stands between them.
func layoutPage(words []word, tables []*table) []Block {
	cellWords := make([]map[int][]word, len(tables))
	for i := range cellWords {
		cellWords[i] = map[int][]word{}
	}
	var flow []word
words:
	for _, w := range words {
		for i, t := range tables {
			if t.contains(w.cx(), w.cy()) {
				id := t.cellAt(w.cx(), w.cy())
				cellWords[i][id] = append(cellWords[i][id], w)
				continue words
			}
		}
		flow = append(flow, w)
	}
	lines := groupLines(flow)
	st := measureFlow(lines)

	var out []Block
	var pending []line
	next := 0
	emitTables := func(before float64) {
		for next < len(tables) && float64(tables[next].ys[0]) < before {
			out = append(out, textBlocks(pending, st)...)
			pending = nil
			t := tables[next]
			text := map[int]string{}
			for id, ws := range cellWords[next] {
				text[id] = cellText(ws)
			}
			if rows := t.grid(text); len(rows) > 0 {
				out = append(out, Block{Kind: "table", Rows: rows, openTop: t.openTop, openBottom: t.openBottom, widths: t.widths()})
			}
			next++
		}
	}
	for _, l := range lines {
		emitTables(l.cy())
		pending = append(pending, l)
	}
	emitTables(math.Inf(1))
	return append(out, textBlocks(pending, st)...)
}
