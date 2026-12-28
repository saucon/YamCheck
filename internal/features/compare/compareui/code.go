package compareui

import (
	"image"
	"image/color"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"golang.org/x/image/math/fixed"

	"github.com/saucon/YamCheck/internal/features/compare/comparedomain"
)

// Gio's text widgets paint in one color. For colored YAML they lay out and handle the
// text but paint it transparent, and the glyphs are painted here at the same positions.

var transparent = color.NRGBA{}

var classColors = map[comparedomain.Class]color.NRGBA{
	comparedomain.ClassKey:       rgb(0x8ab8ff),
	comparedomain.ClassString:    rgb(0xe6cf94),
	comparedomain.ClassNumber:    rgb(0xf5a97f),
	comparedomain.ClassConstant:  rgb(0xd3a6f5),
	comparedomain.ClassComment:   rgb(0x98a1b0),
	comparedomain.ClassSymbol:    rgb(0xaab2c0),
	comparedomain.ClassReference: rgb(0x6fd3e0),
}

// glyphRow is one visual row of a wrapped line.
type glyphRow struct {
	start  int // rune position in the line
	glyphs []text.Glyph
}

// shapeLine wraps a line exactly like the editor and the read-only text do.
func (u *UI) shapeLine(gtx layout.Context, s string, width int) []glyphRow {
	u.theme.Shaper.LayoutString(text.Parameters{
		Font: mono, PxPerEm: fixed.I(gtx.Sp(u.codeSize)), MaxWidth: width,
		WrapPolicy: text.WrapGraphemes, Locale: gtx.Locale, DisableSpaceTrim: true,
	}, s)
	rows := []glyphRow{{}}
	at := 0
	for {
		g, ok := u.theme.Shaper.NextGlyph()
		if !ok {
			break
		}
		last := &rows[len(rows)-1]
		last.glyphs = append(last.glyphs, g)
		at += int(g.Runes)
		if g.Flags&text.FlagLineBreak != 0 {
			rows = append(rows, glyphRow{start: at})
		}
	}
	return rows
}

// paintRow paints a row with its baseline at y, colored by tokens.
func (u *UI) paintRow(gtx layout.Context, row glyphRow, tokens []comparedomain.Token, y int) {
	colorAt := func(at int) color.NRGBA {
		for len(tokens) > 0 && tokens[0].To <= at {
			tokens = tokens[1:]
		}
		if len(tokens) > 0 && tokens[0].From <= at {
			return classColors[tokens[0].Class]
		}
		return colText
	}
	at := row.start
	first := 0
	current := colorAt(at)
	for i, g := range row.glyphs {
		if c := colorAt(at); c != current {
			u.paintGlyphs(gtx, row.glyphs[first:i], current, y)
			first, current = i, c
		}
		at += int(g.Runes)
	}
	u.paintGlyphs(gtx, row.glyphs[first:], current, y)
}

func (u *UI) paintGlyphs(gtx layout.Context, glyphs []text.Glyph, c color.NRGBA, y int) {
	if len(glyphs) == 0 {
		return
	}
	origin := f32.Pt(float32(glyphs[0].X)/64, float32(y))
	defer op.Affine(f32.AffineId().Offset(origin)).Push(gtx.Ops).Pop()
	defer clip.Outline{Path: u.theme.Shaper.Shape(glyphs)}.Op().Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, c)
}

// paintCode paints a whole line that starts at the current offset.
func (u *UI) paintCode(gtx layout.Context, s string, tokens []comparedomain.Token, width int) {
	for _, row := range u.shapeLine(gtx, s, width) {
		if len(row.glyphs) > 0 {
			u.paintRow(gtx, row, tokens, int(row.glyphs[0].Y))
		}
	}
}

// tokensOf returns the colors for what is shown of a line of f.
func (u *UI) tokensOf(f *file, number int, shown string) []comparedomain.Token {
	if number == 0 {
		return nil
	}
	if u.hideValues.Value {
		// Colored by the placeholder, or the color would tell the type of the value.
		if lines := comparedomain.Highlight(shown); len(lines) > 0 {
			return lines[0]
		}
		return nil
	}
	n := utf8.RuneCountInString(shown) // a hidden comment shortens the line
	var out []comparedomain.Token
	for _, t := range f.tokens[number-1] {
		if t.From < n {
			t.To = min(t.To, n)
			out = append(out, t)
		}
	}
	return out
}

// valueTokens colors a value that stands alone.
func valueTokens(value string) []comparedomain.Token {
	return []comparedomain.Token{{
		Span:  comparedomain.Span{To: utf8.RuneCountInString(value)},
		Class: comparedomain.HighlightValue(value),
	}}
}

// paintEditorLine paints the visible rows of line i over the editor's own layout.
func (u *UI) paintEditorLine(gtx layout.Context, f *file, i, width int) {
	start, end := f.lineStart[i], f.lineStart[i+1]-1
	for _, row := range u.shapeLine(gtx, f.lines[i], width) {
		if len(row.glyphs) == 0 || start+row.start >= end {
			continue
		}
		at := f.text.Regions(start+row.start, start+row.start+1, nil)
		if len(at) == 0 {
			continue // scrolled out of view
		}
		u.paintRow(gtx, row, f.tokens[i], at[0].Bounds.Max.Y-at[0].Baseline)
	}
}

// paintEditor paints the given lines and the caret of the editor right of the gutter.
func (u *UI) paintEditor(gtx layout.Context, f *file, first, last, gutter int) {
	defer op.Offset(image.Pt(gutter, 0)).Push(gtx.Ops).Pop()
	for i := first; i <= last; i++ {
		u.paintEditorLine(gtx, f, i, gtx.Constraints.Max.X)
	}
	if gtx.Focused(&f.text) && !f.text.ReadOnly {
		u.paintCaret(gtx, f)
	}
}

// paintCaret replaces the caret of the editor, which is as transparent as its text.
func (u *UI) paintCaret(gtx layout.Context, f *file) {
	at := f.text.CaretCoords().Round()
	size := gtx.Sp(u.codeSize)
	half := max(1, gtx.Dp(1))
	fill(gtx, colText, image.Rect(at.X-half, at.Y-size, at.X+half, at.Y+size/4))
}
