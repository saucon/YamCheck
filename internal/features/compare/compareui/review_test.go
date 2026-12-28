package compareui

import (
	"fmt"
	"strings"
	"testing"
)

// openTwo shows two files: the first changed in one line, the second in two.
func openTwo(t *testing.T) *window {
	t.Helper()
	w := open(t, "a: 1", "a: 2")
	w.click("Add file", 0)
	c := w.ui.comparisons[1]
	w.ui.replaceText(c.files[0], "x: 1\ny: 1\nz: 1")
	w.ui.replaceText(c.files[1], "x: 1\ny: 2\nz: 2")
	w.frame()
	return w
}

func TestFilesAreComparedSeparately(t *testing.T) {
	w := openTwo(t)
	if s := w.ui.comparisons[0].stats(); s.Added != 1 || s.Removed != 1 {
		t.Fatalf("first %+v", s)
	}
	if s := w.ui.comparisons[1].stats(); s.Added != 2 || s.Removed != 2 {
		t.Fatalf("second %+v", s)
	}
	if !w.shows("2 of 2 files changed") {
		t.Fatal("overview missing")
	}
	for _, mode := range []string{"Side by side", "Git diff", "Keys"} {
		w.click(mode, 0)
		if !w.shows("a") || !w.shows("z") {
			t.Errorf("%s must show both files underneath each other", mode)
		}
	}
	w.press("2")
	first, second := w.find("a: 2"), w.find("z: 2")
	if len(first) == 0 || len(second) == 0 || second[0].Min.Y <= first[0].Min.Y {
		t.Fatal("the second file must be below the first")
	}
}

func TestSidebarStates(t *testing.T) {
	w := open(t, "a: 1", "a: 1")
	if !w.shows("0 of 1 files changed") || !w.shows("no changes") {
		t.Fatal("unchanged file must be listed as such")
	}
	w.ui.replaceText(w.ui.comparisons[0].files[1], "a: [")
	w.frame()
	if !w.shows("invalid") {
		t.Fatal("invalid YAML must be visible in the overview")
	}
}

func TestSidebarScrollsToFile(t *testing.T) {
	w := open(t)
	for n := range 3 {
		if n > 0 {
			w.click("Add file", 0)
		}
		var a, b []string
		for i := range 200 {
			a = append(a, fmt.Sprintf("f%dk%d: 1", n, i))
			b = append(b, fmt.Sprintf("f%dk%d: 2", n, i))
		}
		c := w.ui.comparisons[n]
		w.ui.replaceText(c.files[0], strings.Join(a, "\n"))
		w.ui.replaceText(c.files[1], strings.Join(b, "\n"))
	}
	w.frame()
	w.press("2")
	if w.shows("f2k0: 2") {
		t.Fatal("precondition: third file is off screen")
	}
	w.click("File 3", 0)
	if !w.shows("f2k0: 2") || w.shows("f1k199: 2") {
		t.Fatal("the third file must be at the top")
	}
	if at, _ := w.ui.locate(w.ui.lists[modeSide].Position.First); at != 2 {
		t.Fatalf("top is file %d", at)
	}
	w.click("File 1", 0)
	if !w.shows("f0k0: 2") {
		t.Fatal("must go back to the first file")
	}
	w.press("1")
	w.click("File 3", 0)
	if w.ui.lists[modeEdit].Position.First+w.ui.lists[modeEdit].Position.Count != 3 {
		t.Fatal("the edit view must scroll too")
	}
}

func TestFold(t *testing.T) {
	w := openTwo(t)
	w.press("2")
	w.click("Fold", 0)
	if w.shows("a: 2") || !w.shows("z: 2") {
		t.Fatal("only the first file must be folded")
	}
	w.press("1")
	w.press("2")
	w.click("File 1", 0)
	if !w.shows("a: 2") {
		t.Fatal("choosing a file must unfold it")
	}
}

func TestNextChangeCrossesFiles(t *testing.T) {
	w := openTwo(t)
	w.press("2")
	var seen []int
	for range 3 {
		w.click("Next change", 0)
		seen = append(seen, w.ui.current)
	}
	// Header, a, header, x, y, z: changes start at a and at y.
	if seen[0] != 1 || seen[1] != 4 || seen[2] != 4 || !w.shows("No more changes") {
		t.Fatalf("visited %v", seen)
	}
	w.click("Previous change", 0)
	if w.ui.current != 1 {
		t.Fatalf("back at %d", w.ui.current)
	}
}

func TestRemoveFile(t *testing.T) {
	w := openTwo(t)
	w.click("Remove file", 1)
	if len(w.ui.comparisons) != 2 || !w.shows("Remove again to discard File 2") {
		t.Fatal("must ask before discarding content")
	}
	w.click("Remove file", 1)
	if len(w.ui.comparisons) != 1 {
		t.Fatal("not removed")
	}
	if len(w.find("Remove file")) != 0 {
		t.Fatal("the last file must stay")
	}
	w.click("Add file", 0)
	if w.ui.comparisons[1].title() != "File 3" {
		t.Fatal("names must not repeat")
	}
}

func TestMessagesNameTheFile(t *testing.T) {
	w := openTwo(t)
	w.ui.replaceText(w.ui.comparisons[1].files[1], "a: [")
	w.click("Sort all A-Z", 0)
	if !strings.Contains(w.ui.status, "File 2 New:") {
		t.Fatalf("status %q", w.ui.status)
	}
}

