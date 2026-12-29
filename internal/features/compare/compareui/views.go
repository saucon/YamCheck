package compareui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/saucon/YamCheck/internal/features/compare/comparedomain"
	"github.com/saucon/YamCheck/internal/features/compare/comparevim"
)

// look returns row colors and the sign that conveys the same without color.
func look(kind comparedomain.Kind, isBase bool) (background, hot color.NRGBA, sign string) {
	switch kind {
	case comparedomain.Changed:
		if isBase {
			return colRemoved, colRemovedHot, "-"
		}
		return colAdded, colAddedHot, "+"
	case comparedomain.Removed:
		return colRemoved, colRemovedHot, "-"
	case comparedomain.Added:
		return colAdded, colAddedHot, "+"
	case comparedomain.Absent:
		return colAbsent, colAbsent, ""
	case comparedomain.Hunk:
		return colPanel, colPanel, ""
	}
	return colBackground, colBackground, ""
}

func colorCall(gtx layout.Context, c color.NRGBA) op.CallOp {
	m := op.Record(gtx.Ops)
	paint.ColorOp{Color: c}.Add(gtx.Ops)
	return m.Stop()
}

// line is one piece of code to draw: gutter text, content and highlighted runes.
type line struct {
	kind   comparedomain.Kind
	isBase bool
	gutter string
	text   string
	spans  []comparedomain.Span
	tokens []comparedomain.Token
	found  []foundMark // positions in text, which is what is shown
}

// drawLine lays out a line and returns a function painting it at the row's height.
func (u *UI) drawLine(gtx layout.Context, l line, gutter int) (int, func(height int)) {
	background, hot, sign := look(l.kind, l.isBase)
	width := gtx.Constraints.Max.X
	pad := gtx.Dp(4)

	macro := op.Record(gtx.Ops)
	ngtx := gtx
	ngtx.Constraints = layout.Constraints{Max: image.Pt(max(0, gutter-pad), gtx.Constraints.Max.Y)}
	number := material.Label(u.theme, u.codeSize, l.gutter+" "+sign)
	number.Font, number.Color, number.Alignment, number.MaxLines = mono, colMuted, text.End, 1
	ngtx.Constraints.Min.X = ngtx.Constraints.Max.X
	numberDims := number.Layout(ngtx)
	numberCall := macro.Stop()

	macro = op.Record(gtx.Ops)
	tgtx := gtx.Disabled() // display only: no focus, no selection, no copying
	tgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, width-gutter-pad), gtx.Constraints.Max.Y)}
	body := widget.Selectable{WrapPolicy: text.WrapGraphemes}
	body.SetText(l.text)
	c := transparent
	if l.kind == comparedomain.Hunk {
		c = colMuted
	}
	dims := body.Layout(tgtx, u.theme.Shaper, mono, u.codeSize, colorCall(gtx, c), colorCall(gtx, c))
	if c == transparent {
		u.paintCode(tgtx, l.text, l.tokens, tgtx.Constraints.Max.X)
	}
	semantic.LabelOp(l.text).Add(gtx.Ops)
	bodyCall := macro.Stop()

	var marks []widget.Region
	if u.hideValues.Value {
		l.spans = nil // positions belong to the real text
	}
	for _, s := range l.spans {
		marks = append(marks, body.Regions(s.From, s.To, nil)...)
	}
	return max(dims.Size.Y, numberDims.Size.Y), func(height int) {
		defer clip.Rect{Max: image.Pt(width, height)}.Push(gtx.Ops).Pop()
		fill(gtx, background, image.Rect(0, 0, width, height))
		numberCall.Add(gtx.Ops)
		defer op.Offset(image.Pt(gutter, 0)).Push(gtx.Ops).Pop()
		for _, m := range marks {
			fill(gtx, hot, m.Bounds)
		}
		for _, m := range l.found {
			m.paint(gtx, body.Regions(m.From, m.To, nil), image.Point{})
		}
		bodyCall.Add(gtx.Ops)
	}
}

// drawRow draws lines next to each other at the height of the tallest.
func (u *UI) drawRow(gtx layout.Context, lines []line, gutter int) layout.Dimensions {
	paints := make([]func(int), len(lines))
	height := 0
	columnsOf(gtx, len(lines), func(cgtx layout.Context, i int) layout.Dimensions {
		h, p := u.drawLine(cgtx, lines[i], gutter)
		height, paints[i] = max(height, h), p
		return layout.Dimensions{}
	})
	return columnsOf(gtx, len(lines), func(_ layout.Context, i int) layout.Dimensions {
		paints[i](height)
		return layout.Dimensions{Size: image.Pt(0, height)}
	})
}

// gutterWidth fits digits numbers of the given count plus a sign.
func (u *UI) gutterWidth(gtx layout.Context, characters int) int {
	return gtx.Sp(u.codeSize)*62/100*(characters+3) + gtx.Dp(4)
}

