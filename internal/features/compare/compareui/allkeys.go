package compareui

import (
	"fmt"
	"slices"

	"gioui.org/layout"
	"gioui.org/widget/material"

	"github.com/saucon/YamCheck/internal/features/compare/comparedomain"
)

// allKeys reports whether the key view shows all files as one list.
func (u *UI) allKeys() bool { return u.mode == modeKeys && u.oneList.Value }

// recomputeAllKeys combines the keys of all files. The same versions take part as in
// the merge check.
func (u *UI) recomputeAllKeys() {
	var before, after [][]comparedomain.Entry
	for _, c := range u.comparisons {
		b, a := c.mergeVersions()
		before, after = append(before, b.entries), append(after, a.entries)
	}
	u.combined = comparedomain.CombineKeys(before, after)
	moved := 0
	rows := make([]comparedomain.KeyRow, len(u.combined))
	for i, k := range u.combined {
		rows[i] = k.KeyRow
		if k.Moved() {
			moved++
		}
	}
	u.combinedSum = fmt.Sprintf("%s, %d moved", keyCounts(comparedomain.CountKeys(rows, 1)), moved)
	if u.onlyChanges.Value {
		u.combined = slices.DeleteFunc(u.combined, func(k comparedomain.CombinedKey) bool { return !k.Changed() })
	}
}

// allKeysMessage explains why there is no list, or returns "".
func (u *UI) allKeysMessage() string {
	for _, c := range u.comparisons {
		b, a := c.mergeVersions()
		for _, f := range []*file{b, a} {
			if f.problem != "" {
				return "Fix the YAML of " + u.fullTitle(f) + " to list all keys"
			}
		}
	}
	if len(u.combined) > 0 {
		return ""
	}
	if u.onlyChanges.Value {
		return "No differences"
	}
	return "Nothing here yet. Paste the texts in the Edit view."
}

// firstKeyOf returns the first list position that shows a key of the given file.
func (u *UI) firstKeyOf(c *comparison) int {
	at := slices.Index(u.comparisons, c)
	return max(0, slices.IndexFunc(u.combined, func(k comparedomain.CombinedKey) bool {
		return k.Files[0] == at || k.Files[1] == at
	}))
}

func (u *UI) allKeysView(gtx layout.Context) layout.Dimensions {
	style := material.List(u.theme, &u.lists[modeKeys])
	style.Indicator.Color = colMuted
	style.AnchorStrategy = material.Occupy
	message := u.allKeysMessage()
	return layout.Flex{Axis: layout.Vertical}.Layout(
		gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X -= gtx.Dp(style.Width())
			titles := []string{fmt.Sprintf("Old, %d files", len(u.comparisons)), fmt.Sprintf("New, %d files", len(u.comparisons)) + "     " + u.combinedSum}
			return columnsOf(gtx, 2, func(gtx layout.Context, i int) layout.Dimensions {
				return bar(gtx, colStrip, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: 8, Top: 2}.Layout(gtx, u.label(titles[i], colText))
				})
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if message != "" {
				return layout.Center.Layout(gtx, u.label(message, colMuted))
			}
			return style.Layout(gtx, len(u.combined), func(gtx layout.Context, i int) layout.Dimensions {
				return u.combinedRow(gtx, i)
			})
		}),
	)
}

func (u *UI) combinedRow(gtx layout.Context, i int) layout.Dimensions {
	k := u.combined[i]
	where := ""
	switch {
	case k.Moved():
		where = "moved from " + u.comparisons[k.Files[0]].title() + " to " + u.comparisons[k.Files[1]].title()
	default:
		where = u.comparisons[max(k.Files[0], k.Files[1])].title()
	}
	color := colMuted
	if k.Moved() {
		color = colWarn
	}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(
		gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.keyTitle(gtx, k.KeyRow, nil, where, color, u.found(nil, i, 0, k.Path))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.keyCells(gtx, nil, i, k.Cells) }),
	)
	u.markCurrent(gtx, i, dims)
	return dims
}
