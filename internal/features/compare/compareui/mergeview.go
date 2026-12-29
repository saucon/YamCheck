package compareui

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/saucon/YamCheck/internal/features/compare/comparedomain"
)

const placeWidth = unit.Dp(330)

// mergeItem is one entry of the merge report: a heading, or a key with an explanation
// and the places it refers to.
type mergeItem struct {
	heading string
	path    string
	text    string
	color   color.NRGBA
	places  []*mergePlace
}

type mergePlace struct {
	file  *file
	line  int
	value string
	kind  comparedomain.Kind
	open  widget.Clickable
}

// mergeVersions picks what takes part in the merge check: the base is the old text and
// the last version on screen the new one. A new text that was not filled in yet does
// not mean that everything is to be deleted, so the old one stands in, unless its content
// was merged into another file.
func (c *comparison) mergeVersions() (before, after *file) {
	cols := c.columns()
	after = cols[len(cols)-1]
	if after.content == "" && !c.joined.active() {
		after = c.base
	}
	return c.base, after
}

var findingTexts = map[comparedomain.FindingKind]string{
	comparedomain.ShapeConflict:   "A single value in one file and an object in another",
	comparedomain.RepeatedKey:     "Written twice in the same object, so the file cannot be read",
	comparedomain.NotAnObject:     "The file has no keys at the top level, so it cannot be read",
	comparedomain.SpellingVariant: "Same key in different spelling. Only one is used, the rest is lost without an error",
	comparedomain.EmptyValue:      "Empty, so it is dropped on loading",
	comparedomain.ExtraDocument:   "Everything after this --- is ignored",
}

func (u *UI) findingText(f comparedomain.Finding) string {
	switch f.Kind {
	case comparedomain.SharedKey:
		same := "different values"
		if f.SameValue {
			same = "the same value"
		}
		return fmt.Sprintf("Defined in %d files, with %s", len(f.Places), same)
	case comparedomain.InvalidText:
		return "Cannot be read: " + f.Message
	}
	return findingTexts[f.Kind]
}

var changeHeadings = map[comparedomain.ChangeKind]string{
	comparedomain.Missing:        "Missing: in the old texts, not in the new ones",
	comparedomain.Different:      "Changed value, same file",
	comparedomain.MovedDifferent: "Moved to another file, changed value",
	comparedomain.Moved:          "Moved to another file, same value",
	comparedomain.Fresh:          "Added: only in the new texts",
}

// recomputeMerge builds the report for the merge check view.
func (u *UI) recomputeMerge() {
	var before, after []*file
	var oldTexts, newTexts []string
	hasOld := false
	for _, c := range u.comparisons {
		b, a := c.mergeVersions()
		before, after = append(before, b), append(after, a)
		oldTexts, newTexts = append(oldTexts, b.content), append(newTexts, a.content)
		hasOld = hasOld || b.content != ""
	}
	u.merge = comparedomain.CheckMerge(newTexts)
	u.mergeItems = nil

	fatal := 0
	for _, f := range u.merge.Findings {
		if f.Kind.Fatal() {
			fatal++
		}
	}
	u.addFindings("Stops the service from starting", colBad, after, true)
	u.addFindings("Loads, but check this", colWarn, after, false)
	if hasOld {
		u.addChanges(comparedomain.CompareSettings(comparedomain.CheckMerge(oldTexts).Settings, u.merge.Settings), before, after)
	}
	if fatal > 0 || len(u.merge.Settings) == 0 {
		return
	}
	u.mergeItems = append(u.mergeItems, &mergeItem{heading: "Merged result", color: colText})
	for _, s := range u.merge.Settings {
		u.mergeItems = append(u.mergeItems, &mergeItem{path: s.Path, places: []*mergePlace{place(after, s.Place, comparedomain.Same)}})
	}
}

func place(files []*file, p comparedomain.Place, kind comparedomain.Kind) *mergePlace {
	return &mergePlace{file: files[p.Text], line: p.Line, value: p.Value, kind: kind}
}

func (u *UI) addFindings(heading string, c color.NRGBA, files []*file, fatal bool) {
	for _, f := range u.merge.Findings {
		if f.Kind.Fatal() != fatal {
			continue
		}
		if heading != "" {
			u.mergeItems = append(u.mergeItems, &mergeItem{heading: heading, color: c})
			heading = ""
		}
		item := &mergeItem{path: f.Path, text: u.findingText(f), color: c}
		for _, p := range f.Places {
			item.places = append(item.places, place(files, p, comparedomain.Same))
		}
		u.mergeItems = append(u.mergeItems, item)
	}
}

func (u *UI) addChanges(changes []comparedomain.SettingChange, before, after []*file) {
	last := comparedomain.ChangeKind(-1)
	for _, c := range changes {
		if c.Kind != last {
			last = c.Kind
			u.mergeItems = append(u.mergeItems, &mergeItem{heading: changeHeadings[c.Kind], color: colText})
		}
		item := &mergeItem{path: c.Path}
		if c.Kind != comparedomain.Fresh {
			item.places = append(item.places, place(before, c.Before, comparedomain.Removed))
		}
		if c.Kind != comparedomain.Missing {
			item.places = append(item.places, place(after, c.After, comparedomain.Added))
		}
		u.mergeItems = append(u.mergeItems, item)
	}
}

