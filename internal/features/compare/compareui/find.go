package compareui

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/saucon/YamCheck/internal/features/compare/comparedomain"
)

const (
	maxQueryRunes = 1000
	// maxHits bounds the work for a query that matches almost everything.
	maxHits    = 20_000
	queryWidth = unit.Dp(300)
)

var (
	colFound        = rgb(0x6a4a14)
	colFoundCurrent = rgb(0xb8690f)
)

// findBar searches what the current view shows. While values are hidden it only sees
// the placeholders, so neither a highlight nor a count tells anything about them.
type findBar struct {
	query   widget.Editor
	options comparedomain.FindOptions
	shown   bool
	asked   bool // the shortcut was pressed

	searched findKey // what the hits belong to
	matcher  *comparedomain.Finder
	invalid  bool
	hits     []findHit
	current  int // index in hits, -1 if none

	// Where typing a query starts to look in the edit view.
	origin   *file
	originAt int

	open, close, previous, next    widget.Clickable
	matchCase, wholeWord, useRegex widget.Clickable
}

// findKey holds everything that decides about the hits.
type findKey struct {
	query      string
	options    comparedomain.FindOptions
	mode       viewMode
	hidden     bool
	allKeys    bool
	generation int
}

// findHit is a match in one piece of text. Pieces are the columns of a row, or its key
// path followed by the values. c is nil in views that are one list for all files.
type findHit struct {
	c          *comparison
	row, piece int
	span       comparedomain.Span
}

// foundMark is a match to highlight in a drawn text.
type foundMark struct {
	comparedomain.Span
	current bool
}

func (m foundMark) paint(gtx layout.Context, regions []widget.Region, offset image.Point) {
	c := colFound
	if m.current {
		c = colFoundCurrent
	}
	for _, r := range regions {
		fill(gtx, c, r.Bounds.Add(offset))
	}
}

// masked reports whether the view consists of editors that show nothing but dots.
func (u *UI) masked() bool {
	return u.hideValues.Value && (u.mode == modeEdit || u.mode == modeBase64)
}

func (u *UI) updateFind(gtx layout.Context) {
	b := &u.find
	if b.open.Clicked(gtx) || b.asked {
		b.asked = false
		u.openFind(gtx)
	}
	steps := 0
	if b.shown {
		steps = u.findKeys(gtx)
	}
	u.updateClipboardKeys(gtx, &b.query)
	for { // unlike other editors this one does not change any text to compare
		if _, ok := b.query.Update(gtx); !ok {
			break
		}
	}
	if b.close.Clicked(gtx) {
		u.closeFind(gtx)
	}
	if !b.shown {
		return
	}
	for _, o := range []struct {
		click *widget.Clickable
		on    *bool
	}{{&b.matchCase, &b.options.MatchCase}, {&b.wholeWord, &b.options.WholeWord}, {&b.useRegex, &b.options.Regex}} {
		if o.click.Clicked(gtx) {
			*o.on = !*o.on
		}
	}
	if b.previous.Clicked(gtx) {
		steps--
	}
	if b.next.Clicked(gtx) {
		steps++
	}
	if u.search() {
		u.showHit(u.firstHit())
	}
	for ; steps > 0; steps-- {
		u.stepHit(1)
	}
	for ; steps < 0; steps++ {
		u.stepHit(-1)
	}
}

// findKeys handles the keys of an open search and returns how many matches to move.
func (u *UI) findKeys(gtx layout.Context) int {
	b := &u.find
	escape := key.Filter{Name: key.NameEscape}
	if u.vimKeys.Value && u.mode == modeEdit {
		escape.Focus = &b.query // elsewhere it belongs to Vim
	}
	if pressed(gtx, escape) {
		u.closeFind(gtx)
		return 0
	}
	steps := 0
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &b.query, Name: key.NameReturn, Optional: key.ModShift},
			key.Filter{Focus: &b.query, Name: key.NameEnter, Optional: key.ModShift},
			key.Filter{Name: "G", Required: key.ModShortcut, Optional: key.ModShift},
		)
		if !ok {
			return steps
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			if ke.Modifiers.Contain(key.ModShift) {
				steps--
			} else {
				steps++
			}
		}
	}
}

