package compareui

import (
	"strings"
	"unicode"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/saucon/YamCheck/internal/features/compare/comparevim"
)

// toggleVim turns Vim keys on or off for all files.
func (u *UI) toggleVim() {
	for _, f := range u.allFiles() {
		f.vim = comparevim.New(&u.register)
		f.text.ReadOnly = u.vimKeys.Value
		u.syncVim(f)
	}
	u.status = "Vim keys off."
	if u.vimKeys.Value {
		u.status = "Vim keys on. y, d and p stay inside this app; use Cmd+C to copy for other apps."
	}
}

func (u *UI) syncVim(f *file) {
	caret, other := f.text.Selection()
	f.vim.Sync(f.text.Text(), caret, other)
}

// updateVim interprets keys as Vim commands. Outside insert mode the editor widget is
// read-only and every text event is swallowed here, so commands never end up as text.
func (u *UI) updateVim(gtx layout.Context, f *file) {
	ed := &f.text
	u.vimHistory(gtx, f)
	if f.vim.Mode() == comparevim.Insert {
		if !pressed(gtx, key.Filter{Focus: ed, Name: key.NameEscape}) {
			return
		}
		u.drainEditor(gtx, ed) // text typed before Escape
		u.syncVim(f)
		f.vim.Press(comparevim.Key{Rune: comparevim.Esc})
		u.applyVim(f)
	}
	filters := []event.Filter{
		key.FocusFilter{Target: ed},
		key.Filter{Focus: ed, Optional: key.ModShift | key.ModCtrl},
	}
	for name := range vimKeyNames {
		// Special keys are only delivered to filters that name them.
		filters = append(filters, key.Filter{Focus: ed, Name: name, Optional: key.ModShift | key.ModCtrl})
	}
	synced := false
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		if !synced {
			u.syncVim(f)
			synced = true
		}
		inserting := f.vim.Mode() == comparevim.Insert
		switch ev := ev.(type) {
		case key.EditEvent:
			// Typed in the same frame as the command that started insert mode.
			if inserting {
				f.vim.Type(ev.Text)
				u.applyVim(f)
			}
		case key.Event:
			if k, ok := vimKey(ev); ok && (!inserting || k.Rune == comparevim.Esc) {
				f.vim.Press(k)
				u.applyVim(f)
			}
		}
	}
	if f.vim.Mode() == comparevim.Insert {
		// Swallowed events leave the input method with an outdated caret. A new focus
		// makes the editor report its state again, but only a frame later. The caret is
		// needed at once, or the next character lands at the start of the text.
		caret, other := ed.Selection()
		gtx.Execute(key.FocusCmd{})
		gtx.Execute(key.FocusCmd{Tag: ed})
		gtx.Execute(key.SelectionCmd{Tag: ed, Range: key.Range{Start: caret, End: other}})
	}
}

// vimHistory maps Cmd+Z to the Vim history, which covers all kinds of edits.
func (u *UI) vimHistory(gtx layout.Context, f *file) {
	filter := key.Filter{Focus: &f.text, Name: "Z", Required: key.ModShortcut, Optional: key.ModShift}
	for {
		ev, ok := gtx.Event(filter)
		if !ok {
			return
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		u.syncVim(f)
		if ke.Modifiers.Contain(key.ModShift) {
			f.vim.Redo()
		} else {
			f.vim.Undo()
		}
		u.applyVim(f)
	}
}

func pressed(gtx layout.Context, filter key.Filter) bool {
	for {
		ev, ok := gtx.Event(filter)
		if !ok {
			return false
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			return true
		}
	}
}

// applyVim transfers the Vim state to the editor, replacing only what changed.
func (u *UI) applyVim(f *file) {
	before, after := []rune(f.text.Text()), []rune(f.vim.Text())
	start, endA, endB := 0, len(before), len(after)
	for start < endA && start < endB && before[start] == after[start] {
		start++
	}
	for endA > start && endB > start && before[endA-1] == after[endB-1] {
		endA--
		endB--
	}
	if start < endA || start < endB {
		f.text.SetCaret(start, endA)
		f.text.Insert(string(after[start:endB]))
		u.stale = true
	}
	f.text.SetCaret(f.vim.Selection())
	f.text.ReadOnly = f.vim.Mode() != comparevim.Insert
}

// checkpoint makes the current text an undo step before a change outside Vim.
func (u *UI) checkpoint(ed *widget.Editor) {
	for _, f := range u.allFiles() {
		if &f.text == ed && u.vimKeys.Value {
			u.syncVim(f)
			f.vim.Checkpoint()
		}
	}
}

var vimKeyNames = map[key.Name]comparevim.Key{
	key.NameEscape:         {Rune: comparevim.Esc},
	key.NameLeftArrow:      {Rune: 'h'},
	key.NameDownArrow:      {Rune: 'j'},
	key.NameUpArrow:        {Rune: 'k'},
	key.NameRightArrow:     {Rune: 'l'},
	key.NameHome:           {Rune: '0'},
	key.NameEnd:            {Rune: '$'},
	key.NamePageDown:       {Rune: 'd', Ctrl: true},
	key.NamePageUp:         {Rune: 'u', Ctrl: true},
	key.NameReturn:         {Rune: 'j'},
	key.NameDeleteBackward: {Rune: 'h'},
	key.NameSpace:          {Rune: ' '},
}

// vimKey translates a key press. Key names are upper case; Shift tells them apart.
func vimKey(e key.Event) (comparevim.Key, bool) {
	if e.State != key.Press {
		return comparevim.Key{}, false
	}
	if k, ok := vimKeyNames[e.Name]; ok {
		return k, true
	}
	r := []rune(string(e.Name))
	if len(r) != 1 {
		return comparevim.Key{}, false
	}
	k := comparevim.Key{Rune: r[0], Ctrl: e.Modifiers.Contain(key.ModCtrl)}
	if !e.Modifiers.Contain(key.ModShift) {
		k.Rune = unicode.ToLower(k.Rune)
	}
	return k, true
}

// vimState is the mode shown in the column header.
func (u *UI) vimState(f *file) string {
	if !u.vimKeys.Value || u.mode != modeEdit {
		return ""
	}
	return strings.ToUpper(f.vim.Mode().String()) + "   "
}
