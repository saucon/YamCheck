package compareui

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

var (
	colBackground = rgb(0x16181d)
	colPanel      = rgb(0x1e2128)
	colButton     = rgb(0x2c313a)
	colLine       = rgb(0x2c313a)
	colText       = rgb(0xd7dae0)
	colMuted      = rgb(0x98a1b0)
	colAccent     = rgb(0x2f62c4)
	colGood       = rgb(0x6fcf97)
	colBad        = rgb(0xff8b8b)
	colRemoved    = rgb(0x3d2024)
	colRemovedHot = rgb(0x8a323c)
	colAdded      = rgb(0x1a3525)
	colAddedHot   = rgb(0x2a7146)
	colAbsent     = rgb(0x111317)
	colSelection  = rgb(0x3a4f7a)
)

var mono = font.Font{Typeface: "Go Mono"}

const (
	defaultCodeSize = unit.Sp(13)
	minCodeSize     = unit.Sp(8)
	maxCodeSize     = unit.Sp(40)
)

func rgb(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff} // #nosec G115 -- byte extraction
}

func newTheme() *material.Theme {
	th := material.NewTheme()
	// Embedded fonts only: nothing is read from or cached on disk.
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	th.Face = "Go"
	th.TextSize = 14
	th.Palette = material.Palette{Bg: colBackground, Fg: colText, ContrastBg: colAccent, ContrastFg: rgb(0xffffff)}
	return th
}

// Layout processes input and draws the window.
func (u *UI) Layout(gtx layout.Context) layout.Dimensions {
	var dims layout.Dimensions
	if survives(func() { dims = u.draw(gtx) }) {
		return dims
	}
	u.stale = true
	u.resetLists() // an interrupted list cannot be drawn again
	gtx.Ops.Reset()
	paint.Fill(gtx.Ops, colBackground)
	return layout.Center.Layout(gtx, u.label("This view failed. Your texts are still in memory: Cmd+1 to Cmd+6 open another view.", colBad))
}

func (u *UI) draw(gtx layout.Context) layout.Dimensions {
	u.update(gtx)
	paint.Fill(gtx.Ops, colBackground)
	if !u.focused && u.autoHide.Value {
		return layout.Center.Layout(gtx, u.label("Hidden while another app has focus. Click to show.", colMuted))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(
		gtx,
		layout.Rigid(u.toolbar),
		layout.Rigid(u.options),
		layout.Rigid(u.findView),
		layout.Flexed(1, u.content),
		layout.Rigid(u.footer),
	)
}

func (u *UI) content(gtx layout.Context) layout.Dimensions {
	if u.mode == modeBase64 {
		return u.base64View(gtx)
	}
	return u.review(gtx)
}

func (u *UI) label(s string, c color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := material.Label(u.theme, 13, s)
		l.Color = c
		return l.Layout(gtx)
	}
}

func (u *UI) button(click *widget.Clickable, label string, active bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		b := material.Button(u.theme, click, label)
		b.TextSize = 13
		b.Inset = layout.Inset{Top: 5, Bottom: 5, Left: 10, Right: 10}
		b.Background, b.Color = colButton, colText
		if active {
			b.Background, b.Color = colAccent, rgb(0xffffff)
		}
		semantic.SelectedOp(active).Add(gtx.Ops)
		return layout.Inset{Right: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return b.Layout(gtx)
		})
	}
}

func (u *UI) checkbox(state *widget.Bool, label string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		c := material.CheckBox(u.theme, state, label)
		c.Size, c.TextSize, c.IconColor = 18, 13, colMuted
		return layout.Inset{Right: 8, Bottom: 6}.Layout(gtx, c.Layout)
	}
}

func bar(gtx layout.Context, bg color.NRGBA, w layout.Widget) layout.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 6, Left: 10, Right: 10}.Layout(gtx, w)
	call := macro.Stop()
	dims.Size.X = gtx.Constraints.Max.X
	fill(gtx, bg, image.Rectangle{Max: dims.Size})
	call.Add(gtx.Ops)
	return dims
}