// openFind shows the search bar. Text selected in an editor becomes the query.
func (u *UI) openFind(gtx layout.Context) {
	b := &u.find
	b.shown = true
	var ed *widget.Editor
	b.origin = nil
	switch u.mode {
	case modeEdit:
		for _, f := range u.allFiles() {
			if gtx.Focused(&f.text) {
				ed = &f.text
				b.origin, b.originAt = f, min(f.text.Selection())
			}
		}
	case modeBase64:
		for _, e := range u.base64.editors() {
			if gtx.Focused(e) {
				ed = e
			}
		}
	}
	if ed != nil && !u.hideValues.Value {
		s := ed.SelectedText()
		if s != "" && len(s) <= maxQueryRunes && !strings.ContainsAny(s, "\r\n") {
			b.query.SetText(s)
		}
	}
	b.query.SetCaret(b.query.Len(), 0)
	gtx.Execute(key.FocusCmd{Tag: &b.query})
}

// closeFind returns to the text, where the current match is selected.
func (u *UI) closeFind(gtx layout.Context) {
	b := &u.find
	b.shown = false
	if b.current >= 0 && b.current < len(b.hits) && b.searched.mode == u.mode {
		h := b.hits[b.current]
		switch u.mode {
		case modeEdit:
			if f := h.file(); f != nil {
				gtx.Execute(key.FocusCmd{Tag: &f.text})
			}
		case modeBase64:
			gtx.Execute(key.FocusCmd{Tag: u.base64.editors()[h.piece]})
		}
	}
	b.searched, b.matcher, b.hits, b.current = findKey{}, nil, nil, -1
}

// search brings the hits up to date and reports whether the query is a new one.
func (u *UI) search() bool {
	b := &u.find
	k := findKey{
		query: b.query.Text(), options: b.options, mode: u.mode, hidden: u.hideValues.Value,
		allKeys: u.allKeys(), generation: u.generation,
	}
	if k == b.searched {
		return false
	}
	last := b.searched
	b.searched = k
	b.matcher, b.invalid, b.hits = nil, false, nil
	if k.query != "" {
		var err error
		b.matcher, err = comparedomain.NewFinder(k.query, k.options)
		b.invalid = err != nil
		if b.invalid {
			b.matcher = nil
		}
	}
	if b.matcher != nil && !u.masked() {
		u.searchView()
	}
	isNew := k.query != last.query || k.options != last.options
	if isNew || k.mode != last.mode || k.allKeys != last.allKeys || b.current >= len(b.hits) {
		b.current = -1
	}
	return isNew
}

// searchView collects the hits in everything the current view lists, folded or not.
func (u *UI) searchView() {
	b := &u.find
	add := func(c *comparison, row int, pieces ...string) {
		for i, s := range pieces {
			if s == "" {
				continue
			}
			for _, span := range b.matcher.Find(s, maxHits-len(b.hits)) {
				b.hits = append(b.hits, findHit{c, row, i, span})
			}
		}
	}
	switch {
	case u.mode == modeBase64:
		for i, ed := range u.base64.editors() {
			for _, span := range b.matcher.Find(ed.Text(), maxHits-len(b.hits)) {
				b.hits = append(b.hits, findHit{nil, 0, i, span})
			}
		}
	case u.mode == modeMerge:
		for i, item := range u.mergeItems {
			add(nil, i, u.mergePieces(item)...)
		}
	case u.allKeys():
		if u.allKeysMessage() != "" {
			return
		}
		for i, k := range u.combined {
			add(nil, i, u.keyPieces(k.KeyRow)...)
		}
	case u.mode == modeEdit:
		for _, c := range u.comparisons {
			for i, f := range c.columns() {
				for row, l := range f.lines {
					for _, span := range b.matcher.Find(l, maxHits-len(b.hits)) {
						b.hits = append(b.hits, findHit{c, row, i, span})
					}
				}
			}
		}
	default:
		for _, c := range u.comparisons {
			for row := range c.rowCount(u.mode) {
				add(c, row, u.rowPieces(c, row)...)
			}
		}
	}
}

// rowPieces returns the texts that a result row shows.
func (u *UI) rowPieces(c *comparison, row int) []string {
	switch u.mode {
	case modeSide:
		return u.sideTexts(c, c.rows[c.visibleRows[row]])
	case modeUnified:
		if item := c.unified[row]; item.title == "" {
			_, _, s := u.unifiedText(c, item)
			return []string{s}
		}
	case modeKeys:
		return u.keyPieces(c.keyRows[c.visibleKeys[row]])
	}
	return nil
}

