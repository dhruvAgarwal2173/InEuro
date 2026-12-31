package pdfread

import (
	"sort"
)

// table is a ruled grid. xs and ys are the column and row boundaries; a unit
// is the box between neighbouring boundaries, and owner maps each unit to the
// cell it belongs to (the smallest unit index of the cell), so a merged cell
// is several units with one owner.
type table struct {
	xs, ys []int
	owner  [][]int
	// openTop/openBottom: the grid had no closing rule on that side and the
	// vertical rules ran on, which is how a table that continues on the
	// next page looks.
	openTop, openBottom bool
	hs, vs              []seg // its rules: what OCR must not see
	dpi                 float64
}

func (t *table) rows() int { return len(t.ys) - 1 }
func (t *table) cols() int { return len(t.xs) - 1 }

// contains reports whether a point lies inside the table.
func (t *table) contains(x, y float64) bool {
	return x >= float64(t.xs[0]) && x <= float64(t.xs[len(t.xs)-1]) &&
		y >= float64(t.ys[0]) && y <= float64(t.ys[len(t.ys)-1])
}

// cellAt returns the cell (owner id) holding a point inside the table.
func (t *table) cellAt(x, y float64) int {
	c := clampInt(sort.SearchInts(t.xs, int(x)+1)-1, 0, t.cols()-1)
	r := clampInt(sort.SearchInts(t.ys, int(y)+1)-1, 0, t.rows()-1)
	return t.owner[r][c]
}

// cellRect is the pixel box of a cell: the bounding box of its units.
func (t *table) cellRect(id int) (x0, y0, x1, y1 int) {
	first := true
	for r := range t.owner {
		for c, o := range t.owner[r] {
			if o != id {
				continue
			}
			if first {
				x0, y0, x1, y1, first = t.xs[c], t.ys[r], t.xs[c+1], t.ys[r+1], false
				continue
			}
			x0, y0 = min(x0, t.xs[c]), min(y0, t.ys[r])
			x1, y1 = max(x1, t.xs[c+1]), max(y1, t.ys[r+1])
		}
	}
	return
}

// cells lists the distinct cells in reading order.
func (t *table) cells() []int {
	var out []int
	for r := range t.owner {
		for c, o := range t.owner[r] {
			if o == r*t.cols()+c {
				out = append(out, o)
			}
		}
	}
	return out
}

// grid lays cell texts out as rows and columns. A cell merged across columns
// puts its text in its first column and leaves the rest empty; a cell merged
// across rows repeats its text in every row it covers, so each row can be
// read on its own (a row is usually one tariff line). Rows with no text at
// all are dropped: they are spacing, not data. Empty columns stay until the
// parts of a table have been joined (dropEmptyColumns).
func (t *table) grid(text map[int]string) [][]string {
	rows := make([][]string, 0, t.rows())
	for r := range t.owner {
		row := make([]string, t.cols())
		any := false
		for c, o := range t.owner[r] {
			if c > 0 && t.owner[r][c-1] == o {
				continue
			}
			row[c] = text[o]
			any = any || row[c] != ""
		}
		if any {
			rows = append(rows, row)
		}
	}
	return rows
}

// widths are the column widths in points.
func (t *table) widths() []float64 {
	out := make([]float64, t.cols())
	for c := range out {
		out[c] = float64(t.xs[c+1]-t.xs[c]) * 72 / t.dpi
	}
	return out
}

// buildTables groups the lines that cross each other and turns each group
// into a grid. A lone underline, a letterhead rule or a signature stroke
// crosses nothing and so never becomes a table; a plain box around text
// (one cell) is not a table either.
//
// more, when not nil, is asked for further row rules once a grid is known
// (rules too pale to find without knowing where to look); the grid is then
// built again with them.
func buildTables(hs, vs []seg, dpi float64, more func(*table) []seg) []*table {
	tol := int(dpi / 25) // how far a line may stop short of the one it meets
	n := len(hs) + len(vs)
	parent := make([]int, n)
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
	for i, h := range hs {
		for j, v := range vs {
			if v.pos >= h.a-tol && v.pos <= h.b+tol && h.pos >= v.a-tol && h.pos <= v.b+tol {
				parent[find(i)] = find(len(hs) + j)
			}
		}
	}
	type group struct{ hs, vs []seg }
	groups := map[int]*group{}
	var order []int
	for i := 0; i < n; i++ {
		root := find(i)
		g := groups[root]
		if g == nil {
			g = &group{}
			groups[root] = g
			order = append(order, root)
		}
		if i < len(hs) {
			g.hs = append(g.hs, hs[i])
		} else {
			g.vs = append(g.vs, vs[i-len(hs)])
		}
	}
	var out []*table
	for _, root := range order {
		g := groups[root]
		if len(g.hs) == 0 || len(g.vs) == 0 || len(g.hs)+len(g.vs) < 3 {
			continue
		}
		t := buildGrid(g.hs, g.vs, dpi)
		if t != nil && more != nil {
			if extra := more(t); len(extra) > 0 {
				t = buildGrid(append(g.hs, extra...), g.vs, dpi)
			}
		}
		if t == nil || len(t.cells()) < 2 {
			continue
		}
		if float64(t.xs[len(t.xs)-1]-t.xs[0]) < dpi*0.8 || float64(t.ys[len(t.ys)-1]-t.ys[0]) < dpi*0.2 {
			continue
		}
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ys[0] < out[j].ys[0] })
	return out
}

