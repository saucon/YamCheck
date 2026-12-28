package compareui

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"
	"unicode"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/saucon/YamCheck/internal/features/compare/comparedomain"
)

type fakeClipboard struct {
	text           string
	taken, expired int
}

func (c *fakeClipboard) Taken() int        { return c.taken }
func (c *fakeClipboard) Expired() int      { return c.expired }
func (c *fakeClipboard) Read() string      { return c.text }
func (c *fakeClipboard) Write(text string) { c.text = text }
func (c *fakeClipboard) Clear()            { c.text = "" }

type fakeProtection struct {
	blocked int
	offline bool
	version string
	opened  *int
}

func (p fakeProtection) OpenReleasePage()   { *p.opened++ }
func (p fakeProtection) AppVersion() string { return p.version }

func (p fakeProtection) Blocked() int         { return p.blocked }
func (p fakeProtection) NetworkBlocked() bool { return p.offline }

// window drives the UI through Gio's real event router, without a display.
type window struct {
	t      *testing.T
	ui     *UI
	clip   *fakeClipboard
	router input.Router
	ops    op.Ops
}

func open(t *testing.T, texts ...string) *window {
	t.Helper()
	w := &window{t: t, clip: &fakeClipboard{}}
	w.ui = NewUI(w.clip, fakeProtection{offline: true})
	w.ui.SetFocused(true)
	w.ui.hideValues.Value = false // tests read the text on screen
	for i, text := range texts {
		if i >= len(w.ui.comparisons[0].files) {
			w.ui.addVersion(w.ui.comparisons[0])
		}
		w.ui.replaceText(w.ui.comparisons[0].files[i], text)
	}
	w.frame()
	return w
}

func (w *window) frame() { w.frames(2) }

func (w *window) frames(n int) {
	for range n {
		w.ops.Reset()
		w.ui.Layout(w.context())
		w.router.Frame(&w.ops)
	}
}

func (w *window) context() layout.Context {
	return layout.Context{
		Ops: &w.ops, Source: w.router.Source(), Now: time.Now(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(1400, 900)),
	}
}

// find returns the areas on screen labelled exactly label.
func (w *window) find(label string) []image.Rectangle {
	var out []image.Rectangle
	for _, n := range w.router.AppendSemantics(nil) {
		if n.Desc.Label == label {
			out = append(out, n.Desc.Bounds)
		}
	}
	return out
}

func (w *window) shows(text string) bool {
	for _, n := range w.router.AppendSemantics(nil) {
		if strings.Contains(n.Desc.Label, text) {
			return true
		}
	}
	return false
}

func (w *window) click(label string, nth int) {
	w.t.Helper()
	at := w.find(label)
	if len(at) <= nth {
		w.t.Fatalf("no %q number %d on screen", label, nth)
	}
	c := at[nth].Min.Add(image.Pt(4, 6)) // label areas extend past the text
	p := f32.Pt(float32(c.X), float32(c.Y))
	w.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p},
	)
	w.frame()
}

// key sends what macOS sends for a typed character: first the text, then the key.
func (w *window) key(r rune) {
	state := w.router.EditorState()
	at := state.Selection.Range
	w.router.Queue(
		key.EditEvent{Range: at, Text: string(r)},
		key.SelectionEvent{Start: at.Start + 1, End: at.Start + 1},
	)
	ke := key.Event{Name: key.Name(strings.ToUpper(string(r))), State: key.Press}
	if unicode.IsUpper(r) {
		ke.Modifiers = key.ModShift
	}
	w.router.Queue(ke)
}

// vim types keys one frame each; '<' stands for Escape.
func (w *window) vim(keys string) {
	for _, r := range keys {
		if r == '<' {
			w.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
		} else {
			w.key(r)
		}
		w.frames(1)
	}
}

func (w *window) press(name key.Name) {
	w.router.Queue(key.Event{Name: name, Modifiers: key.ModShortcut, State: key.Press})
	w.frame()
}

func (w *window) focus(f *file) {
	w.router.Source().Execute(key.FocusCmd{Tag: &f.text})
	w.frame()
}

