package compareui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"github.com/saucon/YamCheck/internal/features/compare/comparedomain"
)

// openMerge fills one file per pair of old and new text and opens the merge check.
func openMerge(t *testing.T, pairs ...[2]string) *window {
	t.Helper()
	w := open(t)
	for i, p := range pairs {
		if i > 0 {
			w.click("Add file", 0)
		}
		c := w.ui.comparisons[i]
		w.ui.replaceText(c.files[0], p[0])
		w.ui.replaceText(c.files[1], p[1])
	}
	w.press("6")
	w.frame()
	return w
}

func TestMergeReportsDuplicateWithLines(t *testing.T) {
	w := openMerge(t, [2]string{"", "db:\n  host: a"}, [2]string{"", "x: 1\nDB:\n  Host: b"})
	for _, want := range []string{
		"Merge fails: 1 problem", "db.host", "Defined in 2 files, with different values",
		"File 1, New, line 2", "File 2, New, line 3",
	} {
		if !w.shows(want) {
			t.Errorf("missing %q", want)
		}
	}
	if w.shows("Merged result") {
		t.Error("there is no result if loading fails")
	}
}

func TestMergeWorks(t *testing.T) {
	w := openMerge(t, [2]string{"", "a: 1"}, [2]string{"", "b: 2"})
	if !w.shows("Merge works: 2 keys from 2 files") || !w.shows("Merged result") {
		t.Fatal("success not reported")
	}
}

func TestMergeComparesWithOldTexts(t *testing.T) {
	w := openMerge(t,
		[2]string{"gone: 1\nmoved: 1\nother: 1\nboth: 1", "other: 2"},
		[2]string{"x: 1", "x: 1\nmoved: 1\nfresh: 1\nboth: 2"},
	)
	for _, want := range []string{"Missing:", "Changed value, same file", "Moved to another file, changed value", "Moved to another file, same value", "Added:"} {
		if !w.shows(want) {
			t.Errorf("missing section %q", want)
		}
	}
	if !w.shows("File 1, Old, line 1") {
		t.Error("the missing key must point to its old line")
	}
}

func TestMergeUsesOldTextWhileNewIsEmpty(t *testing.T) {
	w := openMerge(t, [2]string{"a: 1", ""}, [2]string{"b: 1", "b: 2"})
	if w.shows("Missing:") || !w.shows("Merge works: 2 keys") {
		t.Fatal("a text that was not filled in is not a deletion")
	}
}

func TestMergeWarnings(t *testing.T) {
	w := openMerge(t, [2]string{"", "Port: 1\nport: 2\nempty:"})
	if !w.shows("Merge works") || !w.shows("Loads, but check this") || !w.shows("different spelling") || !w.shows("dropped on loading") {
		t.Fatal("silent losses must be reported")
	}
}

func TestMergePlaceOpensLine(t *testing.T) {
	var long strings.Builder
	for range 300 {
		long.WriteString("# filler\n")
	}
	w := openMerge(t, [2]string{"", "a: 1"}, [2]string{"", long.String() + "a: 2"})
	w.click("File 2, New, line 301", 0)
	f := w.ui.comparisons[1].files[1]
	if w.ui.mode != modeEdit || f.text.SelectedText() != "a: 2" {
		t.Fatalf("mode %d, selected %q", w.ui.mode, f.text.SelectedText())
	}
	start, _ := f.text.Selection()
	if len(f.text.Regions(start, start, nil)) == 0 {
		t.Fatal("the line must be scrolled into view")
	}
	w.press("6")
	w.click("File 1", 0)
	if w.ui.mode != modeEdit {
		t.Fatal("the file list must lead to the file")
	}
}

func TestMergeHidesValues(t *testing.T) {
	w := openMerge(t, [2]string{"k: s3cret-old", "k: s3cret-new"}, [2]string{"", "s3cret ["})
	if !w.shows("s3cret-new") {
		t.Fatal("precondition: values visible")
	}
	w.press("L")
	if w.shows("s3cret") {
		t.Fatal("values must be hidden here too")
	}
}

func TestMergeEmpty(t *testing.T) {
	if w := openMerge(t); !w.shows("Nothing to merge yet") {
		t.Fatal("empty state missing")
	}
}

func TestColorsDoNotTellHiddenTypes(t *testing.T) {
	w := open(t, "a: 1\nb: text")
	f := w.ui.comparisons[0].files[0]
	if got := w.ui.tokensOf(f, 1, "a: 1"); got[len(got)-1].Class != comparedomain.ClassNumber {
		t.Fatal("numbers must be colored")
	}
	w.ui.hideValues.Value = true
	number := w.ui.tokensOf(f, 1, w.ui.display(f, 1, "a: 1"))
	word := w.ui.tokensOf(f, 2, w.ui.display(f, 2, "b: text"))
	if number[len(number)-1].Class != word[len(word)-1].Class {
		t.Fatal("the color reveals the type of a hidden value")
	}
}

// The colored text must sit exactly where the editor thinks it is.
func TestColoredTextMatchesEditorLayout(t *testing.T) {
	long := "cert: " + strings.Repeat("abcdef ", 60)
	w := open(t, "a: 1\n"+long+"\nb: 2")
	f := w.ui.comparisons[0].files[0]
	w.focus(f)
	line := f.lineStart[1]
	end := f.lineStart[2] - 1
	visual := map[int]bool{}
	for _, r := range f.text.Regions(line, end, nil) {
		visual[r.Bounds.Min.Y] = true
	}
	if len(visual) < 3 {
		t.Fatal("precondition: the line wraps")
	}
	gtx := w.context()
	column := (1400-int(sidebarWidth)-1)/2 - 1
	rows := w.ui.shapeLine(gtx, long, column-w.ui.numberGutter(gtx))
	filled := 0
	for _, row := range rows {
		if len(row.glyphs) == 0 {
			continue
		}
		filled++
		at := f.text.Regions(line+row.start, line+row.start+1, nil)
		if len(at) == 0 || at[0].Bounds.Min.X != row.glyphs[0].X.Round() {
			t.Fatalf("row starting at rune %d is somewhere else in the editor", row.start)
		}
	}
	if filled != len(visual) {
		t.Fatalf("%d rows, the editor has %d", filled, len(visual))
	}
}

func TestDragChangesHeightOfFile(t *testing.T) {
	w := openTwo(t)
	w.press("1")
	handle := func() image.Rectangle {
		at := w.find("Drag to change the height")
		if len(at) == 0 {
			t.Fatal("no handle on screen")
		}
		return at[0]
	}
	before := handle()
	at := f32.Pt(600, float32(before.Min.Y+before.Dy()/2))
	drag := func(kind pointer.Kind, dy float32) {
		w.router.Queue(pointer.Event{
			Kind: kind, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at.Add(f32.Pt(0, dy)),
		})
		w.frames(1)
	}
	drag(pointer.Press, 0)
	drag(pointer.Move, 40)
	drag(pointer.Move, 100)
	drag(pointer.Release, 100)
	w.frame()
	if moved := handle().Min.Y - before.Min.Y; moved < 95 || moved > 105 {
		t.Fatalf("handle moved by %d, want 100", moved)
	}
	at = f32.Pt(600, float32(handle().Min.Y+3))
	drag(pointer.Press, 0)
	drag(pointer.Move, -2000)
	drag(pointer.Release, -2000)
	w.frame()
	if handle().Min.Y < 150 {
		t.Fatal("a file must not become unusably small")
	}
}
