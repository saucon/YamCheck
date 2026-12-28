package compareui

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/saucon/YamCheck/internal/features/compare/comparedomain"
)

const (
	sidebarWidth = unit.Dp(210)
	// minEditHeight keeps stacked editors usable; more of them scroll.
	minEditHeight = unit.Dp(330)
	// foldedHeight is the room a folded file takes in the edit view.
	foldedHeight = unit.Dp(43)
	// smallestHeight is how far an open file can be dragged together.
	smallestHeight = unit.Dp(200)
	handleHeight   = unit.Dp(10)
)

// The review list holds, for every comparison, one header item followed by its rows,
// or by a single message if there are none. Folded comparisons only have the header.

func (u *UI) bodyLen(c *comparison) int {
	if c.folded {
		return 0
	}
	return max(1, c.rowCount(u.mode))
}

func (u *UI) listLen() int {
	if u.allKeys() {
		return len(u.combined)
	}
	n := 0
	for _, c := range u.comparisons {
		n += 1 + u.bodyLen(c)
	}
	return n
}

// locate resolves a list index to a comparison and its row, -1 being the header.
func (u *UI) locate(i int) (at, row int) {
	for at, c := range u.comparisons {
		n := 1 + u.bodyLen(c)
		if i < n {
			return at, i - 1
		}
		i -= n
	}
	return len(u.comparisons) - 1, -1
}

func (u *UI) headerIndex(c *comparison) int {
	i := 0
	for _, other := range u.comparisons {
		if other == c {
			break
		}
		i += 1 + u.bodyLen(other)
	}
	return i
}

// scrollTo brings a comparison to the top.
func (u *UI) scrollTo(c *comparison) {
	first := 0
	if u.allKeys() {
		first = u.firstKeyOf(c)
	} else if u.mode == modeEdit {
		for i, other := range u.comparisons {
			if other == c {
				first = i
			}
		}
	} else if first = u.headerIndex(c); first > 0 {
		first++ // the header is pinned as soon as it has scrolled away
	}
	u.lists[u.mode].Position = layout.Position{BeforeEnd: true, First: first}
	u.current = -1
}

func (u *UI) isChange(i int) bool {
	if u.allKeys() {
		return u.combined[i].Changed()
	}
	at, row := u.locate(i)
	c := u.comparisons[at]
	return row >= 0 && row < c.rowCount(u.mode) && c.changed(u.mode, row)
}

// jump goes to the next (1) or previous (-1) block of changes in any comparison.
func (u *UI) jump(direction int) {
	pos := &u.lists[u.mode].Position
	from := u.current
	if from < pos.First || from >= pos.First+max(pos.Count, 1) {
		from = pos.First // scrolled elsewhere since the last jump
		if direction > 0 {
			from--
		}
	}
	const margin = 3
	for i := from + direction; i >= 0 && i < u.listLen(); i += direction {
		if !u.isChange(i) || i > 0 && u.isChange(i-1) {
			continue
		}
		u.current = i
		if i < pos.First+margin || i >= pos.First+pos.Count-margin {
			*pos = layout.Position{BeforeEnd: true, First: max(0, i-margin)}
		}
		return
	}
	u.status = "No more changes in that direction."
}

// review draws the list of files next to their contents.
func (u *UI) review(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	side := 0
	if u.showList.Value {
		side = gtx.Dp(sidebarWidth)
		sgtx := gtx
		sgtx.Constraints = layout.Exact(image.Pt(side, size.Y))
		u.sidebar(sgtx)
		fill(gtx, colLine, image.Rect(side, 0, side+gtx.Dp(1), size.Y))
		side += gtx.Dp(1)
	}
	defer clip.Rect{Min: image.Pt(side, 0), Max: size}.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(side, 0)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(max(0, size.X-side), size.Y))
	switch u.mode {
	case modeEdit:
		u.editStack(gtx)
	case modeMerge:
		u.mergeView(gtx)
	default:
		if u.allKeys() {
			u.allKeysView(gtx)
		} else {
			u.resultStack(gtx)
		}
	}
	return layout.Dimensions{Size: size}
}