func TestPasteButtonReplacesTextAndClearsClipboard(t *testing.T) {
	w := open(t, "stale: 1")
	w.clip.text = "a: 1\r\nb: 2\r\n"
	w.click("Paste", 0)
	if got := w.ui.comparisons[0].files[0].text.Text(); got != "a: 1\nb: 2\n" {
		t.Fatalf("got %q", got)
	}
	if w.clip.text != "" {
		t.Fatal("the secret must leave the clipboard after pasting")
	}
	w.click("Paste", 0)
	if !w.shows("Clipboard has no text") {
		t.Fatal("pasting nothing must say so")
	}
}

func TestPasteRefusesOversizedText(t *testing.T) {
	w := open(t, "a: 1")
	w.clip.text = strings.Repeat("x", maxFileBytes+1)
	w.click("Paste", 0)
	if w.ui.comparisons[0].files[0].text.Text() != "a: 1" || w.clip.text == "" || !w.shows("too large") {
		t.Fatal("oversized text must be refused without losing anything")
	}
}

func TestCopyButton(t *testing.T) {
	w := open(t, "a: 1", "b: 2")
	w.click("Copy", 1)
	if w.clip.text != "b: 2" {
		t.Fatalf("got %q", w.clip.text)
	}
}

func TestShortcutsUseGuardedClipboard(t *testing.T) {
	w := open(t, "a: 1")
	f := w.ui.comparisons[0].files[0]
	w.focus(f)
	f.text.SetCaret(0, 1)
	w.press("C")
	if w.clip.text != "a" {
		t.Fatalf("copy gave %q", w.clip.text)
	}
	if _, _, leaked := w.router.WriteClipboard(); leaked || w.router.ClipboardRequested() {
		t.Fatal("the toolkit's own clipboard path must never be used")
	}
	w.press("X")
	if f.text.Text() != ": 1" {
		t.Fatalf("cut left %q", f.text.Text())
	}
	w.press("V")
	if f.text.Text() != "a: 1" || w.clip.text != "" {
		t.Fatalf("paste gave %q", f.text.Text())
	}
	f.text.ClearSelection()
	w.clip.text = "other"
	w.press("C")
	if w.clip.text != "other" {
		t.Fatal("copy without selection must not touch the clipboard")
	}
}

func TestSortButtonIsUndoable(t *testing.T) {
	w := open(t, "b: 1\na: 2\n")
	f := w.ui.comparisons[0].files[0]
	w.click("Sort A-Z", 0)
	if got := f.text.Text(); got != "a: 2\nb: 1\n" {
		t.Fatalf("got %q", got)
	}
	w.focus(f)
	w.press("Z")
	if got := f.text.Text(); got != "b: 1\na: 2\n" {
		t.Fatalf("undo gave %q", got)
	}
}

func TestSortAll(t *testing.T) {
	w := open(t, "b: 1\na: 2", "d: [", "z: 1\ny: 1")
	w.click("Sort all A-Z", 0)
	if w.ui.comparisons[0].files[0].content != "a: 2\nb: 1" || w.ui.comparisons[0].files[1].content != "d: [" || w.ui.comparisons[0].files[2].content != "y: 1\nz: 1" {
		t.Fatal("valid files must be sorted, invalid ones left alone")
	}
	if !w.shows("New: invalid YAML") {
		t.Fatal("the skipped file must be named")
	}
	w.click("Sort all A-Z", 0)
}

func TestComparesInEveryMode(t *testing.T) {
	w := open(t, "a: 1\nb: 2\nc: 3", "a: 1\nb: 9\nd: 4", "a: 1\nb: 2\nc: 3")
	if s := w.ui.comparisons[0].files[1].stats; s.Added != 2 || s.Removed != 2 {
		t.Fatalf("stats %+v", s)
	}
	for _, mode := range []string{"Side by side", "Git diff", "Keys", "Edit"} {
		w.click(mode, 0)
		if modeNames[w.ui.mode] != mode {
			t.Fatalf("mode %q not selected", mode)
		}
	}
	w.press("3")
	if w.ui.mode != modeUnified || !w.shows("@@ -1,3 +1,3 @@") || !w.shows("No differences") {
		t.Fatal("git diff must show hunks, and say so for an identical file")
	}
	w.press("4")
	if !w.shows("d") || len(w.ui.comparisons[0].keyRows) != 4 {
		t.Fatalf("key rows = %d", len(w.ui.comparisons[0].keyRows))
	}
	w.click("Only changes", 0)
	if len(w.ui.comparisons[0].visibleKeys) != 3 {
		t.Fatalf("visible keys = %d", len(w.ui.comparisons[0].visibleKeys))
	}
	w.press("2")
	if len(w.ui.comparisons[0].visibleRows) != 3 {
		t.Fatalf("visible rows = %d", len(w.ui.comparisons[0].visibleRows))
	}
}

