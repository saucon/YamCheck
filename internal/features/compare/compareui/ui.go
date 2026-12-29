// Package compareui is the window content: editing, comparing and sorting several
// YAML texts. Everything lives in memory; the package has no file or network code.
package compareui

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/saucon/YamCheck/internal/features/compare/comparedomain"
	"github.com/saucon/YamCheck/internal/features/compare/comparevim"
)

const (
	// secretLimit is the payload limit of a Google Secret Manager version.
	secretLimit  = 64 << 10
	maxFileBytes = 256 << 10
	// closeWindow is how long a refused close request stays open for confirmation.
	closeWindow = 5 * time.Second
	hunkContext = 3
)

// Clipboard gives access to the system clipboard. What Write puts there can be pasted
// once: Taken and Expired count the copies that were read by another program and those
// that nobody read in time.
type Clipboard interface {
	Taken() int
	Expired() int
	Read() string
	Write(text string)
	Clear()
}

// Protection reports the state of the running app and the operating system safeguards.
type Protection interface {
	AppVersion() string
	OpenReleasePage()
	Blocked() int
	NetworkBlocked() bool
}

type viewMode int

const (
	modeEdit viewMode = iota
	modeSide
	modeUnified
	modeKeys
	modeMerge
	modeBase64 // a separate tool, not a view of the files
	modeCount
)

var modeNames = [modeCount]string{"Edit", "Side by side", "Git diff", "Keys", "Merge check", "Base64 tool"}

// file is one YAML text with its editor and everything derived from the content.
type file struct {
	owner      *comparison
	name, text widget.Editor
	vim        *comparevim.Vim
	shown      bool

	content   string
	lines     []string
	lineStart []int // rune offset of every line, plus the end of the text
	entries   []comparedomain.Entry
	problem   string
	keyEnds   []int                   // per line, what may be shown while hidden
	tokens    [][]comparedomain.Token // per line, for coloring
	comments  []int                   // rune offset of the comment per line, nil if none
	marks     []lineMark              // per line, relative to the base
	stats     comparedomain.Stats
	keyStats  comparedomain.KeyStats

	tab, setBase, paste, copy, sort, remove widget.Clickable
}

// lineMark tells how a line in the editor differs from the base.
type lineMark struct {
	kind  comparedomain.Kind
	spans []comparedomain.Span
}

func (f *file) title() string { return titleOf(&f.name) }

// unifiedItem is a line of the git-style view, or a file heading if title is set.
type unifiedItem struct {
	title  string
	target *file
	line   comparedomain.UnifiedLine
}

// UI is the application window content.
type UI struct {
	theme      *material.Theme
	clip       Clipboard
	protection Protection
	offline    bool
	version    string
	now        func() time.Time

	base64      base64Tool
	find        findBar
	generation  int // counts recomputations
	comparisons []*comparison
	merge       comparedomain.Merge
	mergeItems  []*mergeItem
	combined    []comparedomain.CombinedKey // the key view as one list
	oneList     widget.Bool
	combinedSum string // what changed, for the title
	created     int    // comparisons created so far, for default names
	mode        viewMode
	fileMode    viewMode // the view to return to from the Base64 tool
	focused     bool
	stale       bool
	status      string
	taken       int // clipboard events already reported
	expired     int
	removing    any // version or comparison whose removal waits for confirmation
	current     int // list index of the change last jumped to, -1 if none
	onlyChanges widget.Bool
	noComments  widget.Bool
	vimKeys     widget.Bool
	register    comparevim.Register // shared by all files
	codeSize    unit.Sp
	autoHide    widget.Bool
	hideValues  widget.Bool
	lists       [modeCount]widget.List
	sidebarList widget.List
	showList    widget.Bool
	foldAll     widget.Clickable
	joinOld     widget.Clickable
	checkUpdate widget.Clickable

	modeButtons                [modeCount]widget.Clickable
	smaller, larger            widget.Clickable
	add, sortAll               widget.Clickable
	previousChange, nextChange widget.Clickable

	// Shared with the main thread, which asks before closing.
	hasContent atomic.Bool
	closeAsked atomic.Int64
}

