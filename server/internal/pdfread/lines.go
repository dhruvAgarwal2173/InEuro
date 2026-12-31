package pdfread

import (
	"image"
	"math"
	"sort"
)

// bitmap is a thresholded page: pix[y*w+x] is 1 where the page is dark.
type bitmap struct {
	w, h int
	pix  []uint8
}

func newBitmap(w, h int) *bitmap { return &bitmap{w: w, h: h, pix: make([]uint8, w*h)} }

// transpose swaps x and y, so the horizontal run finder also finds vertical
// lines.
func (b *bitmap) transpose() *bitmap {
	t := newBitmap(b.h, b.w)
	for y := 0; y < b.h; y++ {
		row := b.pix[y*b.w : (y+1)*b.w]
		for x, v := range row {
			t.pix[x*t.w+y] = v
		}
	}
	return t
}

// threshold picks the dark/light cut for a gray page with Otsu's method, kept
// inside a sane band: a nearly blank page has no real second peak and Otsu
// would otherwise call paper texture "dark".
func threshold(img *image.Gray) uint8 {
	var hist [256]float64
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		row := img.Pix[(y-img.Rect.Min.Y)*img.Stride:]
		for x := 0; x < img.Rect.Dx(); x++ {
			hist[row[x]]++
		}
	}
	total := float64(img.Rect.Dx() * img.Rect.Dy())
	var sum float64
	for i, n := range hist {
		sum += float64(i) * n
	}
	var best, bestVar, wB, sumB float64
	for i, n := range hist {
		wB += n
		if wB == 0 {
			continue
		}
		wF := total - wB
		if wF == 0 {
			break
		}
		sumB += float64(i) * n
		d := sumB/wB - (sum-sumB)/wF
		if v := wB * wF * d * d; v > bestVar {
			bestVar, best = v, float64(i)
		}
	}
	return uint8(math.Min(200, math.Max(90, best)))
}

func binarize(img *image.Gray, cut uint8) *bitmap {
	b := newBitmap(img.Rect.Dx(), img.Rect.Dy())
	for y := 0; y < b.h; y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+b.w]
		out := b.pix[y*b.w:]
		for x, v := range row {
			if v <= cut {
				out[x] = 1
			}
		}
	}
	return b
}

// run is one stretch of dark pixels on a single row, x0..x1 inclusive.
type run struct{ y, x0, x1 int }

// seg is a ruled line: it spans a..b along its direction and sits at pos
// across it (for a horizontal line a..b are x and pos is y). pos is the
// line's place at mid, and slope its drift per pixel along the line (what is
// left of scan skew), so at(x) follows the line from end to end.
type seg struct {
	a, b, pos int
	mid       float64
	slope     float64
}

func (s seg) at(along int) int {
	return s.pos + int(math.Round(s.slope*(float64(along)-s.mid)))
}

// findRuns returns the dark stretches of at least minLen pixels on each row.
// A pixel counts as dark when it or its neighbour above or below is dark, and
// gaps of up to two pixels are bridged: a scanned line is never perfectly
// straight or solid.
func findRuns(b *bitmap, minLen int) []run {
	const maxGap = 2
	var out []run
	d := make([]uint8, b.w)
	for y := 0; y < b.h; y++ {
		copy(d, b.pix[y*b.w:(y+1)*b.w])
		if y > 0 {
			for x, v := range b.pix[(y-1)*b.w : y*b.w] {
				d[x] |= v
			}
		}
		if y+1 < b.h {
			for x, v := range b.pix[(y+1)*b.w : (y+2)*b.w] {
				d[x] |= v
			}
		}
		start, last := -1, -1
		for x := 0; x <= b.w; x++ {
			if x < b.w && d[x] != 0 {
				if start < 0 {
					start = x
				}
				last = x
				continue
			}
			if start >= 0 && (x == b.w || x-last > maxGap) {
				if last-start+1 >= minLen {
					out = append(out, run{y, start, last})
				}
				start = -1
			}
		}
	}
	return out
}