func (u *UI) keyPieces(row comparedomain.KeyRow) []string {
	pieces := []string{row.Path}
	for _, cell := range row.Cells {
		pieces = append(pieces, u.keyValue(cell))
	}
	return pieces
}

func (u *UI) mergePieces(item *mergeItem) []string {
	pieces := []string{item.path}
	for _, p := range item.places {
		pieces = append(pieces, u.placeValue(p))
	}
	return pieces
}

// found returns the matches in a text that is about to be drawn.
func (u *UI) found(c *comparison, row, piece int, s string) []foundMark {
	b := &u.find
	if !b.shown || b.matcher == nil || len(b.hits) == 0 {
		return nil
	}
	var out []foundMark
	for _, span := range b.matcher.Find(s, maxHits) {
		current := b.current >= 0 && b.hits[b.current] == findHit{c, row, piece, span}
		out = append(out, foundMark{span, current})
	}
	return out
}

// file returns the version that a hit of the edit view is in, nil if it is gone.
func (h findHit) file() *file {
	if cols := h.c.columns(); h.piece < len(cols) {
		return cols[h.piece]
	}
	return nil
}

// firstHit returns the hit from which a new search starts: the first one at or behind
// the caret, or on screen. It returns -1 if there are none.
func (u *UI) firstHit() int {
	b := &u.find
	at := -1
	switch {
	case u.mode == modeBase64:
	case u.mode == modeEdit:
		passed := false
		at = slices.IndexFunc(b.hits, func(h findHit) bool {
			f := h.file()
			if f == b.origin {
				passed = true
				return f.lineStart[h.row]+h.span.From >= b.originAt
			}
			return passed
		})
	default:
		first := u.lists[u.mode].Position.First
		at = slices.IndexFunc(b.hits, func(h findHit) bool { return u.hitItem(h) >= first })
	}
	if at < 0 && len(b.hits) > 0 {
		at = 0
	}
	return at
}

// hitItem returns the list position of a hit in a result view.
func (u *UI) hitItem(h findHit) int {
	if h.c == nil {
		return h.row
	}
	if h.c.folded {
		return u.headerIndex(h.c)
	}
	return u.headerIndex(h.c) + 1 + h.row
}

// stepHit goes to the next (1) or previous (-1) match, around the end if necessary.
func (u *UI) stepHit(direction int) {
	b := &u.find
	n := len(b.hits)
	switch {
	case n == 0:
		return
	case b.current >= 0:
		u.showHit((b.current + direction + n) % n)
	case direction > 0:
		u.showHit(u.firstHit())
	default:
		u.showHit((u.firstHit() - 1 + n) % n)
	}
}

// showHit makes a hit the current one and scrolls to it.
func (u *UI) showHit(i int) {
	b := &u.find
	b.current = i
	if i < 0 {
		return
	}
	h := b.hits[i]
	if h.c != nil {
		h.c.folded = false
	}
	switch u.mode {
	case modeBase64:
		u.base64.editors()[h.piece].SetCaret(h.span.From, h.span.From)
	case modeEdit:
		u.showInEditor(h)
	default:
		const margin = 3
		pos := &u.lists[u.mode].Position
		if item := u.hitItem(h); item < pos.First+1 || item >= pos.First+pos.Count-1 {
			*pos = layout.Position{BeforeEnd: true, First: max(0, item-margin)}
		}
	}
}

func (u *UI) showInEditor(h findHit) {
	f := h.file()
	if f == nil {
		return
	}
	pos := u.lists[modeEdit].Position
	at := slices.Index(u.comparisons, h.c)
	whole := at > pos.First && at < pos.First+pos.Count-1 || at == pos.First && pos.Offset == 0
	if len(u.comparisons) > 1 && !whole {
		u.scrollTo(h.c)
	}
	start, end := f.lineStart[h.row]+h.span.From, f.lineStart[h.row]+h.span.To
	u.find.origin, u.find.originAt = f, start
	if u.vimKeys.Value {
		end = start // a selection would start visual mode
	}
	f.text.SetCaret(start, end)
}