// NewUI returns a window with two empty files, the first being the base.
func NewUI(clip Clipboard, protection Protection) *UI {
	u := &UI{
		theme: newTheme(), clip: clip, protection: protection,
		offline: protection.NetworkBlocked(), now: time.Now, codeSize: defaultCodeSize,
	}
	u.version = "YamCheck, development build"
	if v := protection.AppVersion(); v != "" {
		u.version = "YamCheck " + v
	}
	// Protection is opt-out: every start begins with both on.
	u.autoHide.Value, u.hideValues.Value = true, true
	u.resetLists()
	u.base64.init()
	u.find.init()
	u.showList.Value = true
	u.addComparison()
	return u
}

func (u *UI) resetLists() {
	for i := range u.lists {
		u.lists[i] = widget.List{List: layout.List{Axis: layout.Vertical}}
	}
	u.sidebarList = widget.List{List: layout.List{Axis: layout.Vertical}}
}

// SetFocused tells the UI whether its window has keyboard focus.
func (u *UI) SetFocused(focused bool) { u.focused = focused }

// AllowClose reports whether closing is fine. With content present it refuses once
// and accepts a second request shortly after. It is safe for concurrent use.
func (u *UI) AllowClose() bool {
	if !u.hasContent.Load() {
		return true
	}
	now := u.now().UnixNano()
	return time.Duration(now-u.closeAsked.Swap(now)) < closeWindow
}

func (u *UI) closePending() bool {
	return time.Duration(u.now().UnixNano()-u.closeAsked.Load()) < closeWindow
}

// replaceText swaps the whole content as one step that Cmd+Z reverts.
func (u *UI) replaceText(f *file, text string) {
	u.checkpoint(&f.text)
	f.text.SetCaret(0, f.text.Len())
	f.text.Insert(text)
	f.text.SetCaret(0, 0)
	u.stale = true
}

// takeClipboard reads the clipboard for insertion and then clears it, so the secret is
// not left behind for other processes. Windows line breaks are converted unless the
// exact bytes matter.
func (u *UI) takeClipboard(room int, exact bool) (string, bool) {
	text := u.clip.Read()
	if strings.ContainsRune(text, 0) {
		u.status = "Not pasted: the clipboard holds binary data."
		return "", false
	}
	if !exact {
		text = strings.ReplaceAll(text, "\r\n", "\n")
	}
	switch {
	case text == "":
		u.status = "Clipboard has no text."
		return "", false
	case len(text) > room:
		u.status = fmt.Sprintf("Not pasted: too large (limit %d KiB per file).", maxFileBytes>>10)
		return "", false
	case !utf8.ValidString(text):
		u.status = "Not pasted: the clipboard text is not valid UTF-8."
		return "", false
	}
	u.clip.Clear()
	u.status = "Pasted. Clipboard cleared."
	return text, true
}

func (u *UI) copyText(text string) {
	u.clip.Write(text)
	u.status = "Copied for one paste within 30 seconds."
}

// updateClipboard reports what became of a copy.
func (u *UI) updateClipboard() {
	if n := u.clip.Taken(); n != u.taken {
		u.taken = n
		u.status = "Pasted once, clipboard cleared. If your paste was empty, another program read it: change that secret."
	}
	if n := u.clip.Expired(); n != u.expired {
		u.expired = n
		u.status = "Not pasted within 30 seconds, clipboard cleared. Copy again."
	}
}

// explain drops details from a message while values are hidden: parser messages can
// quote the text.
func (u *UI) explain(problem string) string {
	if u.hideValues.Value {
		return "problem in the YAML"
	}
	return problem
}

