package comparedomain

import "fmt"

// Kind classifies a cell relative to the base file.
type Kind int

const (
	// Same means the content equals the base.
	Same Kind = iota
	// Changed means the content is paired with the base but differs.
	Changed
	// Removed marks base content that no compared file has a partner for.
	Removed
	// Added marks content the base does not have.
	Added
	// Absent is filler: this file has nothing on that row.
	Absent
	// Hunk is a header line in unified output.
	Hunk
)

// Cell is one file's part of an aligned row. Line is 1-based, 0 when Absent.
// Spans are the changed words of a Changed cell.
type Cell struct {
	Kind  Kind
	Line  int
	Text  string
	Spans []Span
}

// Row is one aligned row; Cells[0] belongs to the base.
type Row struct{ Cells []Cell }

// Changed reports whether any file differs on this row.
func (r Row) Changed() bool {
	for _, c := range r.Cells {
		if c.Kind != Same {
			return true
		}
	}
	return false
}

// Align lines up any number of files against the base, side by side.
func Align(base []string, targets ...[]string) []Row {
	pairs := make([][]int, len(targets))
	// extra[i] is the number of rows needed for lines added before base line i.
	extra := make([]int, len(base)+1)
	for t, target := range targets {
		pairs[t] = pairLines(base, target)
		next := 0
		for i, p := range append(pairs[t][:len(base):len(base)], len(target)) {
			if p >= 0 {
				extra[i] = max(extra[i], p-next)
				next = p + 1
			}
		}
	}

	var rows []Row
	next := make([]int, len(targets))
	for i := range len(base) + 1 {
		first := len(rows)
		for range extra[i] {
			rows = append(rows, newRow(len(targets)+1))
		}
		for t, target := range targets {
			end := len(target)
			if i < len(base) {
				end = pairs[t][i]
			}
			for k := 0; next[t] < end; k++ {
				rows[first+k].Cells[t+1] = Cell{Kind: Added, Line: next[t] + 1, Text: target[next[t]]}
				next[t]++
			}
		}
		if i < len(base) {
			rows = append(rows, baseRow(base[i], i, targets, pairs, next))
		}
	}
	return rows
}

func newRow(n int) Row {
	r := Row{Cells: make([]Cell, n)}
	for i := range r.Cells {
		r.Cells[i].Kind = Absent
	}
	return r
}

func baseRow(text string, i int, targets [][]string, pairs [][]int, next []int) Row {
	row := newRow(len(targets) + 1)
	base := Cell{Kind: Same, Line: i + 1, Text: text}
	missing := 0
	for t, target := range targets {
		p := pairs[t][i]
		if p < 0 {
			missing++
			continue
		}
		next[t] = p + 1
		cell := Cell{Kind: Same, Line: p + 1, Text: target[p]}
		if cell.Text != text {
			cell.Kind = Changed
			var inBase []Span
			inBase, cell.Spans = changedWords(text, cell.Text)
			base.Kind, base.Spans = Changed, mergeSpans(base.Spans, inBase)
		}
		row.Cells[t+1] = cell
	}
	if missing > 0 && base.Kind == Same {
		base.Kind = Removed
	}
	row.Cells[0] = base
	return row
}

// Stats counts changed lines like git does: a changed line is one removal and one
// addition.
type Stats struct{ Added, Removed int }

// Count returns the line statistics of column col against the base.
func Count(rows []Row, col int) Stats {
	var s Stats
	for _, r := range rows {
		switch r.Cells[col].Kind {
		case Added:
			s.Added++
		case Changed:
			s.Added++
			s.Removed++
		case Absent:
			if r.Cells[0].Line > 0 {
				s.Removed++
			}
		}
	}
	return s
}

// UnifiedLine is one line of git-style output. Old and New are 1-based, 0 if none.
type UnifiedLine struct {
	Kind     Kind
	Old, New int
	Text     string
	Spans    []Span
}

// Unified renders two-column rows as git-style hunks with the given context.
func Unified(rows []Row, context int) []UnifiedLine {
	var out []UnifiedLine
	for i := 0; i < len(rows); {
		if !rows[i].Changed() {
			i++
			continue
		}
		start, end := max(0, i-context), i+1
		// Extend while the next change is close enough to share context.
		for j := end; j < len(rows) && j-end < 2*context+1; j++ {
			if rows[j].Changed() {
				end = j + 1
			}
		}
		end = min(len(rows), end+context)
		out = append(out, hunk(rows, start, end)...)
		i = end
	}
	return out
}

func hunk(rows []Row, start, end int) []UnifiedLine {
	out := []UnifiedLine{{Kind: Hunk}}
	var added []UnifiedLine
	flush := func() { out, added = append(out, added...), nil }
	var first, count [2]int
	for _, r := range rows[start:end] {
		for c := range 2 {
			if n := r.Cells[c].Line; n > 0 {
				if count[c] == 0 {
					first[c] = n
				}
				count[c]++
			}
		}
		old, new := r.Cells[0], r.Cells[1]
		if !r.Changed() {
			flush()
			out = append(out, UnifiedLine{Kind: Same, Old: old.Line, New: new.Line, Text: old.Text})
			continue
		}
		if old.Line > 0 {
			out = append(out, UnifiedLine{Kind: Removed, Old: old.Line, Text: old.Text, Spans: old.Spans})
		}
		if new.Line > 0 {
			added = append(added, UnifiedLine{Kind: Added, New: new.Line, Text: new.Text, Spans: new.Spans})
		}
	}
	flush()
	// Git reports the line before the hunk when a side is empty.
	for c := range 2 {
		for i := start - 1; count[c] == 0 && i >= 0 && first[c] == 0; i-- {
			first[c] = rows[i].Cells[c].Line
		}
	}
	out[0].Text = fmt.Sprintf("@@ -%d,%d +%d,%d @@", first[0], count[0], first[1], count[1])
	return out
}