func (u *UI) numberGutter(gtx layout.Context) int {
	return u.gutterWidth(gtx, len(strconv.Itoa(u.mostLines())))
}

// mostLines sizes the line number column, equal for all files so that they line up.
func (u *UI) mostLines() int {
	most := 100
	for _, f := range u.allFiles() {
		most = max(most, len(f.lineStart))
	}
	return most
}

func number(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// sideTexts returns what is shown of a row, per column.
func (u *UI) sideTexts(c *comparison, row comparedomain.Row) []string {
	cols, texts := c.columns(), make([]string, len(row.Cells))
	for n, cell := range row.Cells {
		texts[n] = u.display(cols[n], cell.Line, cell.Text)
	}
	return texts
}

func (u *UI) sideRow(gtx layout.Context, c *comparison, i int) layout.Dimensions {
	cols, row := c.columns(), c.rows[c.visibleRows[i]]
	lines, texts := make([]line, len(row.Cells)), u.sideTexts(c, row)
	for n, cell := range row.Cells {
		text := texts[n]
		lines[n] = line{
			kind: cell.Kind, isBase: n == 0, gutter: number(cell.Line), text: text,
			spans: cell.Spans, tokens: u.tokensOf(cols[n], cell.Line, text),
			found: u.found(c, i, n, text),
		}
	}
	return u.drawRow(gtx, lines, u.numberGutter(gtx))
}

// unifiedText returns what is shown of a line, and the version and line it is from.
func (u *UI) unifiedText(c *comparison, item unifiedItem) (*file, int, string) {
	f, n := item.target, item.line.New
	if n == 0 {
		f, n = c.base, item.line.Old
	}
	return f, n, u.display(f, n, item.line.Text)
}

func (u *UI) unifiedRow(gtx layout.Context, c *comparison, i int) layout.Dimensions {
	item := c.unified[i]
	if item.title != "" {
		return bar(gtx, colPanel, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 6}.Layout(gtx, u.label(item.title, colText))
		})
	}
	l := item.line
	digits := len(strconv.Itoa(u.mostLines()))
	numbers := pad(number(l.Old), digits) + " " + pad(number(l.New), digits)
	f, n, text := u.unifiedText(c, item)
	return u.drawRow(gtx, []line{{
		kind: l.Kind, gutter: numbers, text: text, spans: l.Spans, tokens: u.tokensOf(f, n, text),
		found: u.found(c, i, 0, text),
	}}, u.gutterWidth(gtx, 2*digits+1))
}

func pad(s string, width int) string {
	for len(s) < width {
		s = " " + s
	}
	return s
}

// keyValue returns what may be shown of a value.
func (u *UI) keyValue(cell comparedomain.KeyCell) string {
	if u.hideValues.Value && cell.Kind != comparedomain.Absent {
		return comparedomain.HiddenValue
	}
	return cell.Value
}

// keyCells draws the values of a key next to each other.
func (u *UI) keyCells(gtx layout.Context, c *comparison, row int, cells []comparedomain.KeyCell) layout.Dimensions {
	lines := make([]line, len(cells))
	for n, cell := range cells {
		value := u.keyValue(cell)
		lines[n] = line{
			kind: cell.Kind, isBase: n == 0, gutter: number(cell.Line), text: value,
			spans: cell.Spans, tokens: valueTokens(value), found: u.found(c, row, n+1, value),
		}
	}
	return u.drawRow(gtx, lines, u.numberGutter(gtx))
}

// keyTitle shows a key path, whether the key is new or removed, and a note on the right.
func (u *UI) keyTitle(gtx layout.Context, row comparedomain.KeyRow, cols []*file, note string, noteColor color.NRGBA, marks []foundMark) layout.Dimensions {
	path := material.Label(u.theme, u.codeSize, row.Path)
	path.Color = classColors[comparedomain.ClassKey]
	status, statusColor := "", colBad
	switch removed := row.RemovedIn(); {
	case row.IsNew():
		status, statusColor = "new key", colGood
	case len(removed) == len(row.Cells)-1 && len(removed) > 0:
		status = "removed key"
	case len(removed) > 0:
		var names []string
		for _, i := range removed {
			names = append(names, cols[i].title())
		}
		status = "removed key in " + strings.Join(names, ", ")
	}
	return layout.Inset{Top: 6, Left: 10, Right: 10, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Baseline}.Layout(
			gtx,
			layout.Rigid(u.foundLabel(path, marks)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12}.Layout(gtx, u.label(status, statusColor))
			}),
			layout.Rigid(u.label(note, noteColor)),
		)
	})
}

func keyCounts(s comparedomain.KeyStats) string {
	return fmt.Sprintf("%d new, %d removed, %d changed", s.New, s.Removed, s.Changed)
}