func (u *UI) sidebar(gtx layout.Context) layout.Dimensions {
	fill(gtx, colPanel, image.Rectangle{Max: gtx.Constraints.Max})
	var total comparedomain.Stats
	changed := 0
	for _, c := range u.comparisons {
		s := c.stats()
		total.Added += s.Added
		total.Removed += s.Removed
		if s != (comparedomain.Stats{}) {
			changed++
		}
	}
	title := fmt.Sprintf("%d of %d files changed", changed, len(u.comparisons))
	fold := "Fold all"
	if u.openCount() == 0 {
		fold = "Unfold all"
	}
	return layout.Inset{Top: 8, Left: 10, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(
			gtx,
			layout.Rigid(u.label(title, colText)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 2, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.counts(gtx, total)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(
					gtx,
					layout.Rigid(u.button(&u.add, "Add file", false)),
					layout.Rigid(u.button(&u.foldAll, fold, false)),
				)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				list := material.List(u.theme, &u.sidebarList)
				list.Indicator.Color = colMuted
				return list.Layout(gtx, len(u.comparisons), func(gtx layout.Context, i int) layout.Dimensions {
					return u.sidebarEntry(gtx, u.comparisons[i])
				})
			}),
		)
	})
}

func (u *UI) sidebarEntry(gtx layout.Context, c *comparison) layout.Dimensions {
	return material.Clickable(gtx, &c.open, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 5, Bottom: 5, Left: 4, Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			name := material.Label(u.theme, 13, c.title())
			name.MaxLines = 1
			state := func(gtx layout.Context) layout.Dimensions { return u.counts(gtx, c.stats()) }
			if c.hasProblem() {
				state = u.label("invalid", colBad)
			}
			return layout.Flex{}.Layout(gtx, layout.Flexed(1, name.Layout), layout.Rigid(state))
		})
	})
}

// counts draws "+3 -2", or that nothing changed.
func (u *UI) counts(gtx layout.Context, s comparedomain.Stats) layout.Dimensions {
	if s == (comparedomain.Stats{}) {
		return u.label("no changes", colMuted)(gtx)
	}
	return layout.Flex{}.Layout(
		gtx,
		layout.Rigid(u.label(fmt.Sprintf("+%d ", s.Added), colGood)),
		layout.Rigid(u.label(fmt.Sprintf("-%d", s.Removed), colBad)),
	)
}

// strip is the title line of a comparison.
func (u *UI) strip(gtx layout.Context, c *comparison) layout.Dimensions {
	return bar(gtx, colStrip, func(gtx layout.Context) layout.Dimensions {
		fold := "Fold"
		if c.folded {
			fold = "Unfold"
		}
		name := material.Editor(u.theme, &c.name, "File name")
		name.Font.Weight = font.Bold
		name.SelectionColor = colSelection
		items := []layout.FlexChild{
			layout.Rigid(u.button(&c.fold, fold, false)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 4, Bottom: 6}.Layout(gtx, name.Layout)
			}),
		}
		for _, f := range c.files {
			items = append(items, layout.Rigid(u.button(&f.tab, f.title(), f.shown || f == c.base)))
		}
		items = append(items, layout.Rigid(layout.Spacer{Width: 10}.Layout),
			layout.Rigid(u.button(&c.addVersion, "Add version", false)))
		if len(u.comparisons) > 1 {
			items = append(items, layout.Rigid(u.button(&c.remove, "Remove file", u.removing == any(c))))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, items...)
	})
}

// sectionHeader is the title line plus the headers of all columns.
func (u *UI) sectionHeader(gtx layout.Context, c *comparison) layout.Dimensions {
	items := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.strip(gtx, c) }),
	}
	if !c.folded {
		items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			cols := c.columns()
			return columnsOf(gtx, len(cols), func(gtx layout.Context, i int) layout.Dimensions {
				return u.header(gtx, cols[i])
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
}

// resultStack shows the results of all comparisons in one scrollable list. The header
// of the comparison at the top stays pinned above it.
func (u *UI) resultStack(gtx layout.Context) layout.Dimensions {
	list := &u.lists[u.mode]
	pinned, row := u.locate(list.Position.First)
	if row < 0 && pinned > 0 {
		pinned-- // its own header is still on screen
	}
	style := material.List(u.theme, list)
	style.Indicator.Color = colMuted
	style.AnchorStrategy = material.Occupy
	return layout.Flex{Axis: layout.Vertical}.Layout(
		gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			// The list gives this much of its width to the scrollbar.
			gtx.Constraints.Max.X -= gtx.Dp(style.Width())
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.sectionHeader(gtx, u.comparisons[pinned])
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return style.Layout(gtx, u.listLen(), func(gtx layout.Context, i int) layout.Dimensions {
				return u.resultItem(gtx, i, pinned)
			})
		}),
	)
}