func fill(gtx layout.Context, c color.NRGBA, r image.Rectangle) {
	paint.FillShape(gtx.Ops, c, clip.Rect(r).Op())
}

var modeHints = [modeCount]string{
	"Paste the old and new text of each file. Add file puts another one below.",
	"Changed lines next to each other",
	"Changed lines like in git, removed before added",
	"Values by key, whatever their order",
	"Merges all files into one configuration, where every key may exist only once. Click a place to edit it.",
	"Text on the left becomes Base64 on the right. This tool is independent of your files.",
}

func (u *UI) toolbar(gtx layout.Context) layout.Dimensions {
	return bar(gtx, colPanel, func(gtx layout.Context) layout.Dimensions {
		var items []layout.FlexChild
		for m := range modeBase64 { // the Base64 tool is in the footer
			items = append(items, layout.Rigid(u.button(&u.modeButtons[m], modeNames[m], m == u.mode)))
		}
		items = append(items, layout.Rigid(layout.Spacer{Width: 16}.Layout))
		if u.mode == modeSide || u.mode == modeUnified || u.mode == modeKeys {
			items = append(
				items,
				layout.Rigid(u.button(&u.previousChange, "Previous change", false)),
				layout.Rigid(u.button(&u.nextChange, "Next change", false)),
			)
		}
		items = append(
			items,
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(u.checkbox(&u.hideValues, "Hide values")),
			layout.Rigid(u.checkbox(&u.autoHide, "Hide when unfocused")),
		)
		if u.mode != modeBase64 {
			items = append(items, layout.Rigid(u.button(&u.sortAll, "Sort all A-Z", false)))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, items...)
	})
}

// options holds the display settings of the current view.
func (u *UI) options(gtx layout.Context) layout.Dimensions {
	return bar(gtx, colBackground, func(gtx layout.Context) layout.Dimensions {
		items := []layout.FlexChild{
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 8, Bottom: 6}.Layout(gtx, u.label(modeHints[u.mode], colMuted))
			}),
		}
		if u.mode != modeBase64 {
			items = append(items, layout.Rigid(u.checkbox(&u.showList, "File list")))
		}
		if u.mode == modeSide || u.mode == modeKeys {
			items = append(items, layout.Rigid(u.checkbox(&u.onlyChanges, "Only changes")))
		}
		if u.mode == modeKeys {
			items = append(items, layout.Rigid(u.checkbox(&u.oneList, "All files in one list")))
		}
		if u.mode == modeEdit {
			items = append(items, layout.Rigid(u.checkbox(&u.vimKeys, "Vim keys")))
			if len(u.oldFiles()) > 1 {
				items = append(items, layout.Rigid(u.button(&u.joinOld, "Merge old files into one new", false)))
			}
		}
		// The other views never show comments.
		if u.mode <= modeUnified && (u.hasComments() || u.noComments.Value) {
			items = append(items, layout.Rigid(u.checkbox(&u.noComments, "Hide comments")))
		}
		items = append(
			items,
			layout.Rigid(u.button(&u.find.open, "Find", u.find.shown)),
			layout.Rigid(u.button(&u.smaller, "A-", false)),
			layout.Rigid(u.button(&u.larger, "A+", false)),
		)
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, items...)
	})
}

func (u *UI) footer(gtx layout.Context) layout.Dimensions {
	return bar(gtx, colPanel, func(gtx layout.Context) layout.Dimensions {
		state, stateColor := "Network blocked by macOS. Nothing is saved.", colGood
		if !u.offline {
			state, stateColor = "NOT SANDBOXED: start the signed app, not the bare binary.", colBad
		}
		status, statusColor := u.status, colText
		if u.closePending() {
			status, statusColor = "Your texts are not saved anywhere. Close again within 5 seconds to discard them.", colBad
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(closeWindow)})
		}
		items := []layout.FlexChild{
			layout.Rigid(u.label(u.version+"   ", colMuted)),
			layout.Rigid(u.button(&u.checkUpdate, "Check for updates", false)),
			layout.Rigid(u.button(&u.modeButtons[modeBase64], modeNames[modeBase64], u.mode == modeBase64)),
			layout.Rigid(layout.Spacer{Width: 10}.Layout),
			layout.Rigid(u.label(state, stateColor)),
		}
		if u.hideValues.Value {
			items = append(items, layout.Rigid(u.label("    Values hidden, Cmd+L shows them.", colMuted)))
		}
		if n := u.protection.Blocked(); n > 0 {
			items = append(items, layout.Rigid(u.label(fmt.Sprintf("    %d injected input events blocked", n), colBad)))
		}
		items = append(items, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 24, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.E.Layout(gtx, u.label(status, statusColor))
			})
		}))
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, items...)
	})
}

