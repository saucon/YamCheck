package compareui

import (
	"strings"
	"testing"
)

const joinLabel = "Merge old files into one new"

func openJoin(t *testing.T, olds ...string) *window {
	t.Helper()
	var pairs [][2]string
	for _, s := range olds {
		pairs = append(pairs, [2]string{s, ""})
	}
	w := openMerge(t, pairs...)
	w.press("1")
	return w
}

func TestJoinOldFiles(t *testing.T) {
	w := openJoin(t, "db:\n  host: a\n", "db:\n  port: 1\n", "c: 1\n")
	w.click(joinLabel, 0)
	f := w.ui.comparisons[0].files[1]
	if f.content != "db:\n  host: a\n  port: 1\nc: 1\n" {
		t.Fatalf("got %q, status %q", f.content, w.ui.status)
	}
	w.press("5")
	if !w.shows("Merge works: 3 keys") || w.shows("Missing:") || !w.shows("Moved to another file, same value") {
		t.Fatal("the merged old texts must not count a second time")
	}
	w.press("1")
	w.focus(f)
	w.press("Z")
	if f.content != "" {
		t.Fatalf("undo gave %q", f.content)
	}
	w.press("5")
	if !w.shows("Merge works: 3 keys") || w.shows("Moved to") {
		t.Fatal("after undo the old texts must stand in again")
	}
}

func TestJoinTwiceReplacesResult(t *testing.T) {
	w := openJoin(t, "a: 1", "b: 1")
	w.click(joinLabel, 0)
	w.click(joinLabel, 0)
	w.ui.replaceText(w.ui.comparisons[1].files[0], "b: 2")
	w.frame()
	w.click(joinLabel, 0)
	if got := w.ui.comparisons[0].files[1].content; got != "a: 1\nb: 2" {
		t.Fatalf("got %q", got)
	}
	w.press("5")
	if !w.shows("Merge works: 2 keys") {
		t.Fatal("the merge must still count once")
	}
}

func TestJoinSurvivesRemovedTarget(t *testing.T) {
	w := openJoin(t, "a: 1", "b: 1")
	w.click(joinLabel, 0)
	w.ui.removing = w.ui.comparisons[0]
	w.click("Remove file", 0)
	if len(w.ui.comparisons) != 1 || w.ui.comparisons[0].joined.active() {
		t.Fatal("without the result the old text must stand in again")
	}
}

func TestJoinRefusesConflicts(t *testing.T) {
	w := openJoin(t, "s3cret: 1", "s3cret: 2")
	w.click(joinLabel, 0)
	if !strings.Contains(w.ui.status, "s3cret") || w.ui.comparisons[0].files[1].content != "" {
		t.Fatalf("status %q", w.ui.status)
	}
	w.press("L")
	w.click(joinLabel, 0)
	if w.shows("s3cret") || !strings.Contains(w.ui.status, "Not merged: 1 key") {
		t.Fatalf("status %q", w.ui.status)
	}
}

func TestJoinOnlyOfferedForSeveralOldFiles(t *testing.T) {
	if w := open(t, "a: 1", "b: 1"); len(w.find(joinLabel)) != 0 {
		t.Fatal("nothing to merge")
	}
}