func TestJumpBetweenChanges(t *testing.T) {
	var a, b []string
	for i := range 300 {
		a = append(a, fmt.Sprintf("k%d: v", i))
		b = append(b, a[i])
	}
	b[100], b[200] = "k100: new", "k200: new"
	w := open(t, strings.Join(a, "\n"), strings.Join(b, "\n"))
	w.press("2")
	pos := &w.ui.lists[modeSide].Position
	w.click("Next change", 0)
	if !w.shows("k100: new") {
		t.Fatalf("first = %d", pos.First)
	}
	w.click("Next change", 0)
	if !w.shows("k200: new") {
		t.Fatalf("first = %d", pos.First)
	}
	w.click("Previous change", 0)
	if !w.shows("k100: new") {
		t.Fatalf("first = %d", pos.First)
	}
	w.press("3")
	w.click("Next change", 0)
}

func TestManageFiles(t *testing.T) {
	w := open(t, "a: 1", "a: 2")
	w.click("Add version", 0)
	if len(w.ui.comparisons[0].files) != 3 {
		t.Fatal("file not added")
	}
	w.click("Set as base", 0)
	if w.ui.comparisons[0].base != w.ui.comparisons[0].files[1] {
		t.Fatal("base not switched")
	}
	if w.ui.comparisons[0].columns()[0] != w.ui.comparisons[0].base {
		t.Fatal("the base must be the first column")
	}
	w.click("Remove", 0) // removes the base, which is the first column
	if len(w.ui.comparisons[0].files) != 3 || !w.shows("Remove again") {
		t.Fatal("removing a file with content must ask again")
	}
	w.click("Remove", 0)
	if len(w.ui.comparisons[0].files) != 2 || w.ui.comparisons[0].base != w.ui.comparisons[0].files[0] {
		t.Fatal("the base must move to a remaining file")
	}
	w.click("Remove", 1) // empty file: no question
	if len(w.ui.comparisons[0].files) != 1 {
		t.Fatal("an empty file must go at once")
	}
	if len(w.find("Remove")) != 0 {
		t.Fatal("the last file must stay")
	}
}

func TestHideFileFromComparison(t *testing.T) {
	w := open(t, "a: 1", "a: 2")
	w.click("New", 0)
	if len(w.ui.comparisons[0].columns()) != 1 {
		t.Fatal("the tab must toggle the column")
	}
	w.click("Old", 0)
	if len(w.ui.comparisons[0].columns()) != 1 {
		t.Fatal("the base cannot be hidden")
	}
}

func TestContentIsCoveredWithoutFocus(t *testing.T) {
	w := open(t, "a: hidden-value")
	w.press("2")
	if !w.shows("hidden-value") {
		t.Fatal("precondition: content visible")
	}
	w.ui.SetFocused(false)
	w.frame()
	if w.shows("hidden-value") || !w.shows("Hidden while") {
		t.Fatal("content must be covered when another app has focus")
	}
	w.ui.SetFocused(true)
	w.frame()
	w.click("Hide when unfocused", 0)
	w.ui.SetFocused(false)
	w.frame()
	if !w.shows("hidden-value") {
		t.Fatal("covering must be switchable")
	}
}

func TestReportsInvalidYAML(t *testing.T) {
	w := open(t, "a: 1\na: 2")
	if !w.shows("duplicate key a") {
		t.Fatal("duplicate key not reported")
	}
	w.press("4")
	if !w.shows("Fix the YAML") {
		t.Fatal("key view must explain why it is empty")
	}
}

func TestCloseNeedsConfirmation(t *testing.T) {
	w := open(t)
	if !w.ui.AllowClose() {
		t.Fatal("nothing to lose, must close at once")
	}
	w = open(t, "a: 1")
	now := time.Now()
	w.ui.now = func() time.Time { return now }
	if w.ui.AllowClose() {
		t.Fatal("first request must be refused")
	}
	w.frame()
	if !w.shows("not saved anywhere") {
		t.Fatal("the reason must be shown")
	}
	now = now.Add(closeWindow + time.Second)
	if w.ui.AllowClose() {
		t.Fatal("a late second request counts as a first one")
	}
	if !w.ui.AllowClose() {
		t.Fatal("second request must close")
	}
}