// keyRow compares values by key path, whatever the order or formatting.
func (u *UI) keyRow(gtx layout.Context, c *comparison, i int) layout.Dimensions {
	row := c.keyRows[c.visibleKeys[i]]
	return layout.Flex{Axis: layout.Vertical}.Layout(
		gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.keyTitle(gtx, row, c.columns(), "", colMuted, u.found(c, i, 0, row.Path))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.keyCells(gtx, c, i, row.Cells) }),
	)
}

// editor draws the text with line numbers and highlights lines that differ.
func (u *UI) editor(gtx layout.Context, f *file) layout.Dimensions {
	size := gtx.Constraints.Max
	gutter := u.numberGutter(gtx)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()

	macro := op.Record(gtx.Ops)
	egtx := gtx
	egtx.Constraints = layout.Exact(image.Pt(max(0, size.X-gutter), size.Y))
	style := material.Editor(u.theme, &f.text, "Paste YAML here")
	style.Font, style.TextSize = mono, u.codeSize
	style.SelectionColor, style.HintColor = colSelection, colMuted
	colored := !u.hideValues.Value
	if colored {
		style.Color = transparent
	}
	f.text.WrapPolicy = text.WrapGraphemes
	offset := op.Offset(image.Pt(gutter, 0)).Push(gtx.Ops)
	style.Layout(egtx)
	offset.Pop()
	call := macro.Stop()

	first, last := 0, -1 // visible lines
	seen := false
	var regions []widget.Region
	var comments []image.Rectangle
	var found []func()
	column := slices.Index(f.owner.columns(), f)
	for i, mark := range f.marks {
		regions = f.text.Regions(f.lineStart[i], f.lineStart[i+1]-1, regions)
		if len(regions) == 0 {
			if seen {
				break // below the visible part
			}
			continue
		}
		if !seen {
			first = i
		}
		seen, last = true, i
		u.editorLine(gtx, i, mark.kind, f == f.owner.base, regions, gutter)
		_, hot, _ := look(mark.kind, f == f.owner.base)
		if u.hideValues.Value {
			continue // word marks and fading would reveal structure
		}
		for _, s := range mark.spans {
			for _, r := range f.text.Regions(f.lineStart[i]+s.From, f.lineStart[i]+s.To, nil) {
				fill(gtx, hot, r.Bounds.Add(image.Pt(gutter, 0)))
			}
		}
		for _, m := range u.found(f.owner, i, column, f.lines[i]) {
			at := f.text.Regions(f.lineStart[i]+m.From, f.lineStart[i]+m.To, nil)
			found = append(found, func() { m.paint(gtx, at, image.Pt(gutter, 0)) })
		}
		if u.noComments.Value && f.comments != nil && f.comments[i] >= 0 {
			for _, r := range f.text.Regions(f.lineStart[i]+f.comments[i], f.lineStart[i+1]-1, nil) {
				comments = append(comments, r.Bounds.Add(image.Pt(gutter, 0)))
			}
		}
	}
	if u.vimKeys.Value && f.vim.Mode() != comparevim.Insert && gtx.Focused(&f.text) {
		u.blockCaret(gtx, f, gutter)
	}
	call.Add(gtx.Ops)
	for _, paint := range found { // above the selection, below the colored text
		paint()
	}
	if colored {
		u.paintEditor(egtx, f, first, last, gutter)
	}
	// Text that can be edited must not become invisible, so comments only fade here.
	veil := colBackground
	veil.A = 0xb8
	for _, r := range comments {
		fill(gtx, veil, r)
	}
	return layout.Dimensions{Size: size}
}

// blockCaret marks the character that Vim commands act on.
func (u *UI) blockCaret(gtx layout.Context, f *file, gutter int) {
	at := f.vim.Cursor()
	regions := f.text.Regions(at, at+1, nil)
	if len(regions) == 0 {
		regions = f.text.Regions(at, at, nil)
	}
	if len(regions) == 0 {
		return
	}
	r := regions[0].Bounds
	r.Max.X = max(r.Max.X, r.Min.X+gtx.Sp(u.codeSize)/2)
	fill(gtx, colAccent, r.Add(image.Pt(gutter, 0)))
}

func (u *UI) editorLine(gtx layout.Context, i int, kind comparedomain.Kind, isBase bool, regions []widget.Region, gutter int) {
	background, _, sign := look(kind, isBase)
	bounds := regions[0].Bounds
	for _, r := range regions[1:] {
		bounds = bounds.Union(r.Bounds)
	}
	if kind != comparedomain.Same {
		fill(gtx, background, image.Rect(0, bounds.Min.Y, gtx.Constraints.Max.X, bounds.Max.Y))
	}
	defer op.Offset(image.Pt(0, regions[0].Bounds.Min.Y)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(gutter-gtx.Dp(4), gtx.Constraints.Max.Y))
	l := material.Label(u.theme, u.codeSize, strconv.Itoa(i+1)+" "+sign)
	l.Font, l.Color, l.Alignment, l.MaxLines = mono, colMuted, text.End, 1
	l.Layout(gtx)
}
