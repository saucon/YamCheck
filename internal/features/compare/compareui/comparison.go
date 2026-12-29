package compareui

import (
	"fmt"
	"slices"
	"strings"

	"gioui.org/gesture"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/saucon/YamCheck/internal/features/compare/comparedomain"
	"github.com/saucon/YamCheck/internal/features/compare/comparevim"
)

// comparison is one entry of the review, such as one secret: its versions, of which
// one is the base, and everything derived from comparing them.
type comparison struct {
	name   widget.Editor
	files  []*file // the versions
	base   *file
	folded bool
	height unit.Dp // chosen height in the edit view, 0 for automatic

	joined joined

	resize     gesture.Drag
	resizeFrom float32

	rows        []comparedomain.Row
	visibleRows []int
	unified     []unifiedItem
	keyRows     []comparedomain.KeyRow
	visibleKeys []int

	open, fold, addVersion, remove widget.Clickable
}

func (c *comparison) title() string { return titleOf(&c.name) }

func titleOf(name *widget.Editor) string {
	if n := strings.TrimSpace(name.Text()); n != "" {
		return n
	}
	return "Untitled"
}

// columns returns the versions on screen, base first.
func (c *comparison) columns() []*file {
	cols := []*file{c.base}
	for _, f := range c.files {
		if f.shown && f != c.base {
			cols = append(cols, f)
		}
	}
	return cols
}

// stats sums up the line changes of all versions on screen.
func (c *comparison) stats() comparedomain.Stats {
	var s comparedomain.Stats
	for _, f := range c.columns()[1:] {
		s.Added += f.stats.Added
		s.Removed += f.stats.Removed
	}
	return s
}

func (c *comparison) hasContent() bool {
	return slices.ContainsFunc(c.files, func(f *file) bool { return f.content != "" })
}

func (c *comparison) hasProblem() bool {
	return slices.ContainsFunc(c.columns(), func(f *file) bool { return f.problem != "" })
}

// recompute derives the comparison from the current texts.
func (c *comparison) recompute(hideComments, onlyChanges bool) {
	cols := c.columns()
	texts := make([]visibleText, len(cols))
	entries := make([][]comparedomain.Entry, len(cols))
	for i, f := range cols {
		var comments []int
		if hideComments {
			comments = f.comments
		}
		texts[i].lines, texts[i].numbers = comparedomain.Visible(f.content, comments)
		entries[i] = f.entries
	}
	c.rows = align(texts...)
	for i, f := range cols {
		f.marks = make([]lineMark, len(f.lineStart)-1)
		for _, r := range c.rows {
			if cell := r.Cells[i]; cell.Line > 0 {
				f.marks[cell.Line-1] = lineMark{cell.Kind, cell.Spans}
			}
		}
		f.stats = comparedomain.Count(c.rows, i)
	}
	c.unified = nil
	for i, f := range cols[1:] {
		c.unified = append(c.unified, unifiedItem{title: heading(c.base, f)})
		lines := comparedomain.Unified(align(texts[0], texts[i+1]), hunkContext)
		if lines == nil {
			c.unified = append(c.unified, unifiedItem{title: "No differences"})
		}
		for _, l := range lines {
			c.unified = append(c.unified, unifiedItem{target: f, line: l})
		}
	}
	c.keyRows = comparedomain.CompareKeys(entries[0], entries[1:]...)
	for i, f := range cols {
		f.keyStats = comparedomain.CountKeys(c.keyRows, i)
	}
	c.visibleRows = pick(len(c.rows), func(i int) bool { return !onlyChanges || c.rows[i].Changed() })
	c.visibleKeys = pick(len(c.keyRows), func(i int) bool { return !onlyChanges || c.keyRows[i].Changed() })
}

// rowCount returns the number of result rows in a view, 0 if there is only a message.
func (c *comparison) rowCount(mode viewMode) int {
	switch {
	case mode == modeSide:
		return len(c.visibleRows)
	case mode == modeUnified:
		return len(c.unified)
	case mode == modeKeys && !c.hasProblem():
		return len(c.visibleKeys)
	}
	return 0
}