func TestFooterReportsProtection(t *testing.T) {
	w := open(t)
	if !w.shows("Network blocked by macOS") {
		t.Fatal("missing sandbox state")
	}
	w.ui.protection = fakeProtection{blocked: 3}
	w.ui.offline = false
	w.frame()
	if !w.shows("NOT SANDBOXED") || !w.shows("3 injected input events blocked") {
		t.Fatal("missing warnings")
	}
}

func TestTypingUpdatesComparison(t *testing.T) {
	w := open(t, "a: 1", "a: 1")
	f := w.ui.comparisons[0].files[1]
	w.focus(f)
	w.router.Queue(key.EditEvent{Range: key.Range{Start: 4, End: 4}, Text: "2"})
	w.frame()
	if f.content != "a: 12" || f.stats.Added != 1 {
		t.Fatalf("content %q stats %+v", f.content, f.stats)
	}
}

func TestCodeFontSize(t *testing.T) {
	w := open(t, "a: 1")
	w.click("A+", 0)
	w.press("=")
	if w.ui.codeSize != defaultCodeSize+2 {
		t.Fatalf("size %v", w.ui.codeSize)
	}
	w.press("0")
	w.press("-")
	w.click("A-", 0)
	if w.ui.codeSize != defaultCodeSize-2 {
		t.Fatalf("size %v", w.ui.codeSize)
	}
	for range 60 {
		w.ui.resizeCode(w.ui.codeSize - 1)
	}
	if w.ui.codeSize != minCodeSize {
		t.Fatal("size must stay readable")
	}
}

func TestHideComments(t *testing.T) {
	w := open(t, "# old note\na: 1", "# new note\na: 1 # tail\nb: 2")
	w.press("2")
	if !w.shows("old note") || w.ui.comparisons[0].files[1].stats.Added != 3 {
		t.Fatal("precondition: comments are compared")
	}
	w.click("Hide comments", 0)
	if w.shows("note") || w.shows("tail") {
		t.Fatal("comments still shown")
	}
	if s := w.ui.comparisons[0].files[1].stats; s.Added != 1 || s.Removed != 0 {
		t.Fatalf("comments still counted: %+v", s)
	}
	if n := w.ui.comparisons[0].rows[0].Cells[1].Line; n != 2 {
		t.Fatalf("original line number lost, got %d", n)
	}
	w.press("1")
	if m := w.ui.comparisons[0].files[1].marks; m[0].kind != 0 || m[1].kind != 0 || m[2].kind == 0 {
		t.Fatalf("editor marks %v", m)
	}
	w.click("Copy", 1)
	if !strings.Contains(w.clip.text, "# new note") {
		t.Fatal("copying must keep comments")
	}
}

func TestHideCommentsOnlyOfferedWhenThereAreAny(t *testing.T) {
	w := open(t, "a: 1", "a: 2")
	if len(w.find("Hide comments")) != 0 {
		t.Fatal("nothing to hide")
	}
}

func openVim(t *testing.T, texts ...string) *window {
	t.Helper()
	w := open(t, texts...)
	w.click("Vim keys", 0)
	w.focus(w.ui.comparisons[0].files[0])
	return w
}