func (u *UI) resultItem(gtx layout.Context, i, pinned int) layout.Dimensions {
	at, row := u.locate(i)
	c := u.comparisons[at]
	switch {
	case row < 0 && at == pinned:
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
	case row < 0:
		return layout.Inset{Top: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.sectionHeader(gtx, c)
		})
	case row >= c.rowCount(u.mode):
		return layout.UniformInset(16).Layout(gtx, u.label(c.message(u.mode), colMuted))
	}
	var dims layout.Dimensions
	switch u.mode {
	case modeSide:
		dims = u.sideRow(gtx, c, row)
	case modeUnified:
		dims = u.unifiedRow(gtx, c, row)
	default:
		dims = u.keyRow(gtx, c, row)
	}
	u.markCurrent(gtx, i, dims)
	return dims
}

// markCurrent marks the change that was jumped to last.
func (u *UI) markCurrent(gtx layout.Context, i int, dims layout.Dimensions) {
	if i == u.current {
		fill(gtx, colCurrent, image.Rect(0, 0, gtx.Dp(4), dims.Size.Y))
	}
}

// editStack shows the editors of all comparisons underneath each other.
func (u *UI) editStack(gtx layout.Context) layout.Dimensions {
	n := len(u.comparisons)
	if n == 1 {
		return u.editSection(gtx, u.comparisons[0])
	}
	// Files without a chosen height share what the others leave.
	free, sharing := gtx.Constraints.Max.Y, 0
	for _, c := range u.comparisons {
		switch {
		case c.folded:
			free -= gtx.Dp(foldedHeight)
		case c.height > 0:
			free -= gtx.Dp(c.height)
		default:
			sharing++
		}
	}
	shared := max(free/max(sharing, 1), gtx.Dp(minEditHeight))
	style := material.List(u.theme, &u.lists[modeEdit])
	style.Indicator.Color = colMuted
	style.AnchorStrategy = material.Occupy
	return style.Layout(gtx, n, func(gtx layout.Context, i int) layout.Dimensions {
		c := u.comparisons[i]
		height := shared
		if c.height > 0 {
			height = gtx.Dp(c.height)
		}
		height = c.updateHeight(gtx, height)
		gtx.Constraints.Max.Y = height
		if c.folded {
			gtx.Constraints.Min.Y = 0
			return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.sectionHeader(gtx, c)
			})
		}
		handle := gtx.Dp(handleHeight)
		gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, height-handle))
		u.editSection(gtx, c)
		defer op.Offset(image.Pt(0, height-handle)).Push(gtx.Ops).Pop()
		c.drawHandle(gtx, image.Pt(gtx.Constraints.Max.X, handle))
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
	})
}

// updateHeight applies dragging of the handle below a file to its current height.
func (c *comparison) updateHeight(gtx layout.Context, height int) int {
	moved := false
	var to float32
	for {
		e, ok := c.resize.Update(gtx.Metric, gtx.Source, gesture.Vertical)
		if !ok {
			break
		}
		switch e.Kind {
		case pointer.Press:
			c.resizeFrom = e.Position.Y
		case pointer.Drag:
			// Positions are relative to the handle, which moves along once per frame.
			// Of several events in a frame only the last one counts.
			moved, to = true, e.Position.Y
		}
	}
	if !moved {
		return height
	}
	height = max(height+int(to-c.resizeFrom), gtx.Dp(smallestHeight))
	c.height = gtx.Metric.PxToDp(height)
	return height
}

func (c *comparison) drawHandle(gtx layout.Context, size image.Point) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	fill(gtx, colStrip, image.Rectangle{Max: size})
	middle, half := size.Div(2), image.Pt(gtx.Dp(22), max(1, gtx.Dp(1)))
	fill(gtx, colMuted, image.Rectangle{Min: middle.Sub(half), Max: middle.Add(half)})
	semantic.LabelOp("Drag to change the height").Add(gtx.Ops)
	pointer.CursorRowResize.Add(gtx.Ops)
	c.resize.Add(gtx.Ops)
}

func (u *UI) editSection(gtx layout.Context, c *comparison) layout.Dimensions {
	items := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.sectionHeader(gtx, c) }),
	}
	if !c.folded {
		items = append(items, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			cols, height := c.columns(), gtx.Constraints.Max.Y
			return columnsOf(gtx, len(cols), func(gtx layout.Context, i int) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, height))
				return u.editor(gtx, cols[i])
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
}

var (
	colStrip   color.NRGBA = rgb(0x262b35)
	colCurrent             = rgb(0x7aa7ff)
)
