package compareui

import (
	"encoding/base64"
	"fmt"
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// base64Tool turns any text, such as a PEM file, into Base64.
type base64Tool struct {
	plain, encoded     widget.Editor
	source             string // the text that encoded was made from
	paste, clear, copy widget.Clickable
}

func (b *base64Tool) init() {
	b.plain.MaxLen = maxFileBytes
	b.encoded.ReadOnly = true
}

// refresh encodes the current text: standard alphabet, padded, on a single line.
func (b *base64Tool) refresh() {
	if s := b.plain.Text(); s != b.source {
		b.source = s
		b.encoded.SetText(base64.StdEncoding.EncodeToString([]byte(s)))
	}
}

// describe states what exactly is encoded. A line break at the end is easy to miss
// and changes the result.
func (b *base64Tool) describe() string {
	switch {
	case b.source == "":
		return "empty"
	case strings.HasSuffix(b.source, "\n"):
		return fmt.Sprintf("%d bytes, including a line break at the end", len(b.source))
	}
	return fmt.Sprintf("%d bytes, no line break at the end", len(b.source))
}

func (u *UI) updateBase64(gtx layout.Context) {
	b := &u.base64
	if b.paste.Clicked(gtx) {
		if s, ok := u.takeClipboard(maxFileBytes, true); ok {
			u.setPlain(s)
		}
	}
	if b.clear.Clicked(gtx) {
		u.setPlain("")
		u.status = "Cleared."
	}
	if b.copy.Clicked(gtx) && b.source != "" {
		u.copyText(b.encoded.Text())
	}
	for _, ed := range []*widget.Editor{&b.plain, &b.encoded} {
		u.updateClipboardKeys(gtx, ed)
		u.drainEditor(gtx, ed)
	}
}

func (u *UI) setPlain(s string) {
	ed := &u.base64.plain
	ed.SetCaret(0, ed.Len())
	ed.Insert(s)
	ed.SetCaret(0, 0)
	u.stale = true
}

func (u *UI) base64View(gtx layout.Context) layout.Dimensions {
	b := &u.base64
	size := gtx.Constraints.Max
	return columnsOf(gtx, 2, func(gtx layout.Context, i int) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, size.Y))
		if i == 0 {
			return u.base64Column(gtx, "Text", b.describe(), "Paste or type any text, for example a PEM file", &b.plain,
				u.button(&b.paste, "Paste", false), u.button(&b.clear, "Clear", false))
		}
		state := fmt.Sprintf("%d characters on one line", b.encoded.Len())
		return u.base64Column(gtx, "Base64", state, "The result appears here", &b.encoded,
			u.button(&b.copy, "Copy", false))
	})
}

func (u *UI) base64Column(gtx layout.Context, title, state, hint string, ed *widget.Editor, actions ...layout.Widget) layout.Dimensions {
	header := func(gtx layout.Context) layout.Dimensions {
		var buttons []layout.FlexChild
		for _, a := range actions {
			buttons = append(buttons, layout.Rigid(a))
		}
		name := material.Label(u.theme, u.theme.TextSize, title)
		name.Font.Weight = font.Bold
		return layout.Flex{Axis: layout.Vertical}.Layout(
			gtx,
			layout.Rigid(name.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4, Bottom: 6}.Layout(gtx, u.label(state, colMuted))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx, buttons...)
			}),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(
		gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return bar(gtx, colPanel, header) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = gtx.Constraints.Max
				style := material.Editor(u.theme, ed, hint)
				style.Font, style.TextSize = mono, u.codeSize
				style.SelectionColor, style.HintColor = colSelection, colMuted
				ed.WrapPolicy = text.WrapGraphemes
				return style.Layout(gtx)
			})
		}),
	)
}