func (u *UI) sortFiles(files ...*file) {
	sorted, failed := 0, ""
	for _, f := range files {
		out, err := comparedomain.SortKeys(f.text.Text())
		if err != nil {
			failed += " " + u.fullTitle(f) + ": " + u.explain(err.Error()) + "."
			continue
		}
		if out != f.text.Text() {
			u.replaceText(f, out)
			sorted++
		}
	}
	u.status = "Already in order." + failed
	if sorted > 0 {
		u.status = "Sorted A-Z. Cmd+Z in the editor reverts it." + failed
	} else if failed != "" {
		u.status = "Not sorted." + failed
	}
}

// update handles all input that arrived since the last frame.
func (u *UI) update(gtx layout.Context) {
	u.updateClipboard()
	u.updateShortcuts(gtx)
	for m := range u.modeButtons {
		if u.modeButtons[m].Clicked(gtx) {
			if viewMode(m) == modeBase64 && u.mode == modeBase64 {
				u.setMode(u.fileMode)
			} else {
				u.setMode(viewMode(m))
			}
		}
	}
	if u.add.Clicked(gtx) {
		c := u.addComparison()
		u.status = "Added " + c.title() + " below."
		u.recompute()
		u.scrollTo(c)
	}
	u.showList.Update(gtx)
	if u.checkUpdate.Clicked(gtx) {
		u.protection.OpenReleasePage()
		u.status = "Compare with the latest version in your browser. This is " + u.version + "."
	}
	if u.foldAll.Clicked(gtx) {
		u.toggleFoldAll()
	}
	if u.sortAll.Clicked(gtx) {
		u.sortFiles(u.allFiles()...)
	}
	for _, c := range slices.Clone(u.comparisons) {
		u.updateComparison(gtx, c)
	}
	u.updateBase64(gtx)
	u.updateMerge(gtx)
	if u.onlyChanges.Update(gtx) {
		u.stale = true
	}
	if u.oneList.Update(gtx) {
		u.lists[modeKeys].Position = layout.Position{}
		u.current = -1
	}
	if u.vimKeys.Update(gtx) {
		u.toggleVim()
	}
	if u.noComments.Update(gtx) {
		u.stale = true
	}
	if u.smaller.Clicked(gtx) {
		u.resizeCode(u.codeSize - 1)
	}
	if u.larger.Clicked(gtx) {
		u.resizeCode(u.codeSize + 1)
	}
	u.autoHide.Update(gtx)
	u.updateHideValues(gtx)
	if u.stale {
		u.recompute()
	}
	if u.joinOld.Clicked(gtx) {
		u.joinOldFiles()
	}
	u.updateFind(gtx)
	if u.previousChange.Clicked(gtx) {
		u.jump(-1)
	}
	if u.nextChange.Clicked(gtx) {
		u.jump(1)
	}
}

func (u *UI) setMode(m viewMode) {
	if m != modeBase64 {
		u.fileMode = m
	}
	u.mode, u.current = m, -1
}

func (u *UI) resizeCode(size unit.Sp) {
	u.codeSize = min(max(size, minCodeSize), maxCodeSize)
}

// hiddenRune stands for every character in the editor while values are hidden.
const hiddenRune = '•'

// updateHideValues switches secrets to placeholders before anything is drawn. Unlike
// excluding the window from capture, this does not depend on the capturing program.
func (u *UI) updateHideValues(gtx layout.Context) {
	toggled := u.hideValues.Update(gtx)
	if pressed(gtx, key.Filter{Name: "L", Required: key.ModShortcut}) {
		u.hideValues.Value = !u.hideValues.Value
		toggled = true
	}
	if toggled {
		u.status = "" // an earlier message may quote the text
		if u.hideValues.Value {
			u.find.query.SetText("") // and a query can be a value
		}
	}
	mask := rune(0)
	if u.hideValues.Value {
		mask = hiddenRune
	}
	for _, f := range u.allFiles() {
		f.text.Mask = mask
	}
	u.base64.plain.Mask, u.base64.encoded.Mask = mask, mask
}