// buildGrid makes one table from a connected group of lines. Boundaries are
// the distinct line positions. Where the outer border is missing on a side
// the lines of the other direction run past the last boundary; their ends
// then close the grid. Two units are separated only where a line really
// covers most of their shared edge, which is what keeps merged cells whole.
func buildGrid(hs, vs []seg, dpi float64) *table {
	near := int(dpi / 20) // positions this close are the same boundary
	open := int(dpi / 10) // overshoot that means "no border on this side"
	// A boundary is a line that ends on other lines. A short stroke that
	// merely touches the grid (a letter's stem on a rule) ends in mid-cell;
	// it may help cover an edge but does not make a row or column.
	av, ah := anchored(vs, hs, 2*near), anchored(hs, vs, 2*near)
	xs, ys := cluster(av, near), cluster(ah, near)
	t := &table{hs: ah, vs: av, dpi: dpi}
	if len(hs) > 0 && len(xs) > 0 {
		lo, hi := hs[0].a, hs[0].b
		for _, h := range hs {
			lo, hi = min(lo, h.a), max(hi, h.b)
		}
		if lo < xs[0]-open {
			xs = append([]int{lo}, xs...)
		}
		if hi > xs[len(xs)-1]+open {
			xs = append(xs, hi)
		}
	}
	if len(vs) > 0 && len(ys) > 0 {
		lo, hi := vs[0].a, vs[0].b
		for _, v := range vs {
			lo, hi = min(lo, v.a), max(hi, v.b)
		}
		if lo < ys[0]-open {
			ys = append([]int{lo}, ys...)
			t.openTop = true
		}
		if hi > ys[len(ys)-1]+open {
			ys = append(ys, hi)
			t.openBottom = true
		}
	}
	if len(xs) < 2 || len(ys) < 2 {
		return nil
	}
	t.xs, t.ys = xs, ys
	nr, nc := len(ys)-1, len(xs)-1
	parent := make([]int, nr*nc)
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
	union := func(a, b int) {
		a, b = find(a), find(b)
		if a > b {
			a, b = b, a
		}
		parent[b] = a // the smaller index wins, so the owner is the top-left unit
	}
	for r := 0; r < nr; r++ {
		for c := 0; c < nc; c++ {
			if c+1 < nc && !covered(vs, xs[c+1], ys[r], ys[r+1], near) {
				union(r*nc+c, r*nc+c+1)
			}
			if r+1 < nr && !covered(hs, ys[r+1], xs[c], xs[c+1], near) {
				union(r*nc+c, (r+1)*nc+c)
			}
		}
	}
	t.owner = make([][]int, nr)
	for r := range t.owner {
		t.owner[r] = make([]int, nc)
		for c := range t.owner[r] {
			t.owner[r][c] = find(r*nc + c)
		}
	}
	return t
}

// anchored returns the lines whose two ends each stop at a crossing line or
// run on past the outermost one (a table with no border on that side).
func anchored(segs, cross []seg, tol int) []seg {
	if len(cross) == 0 {
		return nil
	}
	lo, hi := cross[0].pos, cross[0].pos
	for _, c := range cross {
		lo, hi = min(lo, c.pos), max(hi, c.pos)
	}
	ends := func(e int) bool {
		if e <= lo+tol || e >= hi-tol {
			return true
		}
		for _, c := range cross {
			if e >= c.pos-tol && e <= c.pos+tol {
				return true
			}
		}
		return false
	}
	var out []seg
	for _, s := range segs {
		if ends(s.a) && ends(s.b) {
			out = append(out, s)
		}
	}
	return out
}

// cluster returns the distinct positions of a set of lines, merging positions
// closer than near (a double rule, or one rule found in two pieces).
func cluster(segs []seg, near int) []int {
	pos := make([]int, len(segs))
	for i, s := range segs {
		pos[i] = s.pos
	}
	sort.Ints(pos)
	var out []int
	for i := 0; i < len(pos); {
		j, sum := i, 0
		for j < len(pos) && (j == i || pos[j]-pos[j-1] <= near) {
			sum += pos[j]
			j++
		}
		out = append(out, sum/(j-i))
		i = j
	}
	return out
}

// covered reports whether lines at position pos cover at least half of the
// stretch from..to.
func covered(segs []seg, pos, from, to, near int) bool {
	var spans [][2]int
	for _, s := range segs {
		if s.pos < pos-near || s.pos > pos+near {
			continue
		}
		if a, b := max(s.a, from), min(s.b, to); b > a {
			spans = append(spans, [2]int{a, b})
		}
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i][0] < spans[j][0] })
	total, end := 0, from
	for _, sp := range spans {
		if sp[1] <= end {
			continue
		}
		total += sp[1] - max(sp[0], end)
		end = sp[1]
	}
	return total*2 >= to-from
}

func clampInt(v, lo, hi int) int { return max(lo, min(hi, v)) }