func (u *UI) updateMerge(gtx layout.Context) {
	for _, item := range u.mergeItems {
		for _, p := range item.places {
			if p.open.Clicked(gtx) {
				u.goTo(gtx, p.file, p.line)
			}
		}
	}
}

// goTo opens a line in the edit view.
func (u *UI) goTo(gtx layout.Context, f *file, line int) {
	f.owner.folded, f.shown = false, true
	u.setMode(modeEdit)
	u.scrollTo(f.owner)
	if line < 1 || line >= len(f.lineStart) {
		return
	}
	start, end := f.lineStart[line-1], f.lineStart[line]-1
	if u.vimKeys.Value {
		end = start // a selection would start visual mode
	}
	f.text.SetCaret(start, end)
	gtx.Execute(key.FocusCmd{Tag: &f.text})
	u.stale = true
}

func (u *UI) mergeSummary() (string, color.NRGBA) {
	fatal := 0
	for _, f := range u.merge.Findings {
		if f.Kind.Fatal() {
			fatal++
		}
	}
	switch {
	case fatal == 1:
		return "Merge fails: 1 problem", colBad
	case fatal > 1:
		return fmt.Sprintf("Merge fails: %d problems", fatal), colBad
	case len(u.merge.Settings) == 0:
		return "Nothing to merge yet. Paste the texts in the Edit view.", colMuted
	}
	return fmt.Sprintf("Merge works: %d keys from %d files", len(u.merge.Settings), len(u.comparisons)), colGood
}

func (u *UI) mergeView(gtx layout.Context) layout.Dimensions {
	style := material.List(u.theme, &u.lists[modeMerge])
	style.Indicator.Color = colMuted
	style.AnchorStrategy = material.Occupy
	return layout.Flex{Axis: layout.Vertical}.Layout(
		gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return bar(gtx, colStrip, func(gtx layout.Context) layout.Dimensions {
				s, c := u.mergeSummary()
				l := material.Label(u.theme, 15, s)
				l.Color = c
				return layout.Inset{Bottom: 8, Top: 2}.Layout(gtx, l.Layout)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return style.Layout(gtx, len(u.mergeItems), func(gtx layout.Context, i int) layout.Dimensions {
				return u.mergeEntry(gtx, i)
			})
		}),
	)
}

func (u *UI) mergeEntry(gtx layout.Context, i int) layout.Dimensions {
	item := u.mergeItems[i]
	if item.heading != "" {
		return layout.Inset{Top: 12, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return bar(gtx, colPanel, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 6}.Layout(gtx, u.label(item.heading, item.color))
			})
		})
	}
	var parts []layout.FlexChild
	if item.path != "" {
		path := material.Label(u.theme, u.codeSize, item.path)
		path.Font, path.Color = mono, classColors[comparedomain.ClassKey]
		parts = append(parts, layout.Rigid(u.foundLabel(path, u.found(nil, i, 0, item.path))))
	}
	if item.text != "" {
		text := item.text
		if u.hideValues.Value && item.path == "" {
			text = u.explain(text) // parser messages can quote the text
		}
		parts = append(parts, layout.Rigid(u.label(text, item.color)))
	}
	for n, p := range item.places {
		marks := u.found(nil, i, n+1, u.placeValue(p))
		parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.mergePlace(gtx, p, marks) }))
	}
	return layout.Inset{Top: 5, Bottom: 3, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
	})
}

// placeValue returns what may be shown of the value of a place.
func (u *UI) placeValue(p *mergePlace) string {
	if p.value != "" && u.hideValues.Value {
		return comparedomain.HiddenValue
	}
	return p.value
}

// mergePlace shows file and line, which open the editor, next to the value.
func (u *UI) mergePlace(gtx layout.Context, p *mergePlace, marks []foundMark) layout.Dimensions {
	where := p.file.owner.title() + ", " + p.file.title()
	if p.line > 0 {
		where += fmt.Sprintf(", line %d", p.line)
	}
	value := u.placeValue(p)
	left := min(gtx.Dp(placeWidth), gtx.Constraints.Max.X/2)
	return layout.Flex{}.Layout(
		gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Constraints{Min: image.Pt(left, 0), Max: image.Pt(left, gtx.Constraints.Max.Y)}
			return material.Clickable(gtx, &p.open, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = left
				l := material.Label(u.theme, 13, where)
				l.Color, l.MaxLines = colLink, 1
				return layout.Inset{Top: 2, Bottom: 2, Left: 12}.Layout(gtx, l.Layout)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if value == "" {
				return layout.Dimensions{}
			}
			return u.drawRow(gtx, []line{{
				kind: p.kind, isBase: p.kind == comparedomain.Removed, text: value, tokens: valueTokens(value), found: marks,
			}}, u.gutterWidth(gtx, 0))
		}),
	)
}

var (
	colWarn = rgb(0xf2c46d)
	colLink = rgb(0x9cc2ff)
)