func TestVimEditing(t *testing.T) {
	tests := []struct{ name, text, keys, want string }{
		{"commands are not typed", "abc", "ll", "abc"},
		{"delete", "a: 1\nb: 2\nc: 3", "jdd", "a: 1\nc: 3"},
		{"insert at the right place", "ab\ncd", "jlixy<", "ab\ncxyd"},
		{"insert after moving without change", "abcd", "llhhaXY<", "aXYbcd"},
		{"insert again", "abc", "ix<iy<", "yxabc"},
		{"back to commands after insert", "abc", "ix<lx", "xbc"},
		{"change word", "k: old", "wwcwnew<", "k: new"},
		{"yank and paste", "a: 1", "yyp", "a: 1\na: 1"},
		{"visual", "abcd", "lvld", "ad"},
		{"undo", "abc", "xxuu", "abc"},
		{"shifted command", "a: 1", "Ax<", "a: 1x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := openVim(t, tt.text)
			w.vim(tt.keys)
			if got := w.ui.comparisons[0].files[0].text.Text(); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestVimFastTypingInOneFrame(t *testing.T) {
	w := openVim(t, "abc")
	for _, r := range "lixy" {
		w.key(r)
	}
	w.frame()
	w.vim("z<")
	if got := w.ui.comparisons[0].files[0].text.Text(); got != "axyzbc" {
		t.Fatalf("got %q", got)
	}
}

func TestVimStaysOffTheClipboard(t *testing.T) {
	w := openVim(t, "a: 1", "b: 2")
	w.clip.text = "mine"
	w.vim("yy")
	w.focus(w.ui.comparisons[0].files[1])
	w.vim("p")
	if w.ui.comparisons[0].files[1].text.Text() != "b: 2\na: 1" || w.clip.text != "mine" {
		t.Fatalf("got %q, clipboard %q", w.ui.comparisons[0].files[1].text.Text(), w.clip.text)
	}
	w.vim("V")
	w.press("C")
	if w.clip.text != "a: 1" {
		t.Fatalf("Cmd+C must copy the selection, got %q", w.clip.text)
	}
}

func TestVimUndoCoversButtons(t *testing.T) {
	w := openVim(t, "b: 1\na: 1")
	w.click("Sort A-Z", 0)
	w.focus(w.ui.comparisons[0].files[0])
	w.press("Z")
	if got := w.ui.comparisons[0].files[0].text.Text(); got != "b: 1\na: 1" {
		t.Fatalf("undo gave %q", got)
	}
	w.router.Queue(key.Event{Name: "Z", Modifiers: key.ModShortcut | key.ModShift, State: key.Press})
	w.frame()
	if got := w.ui.comparisons[0].files[0].text.Text(); got != "a: 1\nb: 1" {
		t.Fatalf("redo gave %q", got)
	}
}

func TestVimModeIsShownAndOptional(t *testing.T) {
	w := openVim(t, "abc")
	if !w.shows("NORMAL") {
		t.Fatal("mode not shown")
	}
	w.vim("i")
	if !w.shows("INSERT") {
		t.Fatal("insert mode not shown")
	}
	w.click("Vim keys", 0)
	f := w.ui.comparisons[0].files[0]
	w.focus(f)
	w.key('x')
	w.frame()
	if w.shows("NORMAL") || !strings.Contains(f.text.Text(), "x") {
		t.Fatalf("plain typing must work again, got %q", f.text.Text())
	}
}

func TestHideValuesInEveryView(t *testing.T) {
	w := open(t, "user: s3cret-old\nnote: |\n  key: s3cret-line", "user: s3cret-new\nnote: |\n  key: s3cret-line")
	w.press("2")
	if !w.shows("s3cret") {
		t.Fatal("precondition: values visible")
	}
	w.press("L")
	for _, mode := range []key.Name{"1", "2", "3", "4"} {
		w.press(mode)
		if w.shows("s3cret") {
			t.Errorf("view %s shows a value", mode)
		}
		if mode != "1" && !w.shows("user") {
			t.Errorf("view %s must still show keys", mode)
		}
	}
	w.press("1")
	f := w.ui.comparisons[0].files[1]
	if f.text.Mask != hiddenRune {
		t.Fatal("the editor must show placeholders")
	}
	w.click("Copy", 1)
	if w.clip.text != f.content || !strings.Contains(w.clip.text, "s3cret-new") {
		t.Fatal("copying must give the real text")
	}
	w.focus(f)
	f.text.SetCaret(0, 4)
	w.press("C")
	if w.clip.text != "user" {
		t.Fatalf("copying a selection gave %q", w.clip.text)
	}
	w.click("Hide values", 0)
	w.press("2")
	if !w.shows("s3cret-new") {
		t.Fatal("values must come back")
	}
}

func TestHideValuesCoversMessages(t *testing.T) {
	w := open(t, "s3cret: 1\ns3cret: 2")
	w.press("L")
	w.click("Sort A-Z", 0)
	if w.shows("s3cret") || strings.Contains(w.ui.status, "s3cret") || !w.shows("problem in the YAML") {
		t.Fatal("messages must not quote the text")
	}
}

func TestProtectionIsOnByDefault(t *testing.T) {
	ui := NewUI(&fakeClipboard{}, fakeProtection{offline: true})
	if !ui.hideValues.Value || !ui.autoHide.Value {
		t.Fatal("both protections must be on at every start")
	}
}

func TestMessagesStayVisibleWhileHidden(t *testing.T) {
	w := open(t, "a: 1", "b: 1")
	w.press("L")
	w.click("Remove", 0)
	if !w.shows("Remove again to discard") || !w.shows("Values hidden") {
		t.Fatal("the hint must not replace other messages")
	}
}

func TestHidingClearsEarlierMessages(t *testing.T) {
	w := open(t, "s3cret: 1\ns3cret: 2")
	w.click("Sort A-Z", 0)
	if !strings.Contains(w.ui.status, "s3cret") {
		t.Fatal("precondition: message names the key")
	}
	w.press("L")
	if w.shows("s3cret") {
		t.Fatal("an old message still quotes the text")
	}
}

func TestReportsWhatBecameOfCopy(t *testing.T) {
	w := open(t, "a: 1")
	w.click("Copy", 0)
	if !w.shows("one paste") {
		t.Fatal("must say that the copy works once")
	}
	w.clip.taken++
	w.frame()
	if !w.shows("Pasted once") {
		t.Fatal("a read must be visible, it could be another program")
	}
	w.click("Copy", 0)
	if w.shows("Pasted once") {
		t.Fatal("an old report must not cover the new copy")
	}
	w.clip.expired++
	w.frame()
	if !w.shows("Not pasted within 30 seconds") {
		t.Fatal("expiry must be reported")
	}
}

func TestSurvivesFailingAnalysis(t *testing.T) {
	analyzeText = func(string) ([]comparedomain.Entry, error) { panic("s3cret") }
	defer func() { analyzeText = comparedomain.Flatten }()
	w := open(t, "a: s3cret-value\nb: 1")
	f := w.ui.comparisons[0].files[0]
	for _, mode := range []key.Name{"1", "2", "3", "4", "6"} {
		w.press(mode)
	}
	if w.shows("This view failed") || !strings.Contains(f.problem, "cannot be analyzed") || strings.Contains(f.problem, "s3cret") {
		t.Fatalf("problem %q", f.problem)
	}
	w.press("L")
	w.press("2")
	if w.shows("s3cret") {
		t.Fatal("a text that is not understood must be hidden completely")
	}
}

func TestSurvivesFailingView(t *testing.T) {
	w := open(t, "a: 1", "a: 2")
	c := w.ui.comparisons[0]
	base := c.base
	w.press("2")
	c.base = nil // any defect in a view
	w.frame()
	if !w.shows("This view failed") {
		t.Fatal("the app must keep running and say so")
	}
	c.base = base
	w.press("1")
	if w.shows("This view failed") || base.text.Text() != "a: 1" {
		t.Fatal("the texts must still be there")
	}
}

func TestSecretIsNotPastedIntoName(t *testing.T) {
	w := open(t, "a: 1")
	name := &w.ui.comparisons[0].files[0].name
	w.router.Source().Execute(key.FocusCmd{Tag: name})
	w.frame()
	for _, secret := range []string{"a: 1\nb: 2", strings.Repeat("x", 200)} {
		w.clip.text = secret
		w.press("V")
		if w.clip.text != secret || name.Text() != "Old" || !w.shows("this is a name") {
			t.Fatalf("name %q, clipboard %q", name.Text(), w.clip.text)
		}
	}
	w.clip.text = "er"
	name.SetCaret(3, 3)
	w.press("V")
	if name.Text() != "Older" {
		t.Fatalf("short names can be pasted, got %q", name.Text())
	}
}

func TestBinaryClipboardIsRefused(t *testing.T) {
	w := open(t, "a: 1")
	w.clip.text = "a\x00b"
	w.click("Paste", 0)
	if w.clip.text == "" || w.ui.comparisons[0].files[0].text.Text() != "a: 1" {
		t.Fatal("nothing may be cut off silently")
	}
}

func TestShowsVersion(t *testing.T) {
	w := open(t)
	if !w.shows("development build") {
		t.Fatal("a binary without a version must say so")
	}
	w.ui = NewUI(w.clip, fakeProtection{offline: true, version: "9.8.7"})
	w.ui.SetFocused(true)
	w.frame()
	if !w.shows("YamCheck 9.8.7") {
		t.Fatal("version not shown")
	}
}

func TestCheckForUpdatesOpensBrowser(t *testing.T) {
	w := open(t, "a: s3cret")
	opened := 0
	w.ui.protection = fakeProtection{opened: &opened}
	w.click("Check for updates", 0)
	if opened != 1 || !w.shows("Compare with the latest version") {
		t.Fatalf("opened %d times", opened)
	}
}
