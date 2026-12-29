package compareui

import (
	"errors"
	"fmt"

	"github.com/saucon/YamCheck/internal/features/compare/comparedomain"
)

// joined remembers that the old text of a file went into the new text of another one.
// Its own empty new text then means that it is gone, not that it was not filled in yet.
type joined struct {
	into   *file
	before string // what the target held; undoing the merge brings it back
}

func (j joined) active() bool { return j.into != nil && j.into.content != j.before }

// oldFiles returns the files that have an old text.
func (u *UI) oldFiles() []*comparison {
	var out []*comparison
	for _, c := range u.comparisons {
		if c.base.content != "" {
			out = append(out, c)
		}
	}
	return out
}

// newVersion returns the version that counts as the new text and puts it on screen.
func (u *UI) newVersion(c *comparison) *file {
	if cols := c.columns(); len(cols) > 1 {
		return cols[len(cols)-1]
	}
	for _, f := range c.files {
		if f != c.base {
			f.shown = true
			return f
		}
	}
	f := u.addVersion(c)
	f.name.SetText("New")
	return f
}

// joinOldFiles merges the old texts of all files into the new text of the first one.
func (u *UI) joinOldFiles() {
	sources := u.oldFiles()
	if len(sources) < 2 {
		return
	}
	var texts []string
	for _, c := range sources {
		if c.base.problem != "" {
			u.status = "Not merged. " + u.fullTitle(c.base) + ": " + u.explain(c.base.problem) + "."
			return
		}
		texts = append(texts, c.base.content)
	}
	out, err := comparedomain.JoinTexts(texts)
	var conflict *comparedomain.ConflictError
	switch {
	case errors.As(err, &conflict) && u.hideValues.Value:
		u.status = fmt.Sprintf("Not merged: %d keys are defined differently in several files. Cmd+L shows which.", len(conflict.Paths))
		return
	case errors.As(err, &conflict):
		u.status = "Not merged, " + conflict.Error() + "."
		return
	case err != nil:
		u.status = "Not merged: " + u.explain(err.Error()) + "."
		return
	case len(out) > maxFileBytes:
		u.status = fmt.Sprintf("Not merged: too large (limit %d KiB per file).", maxFileBytes>>10)
		return
	}
	target := u.newVersion(sources[0])
	before := target.text.Text()
	for _, c := range sources[1:] {
		if c.joined.into != target || !c.joined.active() {
			c.joined = joined{into: target, before: before}
		}
	}
	u.replaceText(target, out)
	target.owner.folded = false
	u.recompute()
	u.scrollTo(target.owner)
	u.status = fmt.Sprintf("Merged %d old files into %s. Cmd+Z in the editor reverts it.", len(sources), u.fullTitle(target))
}

// forgetRemoved drops references to merge results that no longer exist.
func (u *UI) forgetRemoved() {
	exists := map[*file]bool{}
	for _, f := range u.allFiles() {
		exists[f] = true
	}
	for _, c := range u.comparisons {
		if !exists[c.joined.into] {
			c.joined = joined{}
		}
	}
}