// display returns what may be shown of a line of f.
func (u *UI) display(f *file, number int, text string) string {
	if !u.hideValues.Value || number == 0 {
		return text
	}
	return comparedomain.HideValue(text, f.keyEnds[number-1])
}

func (u *UI) updateZoom(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: "+", Required: key.ModShortcut, Optional: key.ModShift},
			key.Filter{Name: "=", Required: key.ModShortcut, Optional: key.ModShift},
			key.Filter{Name: "-", Required: key.ModShortcut},
			key.Filter{Name: "0", Required: key.ModShortcut},
		)
		if !ok {
			return
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		switch ke.Name {
		case "-":
			u.resizeCode(u.codeSize - 1)
		case "0":
			u.resizeCode(defaultCodeSize)
		default:
			u.resizeCode(u.codeSize + 1)
		}
	}
}

func (u *UI) updateShortcuts(gtx layout.Context) {
	u.updateZoom(gtx)
	u.find.asked = pressed(gtx, key.Filter{Name: "F", Required: key.ModShortcut}) // before Vim takes it
	for m := range modeCount {
		name := key.Name(rune('1' + m))
		for {
			ev, ok := gtx.Event(key.Filter{Name: name, Required: key.ModShortcut})
			if !ok {
				break
			}
			if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
				u.setMode(m)
			}
		}
	}
}

func (u *UI) updateFile(gtx layout.Context, f *file) {
	if f.tab.Clicked(gtx) && f != f.owner.base {
		f.shown = !f.shown
		u.stale = true
	}
	if f.setBase.Clicked(gtx) {
		f.owner.base, f.shown, u.stale = f, true, true
	}
	if f.paste.Clicked(gtx) {
		if text, ok := u.takeClipboard(maxFileBytes, false); ok {
			u.replaceText(f, text)
		}
	}
	if f.copy.Clicked(gtx) {
		u.copyText(f.text.Text())
	}
	if f.sort.Clicked(gtx) {
		u.sortFiles(f)
	}
	if f.remove.Clicked(gtx) {
		u.removeVersion(f)
	}
	u.updateClipboardKeys(gtx, &f.name)
	u.drainEditor(gtx, &f.name)
	u.updateClipboardKeys(gtx, &f.text)
	if u.vimKeys.Value {
		u.updateVim(gtx, f)
	}
	u.drainEditor(gtx, &f.text)
}

// updateClipboardKeys takes the clipboard shortcuts away from the editor widget, whose own
// implementation writes plain, permanent clipboard content.
func (u *UI) updateClipboardKeys(gtx layout.Context, ed *widget.Editor) {
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: ed, Name: "C", Required: key.ModShortcut},
			key.Filter{Focus: ed, Name: "X", Required: key.ModShortcut},
			key.Filter{Focus: ed, Name: "V", Required: key.ModShortcut},
		)
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			u.clipboardKey(ed, ke.Name)
		}
	}
}

// drainEditor lets the editor widget handle its remaining input.
func (u *UI) drainEditor(gtx layout.Context, ed *widget.Editor) {
	for {
		ev, ok := ed.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.ChangeEvent); ok {
			u.stale = true
		}
	}
}

func (u *UI) clipboardKey(ed *widget.Editor, name key.Name) {
	if ed == &u.base64.encoded {
		if name == "V" {
			return // a result, not an input
		}
		name = "C"
	}
	if name == "V" && ed == &u.find.query && u.hideValues.Value {
		u.status = "Not pasted: the search shows its text. Show the values first."
		return
	}
	if name == "V" && ed.SingleLine {
		// Names are always visible and short. Taking a secret here would show a part of
		// it and lose the rest.
		if s := u.clip.Read(); strings.ContainsAny(s, "\r\n\x00") || utf8.RuneCountInString(s) > ed.MaxLen-ed.Len()+len([]rune(ed.SelectedText())) {
			u.status = "Not pasted: this is a name. Click into the text below it first."
			if ed == &u.find.query {
				u.status = fmt.Sprintf("Not pasted: the search takes one line of up to %d characters.", maxQueryRunes)
			}
			return
		}
	}
	if name == "V" {
		room := maxFileBytes - len(ed.Text()) + len(ed.SelectedText())
		if text, ok := u.takeClipboard(room, ed == &u.base64.plain); ok {
			u.checkpoint(ed)
			ed.Insert(text)
			u.stale = true
		}
		return
	}
	selected := ed.SelectedText()
	if selected == "" {
		return
	}
	u.copyText(selected)
	if name == "X" {
		u.checkpoint(ed)
		ed.Delete(1)
		u.stale = true
	}
}