// mergeRuns joins runs that belong to the same physical line: runs on rows at
// most two apart that overlap or nearly touch (joinGap) end to end. That
// follows a slightly skewed line as it steps from row to row and closes small
// breaks. Groups shorter than minLen are text strokes; groups thicker than
// maxThick are blobs (pictures, scan shadows, filled boxes), not rules.
func mergeRuns(runs []run, joinGap, minLen, maxThick int) []seg {
	parent := make([]int, len(runs))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	lo := 0 // first run on a row within reach of the current one
	for i, r := range runs {
		for runs[lo].y < r.y-2 {
			lo++
		}
		for j := lo; j < i; j++ {
			s := runs[j]
			if r.x0 <= s.x1+joinGap && s.x0 <= r.x1+joinGap {
				if a, b := find(i), find(j); a != b {
					parent[a] = b
				}
			}
		}
	}
	groups := map[int][]run{}
	var order []int
	for i, r := range runs {
		root := find(i)
		if _, ok := groups[root]; !ok {
			order = append(order, root)
		}
		groups[root] = append(groups[root], r)
	}
	var out []seg
	for _, root := range order {
		g := groups[root]
		a, b := g[0].x0, g[0].x1
		var n, sy, sx, sxx, sxy float64
		for _, r := range g {
			a, b = min(a, r.x0), max(b, r.x1)
			l := float64(r.x1 - r.x0 + 1)
			xc := float64(r.x0+r.x1) / 2
			n += l
			sy += l * float64(r.y)
			sx += l * xc
			sxx += l*xc*xc + l*l*l/12 // every pixel of the run counts, not just its centre
			sxy += l * xc * float64(r.y)
		}
		length := b - a + 1
		if length < minLen || n/float64(length) > float64(maxThick) {
			continue
		}
		s := seg{a: a, b: b, pos: int(math.Round(sy / n)), mid: sx / n}
		if v := sxx - sx*sx/n; v > 0 {
			s.slope = (sxy - sx*sy/n) / v
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].pos != out[j].pos {
			return out[i].pos < out[j].pos
		}
		return out[i].a < out[j].a
	})
	return out
}

// findLines returns the horizontal and vertical ruled lines of a page
// rendered at dpi. The length floors only keep text strokes out; whether a
// line is part of a table is decided later, by what it crosses.
func findLines(b *bitmap, dpi float64) (hs, vs []seg) {
	minRun := int(dpi / 10)
	joinGap := int(dpi / 30)
	maxThick := int(dpi / 20)
	hs = mergeRuns(findRuns(b, minRun), joinGap, int(dpi*0.3), maxThick)
	vs = mergeRuns(findRuns(b.transpose(), minRun), joinGap, int(dpi*0.15), maxThick)
	return hs, vs
}

// paper is the usual shade of the page background: the most common shade
// lighter than cut. Erased rules and the gaps between stacked cells are
// painted in it, so they leave no edge for OCR to read as a stroke.
func paper(img *image.Gray, cut uint8) uint8 {
	var hist [256]int
	for _, v := range img.Pix {
		hist[v]++
	}
	best := 255
	for v := int(cut) + 1; v < 256; v++ {
		if hist[v] > hist[best] {
			best = v
		}
	}
	return uint8(best)
}

// ruleCut is a second, paler dark/light cut. A table's inner rules are
// sometimes hairlines that scan as light gray, lighter than any text, and
// the ordinary cut misses them. At this shade smudges and show-through make
// lines too, so what it finds is only used to close gaps in firm lines (see
// bridges).
func ruleCut(cut, paper uint8) uint8 {
	return cut + uint8(float64(paper-cut)*0.6)
}