// findState is the text next to the query.
func (u *UI) findState() string {
	b := &u.find
	hidden := ""
	if u.hideValues.Value {
		hidden = " (values are hidden, Cmd+L shows them)"
	}
	more := ""
	if len(b.hits) >= maxHits {
		more = "+"
	}
	switch {
	case u.masked():
		return "Cannot search hidden text. Cmd+L shows it."
	case b.query.Len() == 0:
		return ""
	case b.invalid:
		return "Invalid pattern"
	case len(b.hits) == 0:
		return "No results" + hidden
	case b.current < 0:
		return fmt.Sprintf("%d%s results%s", len(b.hits), more, hidden)
	}
	return fmt.Sprintf("%d of %d%s%s", b.current+1, len(b.hits), more, hidden)
}

func (u *UI) findView(gtx layout.Context) layout.Dimensions {
	b := &u.find
	if !b.shown {
		return layout.Dimensions{}
	}
	return bar(gtx, colStrip, func(gtx layout.Context) layout.Dimensions {
		state, stateColor := u.findState(), colMuted
		if b.invalid || b.matcher != nil && len(b.hits) == 0 {
			stateColor = colBad
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(
			gtx,
			layout.Rigid(u.queryField),
			layout.Rigid(u.button(&b.matchCase, "Match case", b.options.MatchCase)),
			layout.Rigid(u.button(&b.wholeWord, "Whole word", b.options.WholeWord)),
			layout.Rigid(u.button(&b.useRegex, "Regex", b.options.Regex)),
			layout.Rigid(layout.Spacer{Width: 10}.Layout),
			layout.Rigid(u.button(&b.previous, "Previous match", false)),
			layout.Rigid(u.button(&b.next, "Next match", false)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 8, Right: 8, Bottom: 6}.Layout(gtx, u.label(state, stateColor))
			}),
			layout.Rigid(u.button(&b.close, "Close", false)),
		)
	})
}

func (u *UI) queryField(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Right: 8, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		macro := op.Record(gtx.Ops)
		width := min(gtx.Dp(queryWidth), gtx.Constraints.Max.X)
		gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
		dims := layout.UniformInset(5).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			style := material.Editor(u.theme, &u.find.query, "Find in this view")
			style.Font, style.TextSize = mono, 13
			style.SelectionColor, style.HintColor = colSelection, colMuted
			return style.Layout(gtx)
		})
		call := macro.Stop()
		fill(gtx, colBackground, image.Rectangle{Max: dims.Size})
		call.Add(gtx.Ops)
		return dims
	})
}

// foundLabel draws a label with its matches highlighted.
func (u *UI) foundLabel(l material.LabelStyle, marks []foundMark) layout.Widget {
	if len(marks) == 0 {
		return l.Layout
	}
	return func(gtx layout.Context) layout.Dimensions {
		macro := op.Record(gtx.Ops)
		var body widget.Selectable
		body.SetText(l.Text)
		c := colorCall(gtx, l.Color)
		dims := body.Layout(gtx.Disabled(), u.theme.Shaper, l.Font, l.TextSize, c, c)
		call := macro.Stop()
		for _, m := range marks {
			m.paint(gtx, body.Regions(m.From, m.To, nil), image.Point{})
		}
		call.Add(gtx.Ops)
		return dims
	}
}

// markedEditor draws an editor of plain text with matches highlighted.
func (u *UI) markedEditor(gtx layout.Context, style material.EditorStyle, piece int) layout.Dimensions {
	macro := op.Record(gtx.Ops)
	style.Font, style.TextSize = mono, u.codeSize
	style.SelectionColor, style.HintColor = colSelection, colMuted
	style.Editor.WrapPolicy = text.WrapGraphemes
	dims := style.Layout(gtx)
	call := macro.Stop()
	seen := false
	b := &u.find
	if b.shown && !u.masked() {
		for i, h := range b.hits {
			if h.piece != piece {
				continue
			}
			regions := style.Editor.Regions(h.span.From, h.span.To, nil)
			if len(regions) == 0 && seen {
				break // below the visible part
			}
			seen = seen || len(regions) > 0
			foundMark{h.span, i == b.current}.paint(gtx, regions, image.Point{})
		}
	}
	call.Add(gtx.Ops)
	return dims
}

func (b *findBar) init() {
	b.query.SingleLine = true
	b.query.MaxLen = maxQueryRunes
	b.current = -1
}