// recompute derives all comparison data from the current texts.
func (u *UI) recompute() {
	u.stale = false
	u.generation++
	u.forgetRemoved()
	u.base64.refresh()
	hasContent := u.base64.source != ""
	for _, f := range u.allFiles() {
		f.refresh()
		hasContent = hasContent || f.content != ""
	}
	u.hasContent.Store(hasContent)

	for _, c := range u.comparisons {
		c.recompute(u.noComments.Value, u.onlyChanges.Value)
	}
	u.recomputeMerge()
	u.recomputeAllKeys()
	u.current = -1
}

// visibleText is the compared part of a file with its original line numbers.
type visibleText struct {
	lines   []string
	numbers []int
}

// align lines up texts against the first and restores the original line numbers.
func align(texts ...visibleText) []comparedomain.Row {
	targets := make([][]string, len(texts)-1)
	for i, t := range texts[1:] {
		targets[i] = t.lines
	}
	rows := comparedomain.Align(texts[0].lines, targets...)
	for _, r := range rows {
		for c := range r.Cells {
			if n := r.Cells[c].Line; n > 0 {
				r.Cells[c].Line = texts[c].numbers[n-1]
			}
		}
	}
	return rows
}

func (u *UI) hasComments() bool {
	return slices.ContainsFunc(u.allFiles(), func(f *file) bool { return f.comments != nil })
}

func heading(base, f *file) string {
	return fmt.Sprintf("%s  to  %s    +%d -%d", base.title(), f.title(), f.stats.Added, f.stats.Removed)
}

func pick(n int, keep func(int) bool) []int {
	var out []int
	for i := range n {
		if keep(i) {
			out = append(out, i)
		}
	}
	return out
}

func (f *file) refresh() {
	text := f.text.Text()
	if text == f.content && f.lineStart != nil {
		return
	}
	f.content = text
	f.lineStart = f.lineStart[:0]
	offset := 0
	f.lines = strings.Split(text, "\n")
	for _, l := range f.lines {
		f.lineStart = append(f.lineStart, offset)
		offset += utf8.RuneCountInString(l) + 1
	}
	f.lineStart = append(f.lineStart, offset)
	// Without analysis a text is still usable: no colors, no key view, fully hidden.
	f.entries, f.comments, f.problem = nil, nil, ""
	f.keyEnds = make([]int, len(f.lines))
	f.tokens = make([][]comparedomain.Token, len(f.lines))
	if !survives(func() { f.analyze(text) }) {
		f.problem = "this text cannot be analyzed"
	}
}

// analyze derives everything that needs to understand the text.
func (f *file) analyze(text string) {
	entries, err := analyzeText(text)
	if err != nil {
		f.problem = err.Error()
	}
	comments, ends, tokens := comparedomain.FindComments(text), comparedomain.KeyEnds(text), comparedomain.Highlight(text)
	f.entries, f.comments = entries, comments
	copy(f.keyEnds, ends)
	copy(f.tokens, tokens)
}

// analyzeText is replaced in tests.
var analyzeText = comparedomain.Flatten

// survives reports whether f returned normally. A defect in one view must not end the
// app, because the texts exist nowhere else. The panic value is dropped on purpose: it
// can contain parts of the text.
func survives(f func()) (ok bool) {
	defer func() { ok = recover() == nil }()
	f()
	return true
}