// bridges joins firm pieces of one rule where a faint line spans the gap
// between them: the pale stretch of a rule that is firm elsewhere. It
// returns the joined rules; where the firm line was already whole nothing
// is added. Short pieces do not count: a bracket standing by a rule is not
// part of it.
func bridges(faint, firm []seg, dpi float64) []seg {
	near := int(dpi / 20)
	var out []seg
	for _, f := range faint {
		lo, hi, pieces := f.b, f.a, 0
		for _, s := range firm {
			if abs(f.pos-s.pos) <= near && s.b > f.a-near && s.a < f.b+near && float64(s.b-s.a) >= 0.3*dpi {
				lo, hi = min(lo, s.a), max(hi, s.b)
				pieces++
			}
		}
		if pieces >= 2 {
			out = append(out, seg{a: lo, b: hi, pos: f.pos, mid: f.mid, slope: f.slope})
		}
	}
	return out
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// eraseLines paints the given lines out of img, so OCR sees clean text
// instead of letters fused with a rule. It works across the line one step
// at a time. The dark band through the line's position is the rule; where
// the band is no wider than the rule itself it is removed. Where it is
// wider a letter touches the rule (a stem set against the column line, an
// ascender under the row line): only the half of the rule away from the
// letter is removed, so the letter keeps its shape. Where dark runs on past
// both sides a stroke crosses the rule and nothing is removed. vertical
// says the lines are vertical.
func eraseLines(img *image.Gray, cut, fill uint8, segs []seg, vertical bool) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if vertical {
		w, h = h, w
	}
	px := func(along, across int) *uint8 {
		if vertical {
			return &img.Pix[along*img.Stride+across]
		}
		return &img.Pix[across*img.Stride+along]
	}
	const reach, limit = 3, 40 // pixels: how far off the rule may sit, how far to follow a band
	type band struct{ along, c, lo, hi int }
	for _, s := range segs {
		var bands []band
		var widths []float64
		for along := max(s.a, 0); along <= min(s.b, w-1); along++ {
			c, found := s.at(along), false
			for d := 0; d <= reach && !found; d++ {
				for _, y := range [2]int{c - d, c + d} {
					if y >= 0 && y < h && *px(along, y) <= cut {
						c, found = y, true
						break
					}
				}
			}
			if !found {
				continue
			}
			lo, hi := c, c
			for lo > 0 && c-lo < limit && *px(along, lo-1) <= cut {
				lo--
			}
			for hi < h-1 && hi-c < limit && *px(along, hi+1) <= cut {
				hi++
			}
			bands = append(bands, band{along, s.at(along), lo, hi})
			widths = append(widths, float64(hi-lo+1))
		}
		thick := int(median(widths))
		half := thick/2 + 2
		for _, b := range bands {
			lo, hi := b.lo, b.hi
			switch below, above := lo < b.c-half, hi > b.c+half; {
			case below && above:
				continue
			case below:
				lo = b.c + 1
			case above:
				hi = b.c - 1
			}
			for y := max(lo-1, 0); y <= min(hi+1, h-1); y++ {
				*px(b.along, y) = fill
			}
		}
	}
}

// skewOf estimates how far a scan is turned, as the rise of a horizontal
// line per pixel, from the rules long enough to measure it (a table rule or
// an underline of an inch or more). Zero when there is nothing to measure.
func skewOf(hs, vs []seg, dpi float64) float64 {
	var sum, weight float64
	add := func(segs []seg, sign float64) {
		for _, s := range segs {
			if l := float64(s.b - s.a); l >= dpi && math.Abs(s.slope) < 0.1 {
				sum += sign * s.slope * l
				weight += l
			}
		}
	}
	add(hs, 1)
	add(vs, -1) // a vertical line leans the other way
	if weight == 0 {
		return 0
	}
	return sum / weight
}

// findTables is the whole pixel side of reading a page: threshold it, find
// its rules, turn it level if it was scanned crooked (a rule that drifts a
// line's height across the page puts words in the wrong row) and build the
// tables. It returns the page as it should be read from then on, and the
// rotation applied, nil for none.
func findTables(img *image.Gray, dpi float64) (*image.Gray, uint8, []*table, *rotation) {
	cut := threshold(img)
	hs, vs := findLines(binarize(img, cut), dpi)
	var rot *rotation
	if skew := skewOf(hs, vs, dpi); math.Abs(skew) > 0.002 {
		r := newRotation(img.Rect.Dx(), img.Rect.Dy(), skew)
		rot, img = &r, deskew(img, r)
		hs, vs = findLines(binarize(img, cut), dpi)
	}
	// Second look, for hairline rules that scanned paler than text.
	fh, fv := findLines(binarize(img, ruleCut(cut, paper(img, cut))), dpi)
	hs = append(hs, bridges(fh, hs, dpi)...)
	vs = append(vs, bridges(fv, vs, dpi)...)
	fill := paper(img, cut)
	pale := func(t *table) []seg { return paleRows(img, t, fill-(fill-cut)/8, dpi) }
	return img, cut, buildTables(hs, vs, dpi, pale), rot
}