// columnsOf splits the width evenly, with a divider between columns.
func columnsOf(gtx layout.Context, n int, cell func(gtx layout.Context, i int) layout.Dimensions) layout.Dimensions {
	divider := gtx.Dp(1)
	total := gtx.Constraints.Max.X
	height := 0
	for i := range n {
		x0, x1 := total*i/n, total*(i+1)/n
		cgtx := gtx
		cgtx.Constraints.Max.X = max(0, x1-x0-divider)
		cgtx.Constraints.Min.X = cgtx.Constraints.Max.X
		offset := op.Offset(image.Pt(x0, 0)).Push(gtx.Ops)
		height = max(height, cell(cgtx, i).Size.Y)
		offset.Pop()
	}
	for i := 1; i < n; i++ {
		x := total * i / n
		fill(gtx, colLine, image.Rect(x-divider, 0, x, height))
	}
	return layout.Dimensions{Size: image.Pt(total, height)}
}

// header shows name, role, state and actions of a column.
func (u *UI) header(gtx layout.Context, f *file) layout.Dimensions {
	return bar(gtx, colPanel, func(gtx layout.Context) layout.Dimensions {
		lines := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.headerTitle(gtx, f) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.headerState(gtx, f) }),
		}
		if u.mode == modeEdit {
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.headerActions(gtx, f) }))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	})
}

func (u *UI) headerTitle(gtx layout.Context, f *file) layout.Dimensions {
	name := material.Editor(u.theme, &f.name, "Name")
	name.Font.Weight = font.Bold
	name.SelectionColor = colSelection
	role := layout.Rigid(u.button(&f.setBase, "Set as base", false))
	if f == f.owner.base {
		role = layout.Rigid(u.button(&f.setBase, "Base", true))
	}
	items := []layout.FlexChild{layout.Flexed(1, name.Layout), role}
	if u.mode != modeEdit { // results keep the header small and have no other action
		items = append(items, layout.Rigid(u.button(&f.copy, "Copy", false)))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, items...)
}

func (u *UI) headerState(gtx layout.Context, f *file) layout.Dimensions {
	size := fmt.Sprintf("%.1f of 64 KiB", float64(len(f.content))/1024)
	role := u.vimState(f)
	if f != f.owner.base {
		if u.mode == modeKeys {
			role += keyCounts(f.keyStats) + "   "
		} else {
			role += fmt.Sprintf("+%d -%d   ", f.stats.Added, f.stats.Removed)
		}
	}
	state, c := role+size+"   valid YAML", colMuted
	switch {
	case f.problem != "":
		state, c = role+size+"   "+u.explain(f.problem), colBad
	case len(f.content) > secretLimit:
		state, c = role+size+"   too large for Secret Manager", colBad
	case f.content == "":
		state = role + "empty"
	}
	return layout.Inset{Top: 2, Bottom: 6}.Layout(gtx, u.label(state, c))
}

func (u *UI) headerActions(gtx layout.Context, f *file) layout.Dimensions {
	items := []layout.FlexChild{
		layout.Rigid(u.button(&f.paste, "Paste", false)),
		layout.Rigid(u.button(&f.copy, "Copy", false)),
		layout.Rigid(u.button(&f.sort, "Sort A-Z", false)),
	}
	if len(f.owner.files) > 1 {
		items = append(items, layout.Rigid(u.button(&f.remove, "Remove", u.removing == any(f))))
	}
	return layout.Flex{}.Layout(gtx, items...)
}