// changed reports whether a result row differs from the base.
func (c *comparison) changed(mode viewMode, i int) bool {
	switch mode {
	case modeSide:
		return c.rows[c.visibleRows[i]].Changed()
	case modeUnified:
		it := c.unified[i]
		return it.title == "" && (it.line.Kind == comparedomain.Added || it.line.Kind == comparedomain.Removed)
	case modeKeys:
		return c.keyRows[c.visibleKeys[i]].Changed()
	}
	return false
}

// message explains why a view has no rows.
func (c *comparison) message(mode viewMode) string {
	switch {
	case len(c.columns()) == 1:
		return "Show a second version to compare"
	case mode == modeKeys && c.hasProblem():
		for _, f := range c.columns() {
			if f.problem != "" {
				return "Fix the YAML of " + f.title() + " to compare keys"
			}
		}
	case !c.hasContent():
		return "Nothing here yet. Paste the texts in the Edit view."
	}
	return "No differences"
}

// addComparison appends an entry with two empty versions.
func (u *UI) addComparison() *comparison {
	c := &comparison{}
	c.name.SingleLine = true
	c.name.MaxLen = 60
	u.created++
	c.name.SetText(fmt.Sprintf("File %d", u.created))
	u.comparisons = append(u.comparisons, c)
	u.addVersion(c).name.SetText("Old")
	u.addVersion(c).name.SetText("New")
	c.base = c.files[0]
	return c
}

func (u *UI) addVersion(c *comparison) *file {
	f := &file{owner: c, shown: true, vim: comparevim.New(&u.register)}
	f.text.ReadOnly = u.vimKeys.Value
	f.name.SingleLine = true
	f.name.MaxLen = 60
	f.name.SetText(fmt.Sprintf("Version %d", len(c.files)+1))
	f.text.MaxLen = maxFileBytes
	c.files = append(c.files, f)
	u.stale = true
	return f
}

// confirmRemoval asks once before content is discarded.
func (u *UI) confirmRemoval(what any, title string, hasContent bool) bool {
	if hasContent && u.removing != what {
		u.removing = what
		u.status = "Remove again to discard " + title + "."
		return false
	}
	u.removing = nil
	u.status = "Removed " + title + "."
	u.stale = true
	return true
}

func (u *UI) removeVersion(f *file) {
	if !u.confirmRemoval(f, u.fullTitle(f), f.content != "") {
		return
	}
	c := f.owner
	c.files = slices.DeleteFunc(c.files, func(other *file) bool { return other == f })
	if c.base == f {
		c.base = c.files[0]
	}
}

func (u *UI) removeComparison(c *comparison) {
	if u.confirmRemoval(c, c.title(), c.hasContent()) {
		u.comparisons = slices.DeleteFunc(u.comparisons, func(other *comparison) bool { return other == c })
	}
}

func (u *UI) openCount() int {
	n := 0
	for _, c := range u.comparisons {
		if !c.folded {
			n++
		}
	}
	return n
}

// toggleFoldAll folds everything, or unfolds everything if nothing is open.
func (u *UI) toggleFoldAll() {
	fold := u.openCount() > 0
	for _, c := range u.comparisons {
		c.folded = fold
	}
	u.current = -1
	u.lists[u.mode].Position = layout.Position{}
}

// allFiles returns the versions of all comparisons.
func (u *UI) allFiles() []*file {
	var out []*file
	for _, c := range u.comparisons {
		out = append(out, c.files...)
	}
	return out
}

// fullTitle names a version so that it is unique among all comparisons.
func (u *UI) fullTitle(f *file) string {
	if len(u.comparisons) == 1 {
		return f.title()
	}
	return f.owner.title() + " " + f.title()
}

func (u *UI) updateComparison(gtx layout.Context, c *comparison) {
	if c.open.Clicked(gtx) {
		c.folded = false
		if u.mode == modeMerge {
			u.setMode(modeEdit)
		}
		u.scrollTo(c)
	}
	if c.fold.Clicked(gtx) {
		c.folded = !c.folded
		u.current = -1
	}
	if c.addVersion.Clicked(gtx) {
		u.status = "Added " + u.fullTitle(u.addVersion(c)) + "."
	}
	if c.remove.Clicked(gtx) {
		u.removeComparison(c)
	}
	u.updateClipboardKeys(gtx, &c.name)
	u.drainEditor(gtx, &c.name)
	for _, f := range slices.Clone(c.files) {
		u.updateFile(gtx, f)
	}
}