// paleRows looks inside a table for row rules too pale and broken for the
// run finder: a band a few pixels high where nearly every pixel across a
// column is a little darker than paper, with clean paper just above and
// below. Text never looks like that (it has gaps and is a line high), a
// hairline does. Once one column shows such a rule, the other columns need
// only show half of it: the same rule, more worn.
func paleRows(img *image.Gray, t *table, shade uint8, dpi float64) []seg {
	margin, clear := int(dpi/25), int(dpi/60)
	top, bottom := t.ys[0], t.ys[len(t.ys)-1]
	// cover[c][y-top]: share of column c's width that is shaded at y or a
	// neighbouring row (a hairline wanders by a pixel).
	cover := make([][]float64, t.cols())
	for c := range cover {
		x0, x1 := t.xs[c]+margin, t.xs[c+1]-margin
		if float64(x1-x0) < dpi/4 {
			continue
		}
		cover[c] = make([]float64, bottom-top+1)
		for y := max(top, 1); y <= min(bottom, img.Rect.Dy()-2); y++ {
			n := 0
			for x := x0; x < x1; x++ {
				i := y*img.Stride + x
				if img.Pix[i] < shade || img.Pix[i-img.Stride] < shade || img.Pix[i+img.Stride] < shade {
					n++
				}
			}
			cover[c][y-top] = float64(n) / float64(x1-x0)
		}
	}
	thin := func(c, y int, need float64) bool {
		v := cover[c]
		return v != nil && v[y-top] >= need && v[y-top-clear] <= 0.3 && v[y-top+clear] <= 0.3
	}
	var out []seg
	last := top
	for y := top + 2*clear; y <= bottom-2*clear; y++ {
		found := false
		for c := range cover {
			found = found || thin(c, y, 0.85)
		}
		if !found || y-last <= 2*clear {
			continue
		}
		last = y
		for c := range cover {
			if thin(c, y, 0.5) || thin(c, y-1, 0.5) || thin(c, y+1, 0.5) {
				out = append(out, seg{a: t.xs[c], b: t.xs[c+1], pos: y, mid: float64(t.xs[c]+t.xs[c+1]) / 2})
			}
		}
	}
	return out
}

// rotation turns the page about its centre so that lines rising by slope
// per pixel become level.
type rotation struct{ cx, cy, sin, cos float64 }

func newRotation(w, h int, slope float64) rotation {
	a := math.Atan(slope)
	return rotation{float64(w) / 2, float64(h) / 2, math.Sin(a), math.Cos(a)}
}

// source is the point of the skewed page that lands on (x, y) once level.
func (r rotation) source(x, y float64) (float64, float64) {
	dx, dy := x-r.cx, y-r.cy
	return r.cx + dx*r.cos - dy*r.sin, r.cy + dx*r.sin + dy*r.cos
}

// level is the reverse: where a point of the skewed page lands.
func (r rotation) level(x, y float64) (float64, float64) {
	dx, dy := x-r.cx, y-r.cy
	return r.cx + dx*r.cos + dy*r.sin, r.cy - dx*r.sin + dy*r.cos
}

// deskew returns the page turned level, with bilinear sampling so thin
// rules and small print survive. What falls outside the scan is white.
func deskew(img *image.Gray, r rotation) *image.Gray {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := image.NewGray(img.Rect)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sx, sy := r.source(float64(x), float64(y))
			x0, y0 := int(math.Floor(sx)), int(math.Floor(sy))
			if x0 < 0 || y0 < 0 || x0+1 >= w || y0+1 >= h {
				out.Pix[y*out.Stride+x] = 255
				continue
			}
			fx, fy := sx-float64(x0), sy-float64(y0)
			p := img.Pix[y0*img.Stride+x0:]
			q := img.Pix[(y0+1)*img.Stride+x0:]
			top := float64(p[0])*(1-fx) + float64(p[1])*fx
			bot := float64(q[0])*(1-fx) + float64(q[1])*fx
			out.Pix[y*out.Stride+x] = uint8(top*(1-fy) + bot*fy + 0.5)
		}
	}
	return out
}
