package compareui

import (
	"fmt"
	"strings"
	"testing"

	"gioui.org/io/key"
)

// search opens the search bar and types a query.
func (w *window) search(query string) {
	w.t.Helper()
	w.press("F")
	if w.find("Next match") == nil {
		w.t.Fatal("search bar not shown")
	}
	w.router.Queue(key.EditEvent{Range: w.router.EditorState().Selection.Range, Text: query})
	w.frame()
	if got := w.ui.find.query.Text(); got != query {
		w.t.Fatalf("query %q, want %q", got, query)
	}
}

func (w *window) enter(modifiers key.Modifiers) {
	w.router.Queue(key.Event{Name: key.NameReturn, Modifiers: modifiers, State: key.Press})
	w.frame()
}

func (w *window) wantState(want string) {
	w.t.Helper()
	if got := w.ui.findState(); got != want {
		w.t.Fatalf("state %q, want %q", got, want)
	}
}

func TestFindInEditor(t *testing.T) {
	w := open(t, "a: one\nb: two\nc: One", "a: one")
	w.search("one")
	w.wantState("1 of 3")
	old := w.ui.comparisons[0].files[0]
	w.enter(0)
	w.wantState("2 of 3")
	if start, end := old.text.Selection(); start != 17 || end != 20 {
		t.Fatalf("selected %d to %d", start, end)
	}
	w.enter(0)
	w.enter(0)
	w.wantState("1 of 3")
	w.enter(key.ModShift)
	w.wantState("3 of 3")
	w.press("G")
	w.wantState("1 of 3")
	w.click("Match case", 0)
	w.wantState("1 of 2")
	w.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	w.frame()
	if len(w.find("Next match")) != 0 || !w.router.Source().Focused(&old.text) || old.text.SelectedText() != "one" {
		t.Fatal("Escape must return to the match in the text")
	}
	if w.ui.find.query.Text() != "one" || old.text.Text() != "a: one\nb: two\nc: One" {
		t.Fatal("searching must not change any text")
	}
}

func TestFindStartsAtCaretWithSelection(t *testing.T) {
	w := open(t, "k: v\nk: v\nk: v")
	f := w.ui.comparisons[0].files[0]
	w.focus(f)
	f.text.SetCaret(8, 9)
	w.press("F")
	if w.ui.find.query.Text() != "v" {
		t.Fatalf("query %q", w.ui.find.query.Text())
	}
	w.wantState("2 of 3")
}

func TestFindScrollsInEveryView(t *testing.T) {
	var text strings.Builder
	for i := range 300 {
		fmt.Fprintf(&text, "k%d: v\n", i)
	}
	w := open(t)
	w.click("Add file", 0)
	w.ui.replaceText(w.ui.comparisons[0].files[1], text.String())
	w.ui.replaceText(w.ui.comparisons[1].files[1], strings.ReplaceAll(text.String(), "k", "n")+"z: needle\n")
	w.frame()
	for _, mode := range []key.Name{"2", "3", "4", "5"} {
		w.press(mode)
		w.ui.comparisons[1].folded = mode == "2"
		w.search("needle")
		if len(w.ui.find.hits) == 0 || w.ui.find.current < 0 || !w.shows("needle") {
			t.Errorf("view %s: %q", mode, w.ui.findState())
		}
		w.click("Close", 0)
	}
	w.press("4")
	w.click("All files in one list", 0)
	w.search("needle")
	if !w.shows("needle") {
		t.Error("not found in the list of all keys")
	}
	w.click("Close", 0)
	w.press("1")
	w.search("needle")
	f := w.ui.comparisons[1].files[1]
	if at, _ := f.text.Selection(); len(f.text.Regions(at, at+1, nil)) == 0 {
		t.Error("not scrolled into view in the editor")
	}
}

func TestFindFollowsViewAndText(t *testing.T) {
	w := open(t, "a: x", "a: x")
	w.search("x")
	w.wantState("1 of 2")
	w.ui.replaceText(w.ui.comparisons[0].files[1], "a: xxx")
	w.frame()
	w.wantState("1 of 4")
	w.press("3")
	w.wantState("4 results")
	w.search("(")
	w.wantState("No results")
	w.click("Regex", 0)
	w.wantState("Invalid pattern")
}

func TestFindNeverTellsHiddenValues(t *testing.T) {
	w := open(t, "user: s3cret", "user: s3cret")
	w.search("s3cret")
	w.press("L")
	if w.ui.find.query.Text() != "" || w.shows("s3cret") {
		t.Fatal("the query can be a value, so it must go")
	}
	w.search("s3cret")
	if len(w.ui.find.hits) != 0 || !w.shows("Cannot search hidden text") {
		t.Fatal("the editor must not tell what it hides")
	}
	for _, mode := range []key.Name{"2", "3", "4", "5"} {
		w.press(mode)
		if len(w.ui.find.hits) != 0 {
			t.Errorf("view %s finds a hidden value", mode)
		}
	}
	w.search("user")
	if len(w.ui.find.hits) == 0 {
		t.Error("keys are visible, so they can be found")
	}
	w.clip.text = "s3cret"
	w.press("V")
	if w.clip.text != "s3cret" || w.ui.find.query.Text() != "user" {
		t.Error("a pasted secret would be readable in the search field")
	}
}

func TestFindInBase64Tool(t *testing.T) {
	w := openBase64(t, "abc\nabc")
	w.search("abc")
	w.wantState("1 of 2")
	w.search("YWJj")
	w.wantState("1 of 1")
}

func TestFindLeavesEscapeToVim(t *testing.T) {
	w := openVim(t, "abc abc")
	f := w.ui.comparisons[0].files[0]
	w.search("abc")
	w.focus(f)
	w.vim("ix<")
	if w.shows("INSERT") || len(w.find("Next match")) == 0 {
		t.Fatal("Escape in the text belongs to Vim")
	}
}

func TestBase64ToolIsNotAView(t *testing.T) {
	w := open(t, "a: 1")
	w.press("3")
	if at := w.find("Base64 tool"); len(at) != 1 || at[0].Min.Y < 800 {
		t.Fatalf("must only be in the bottom bar, got %v", at)
	}
	w.click("Base64 tool", 0)
	if w.ui.mode != modeBase64 {
		t.Fatal("not opened")
	}
	w.click("Base64 tool", 0)
	if w.ui.mode != modeUnified {
		t.Fatal("must return to the last view")
	}
}