func TestClosingWarnsAboutEveryFile(t *testing.T) {
	w := open(t)
	w.click("Add file", 0)
	w.ui.replaceText(w.ui.comparisons[1].files[1], "a: 1")
	w.frame()
	if w.ui.AllowClose() {
		t.Fatal("content of the second file must count")
	}
}

func TestEmptyFileExplainsItself(t *testing.T) {
	w := open(t)
	w.press("2")
	if !w.shows("Nothing here yet") {
		t.Fatal("empty result needs an explanation")
	}
}

func TestFoldAll(t *testing.T) {
	w := openTwo(t)
	w.press("2")
	w.click("Fold all", 0)
	if w.shows("a: 2") || w.shows("z: 2") {
		t.Fatal("everything must be folded")
	}
	w.click("File 2", 0)
	if w.shows("a: 2") || !w.shows("z: 2") {
		t.Fatal("choosing a file must open only that one")
	}
	w.click("Fold all", 0)
	w.click("Unfold all", 0)
	if !w.shows("a: 2") || !w.shows("z: 2") {
		t.Fatal("everything must be open again")
	}
}

func TestOpenEditorGetsSpaceOfFoldedFiles(t *testing.T) {
	w := open(t, "a: 1", "a: 1")
	for range 5 {
		w.click("Add file", 0)
	}
	w.press("1")
	w.click("Fold all", 0)
	w.click("File 1", 0)
	// Six files, one open: the first of the folded ones must be pushed far down.
	at := w.find("Unfold")
	if len(at) != 5 {
		t.Fatalf("%d folded files on screen, want 5", len(at))
	}
	if at[0].Min.Y < 550 {
		t.Fatalf("the open file only reaches to %d", at[0].Min.Y)
	}
}

func TestFileListCanBeHidden(t *testing.T) {
	w := openTwo(t)
	w.click("File list", 0)
	if w.shows("files changed") {
		t.Fatal("still shown")
	}
	w.click("File list", 0)
	if !w.shows("files changed") {
		t.Fatal("must come back")
	}
}

func TestKeysOfAllFilesInOneList(t *testing.T) {
	w := open(t, "b: 1\nmoved: 1", "b: 2")
	w.click("Add file", 0)
	c := w.ui.comparisons[1]
	w.ui.replaceText(c.files[0], "a: 1\nz: 1")
	w.ui.replaceText(c.files[1], "a: 1\nz: 1\nmoved: 1")
	w.press("4")
	if w.shows("Old, 2 files") {
		t.Fatal("one section per file is the default")
	}
	w.click("All files in one list", 0)
	if !w.shows("Old, 2 files") || !w.shows("moved from File 1 to File 2") || len(w.ui.combined) != 4 {
		t.Fatalf("%d keys", len(w.ui.combined))
	}
	first, second := w.find("a"), w.find("b")
	if len(first) == 0 || len(second) == 0 || first[0].Min.Y >= second[0].Min.Y {
		t.Fatal("keys must be sorted across files")
	}
	w.click("Next change", 0)
	if w.ui.current != 1 {
		t.Fatalf("jumped to %d, want the changed b", w.ui.current)
	}
	w.click("File 2", 0)
	w.click("Only changes", 0)
	if len(w.ui.combined) != 2 {
		t.Fatalf("%d changed keys", len(w.ui.combined))
	}
	w.press("L")
	if w.shows("s3cret") || !w.shows("moved") {
		t.Fatal("keys stay visible while hidden")
	}
	w.click("All files in one list", 0)
	if w.shows("Old, 2 files") {
		t.Fatal("must switch back")
	}
}

func TestOneKeyListExplainsProblems(t *testing.T) {
	w := open(t)
	w.press("4")
	w.click("All files in one list", 0)
	if !w.shows("Nothing here yet") {
		t.Fatal("empty state missing")
	}
	w.ui.replaceText(w.ui.comparisons[0].files[1], "a: [")
	w.frame()
	if !w.shows("Fix the YAML of New") {
		t.Fatal("must name the file that cannot be read")
	}
	w.ui.replaceText(w.ui.comparisons[0].files[1], "a: 1")
	w.ui.replaceText(w.ui.comparisons[0].files[0], "a: 1")
	w.click("Only changes", 0)
	if !w.shows("No differences") {
		t.Fatal("must say that nothing changed")
	}
}

func TestOneKeyListHidesValues(t *testing.T) {
	w := open(t, "k: s3cret-a", "k: s3cret-b")
	w.press("4")
	w.click("All files in one list", 0)
	if !w.shows("s3cret-b") {
		t.Fatal("precondition: values visible")
	}
	w.press("L")
	if w.shows("s3cret") {
		t.Fatal("values must be hidden")
	}
}

func TestKeysShowNewAndRemoved(t *testing.T) {
	w := open(t, "gone: 1\nsame: 1\nother: 1", "same: 1\nfresh: 1\nother: 2")
	w.press("4")
	for _, oneList := range []bool{false, true} {
		w.ui.oneList.Value = oneList
		w.frame()
		if len(w.find("new key")) != 1 || len(w.find("removed key")) != 1 {
			t.Errorf("one list %v: labels missing", oneList)
		}
		if !w.shows("1 new, 1 removed, 1 changed") {
			t.Errorf("one list %v: totals missing", oneList)
		}
	}
	w.ui.oneList.Value = false
	w.ui.addVersion(w.ui.comparisons[0])
	w.ui.replaceText(w.ui.comparisons[0].files[2], "gone: 1\nsame: 1\nother: 1")
	w.frame()
	if !w.shows("removed key in New") {
		t.Error("with several versions the label must name the one that lacks the key")
	}
}
