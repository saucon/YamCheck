package comparedomain

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// kindCodes prints Same, Changed, Removed, Added, Absent.
const kindCodes = "=CRA."

func kinds(rows []Row, col int) string {
	var b strings.Builder
	for _, r := range rows {
		b.WriteByte(kindCodes[r.Cells[col].Kind])
	}
	return b.String()
}

func TestSplitLines(t *testing.T) {
	if got := SplitLines(""); got != nil {
		t.Fatalf("empty text must have no lines, got %q", got)
	}
	if got := SplitLines("a\n"); len(got) != 2 {
		t.Fatalf("trailing newline must stay visible as a line, got %q", got)
	}
}

func TestAlignTwoFiles(t *testing.T) {
	tests := []struct{ name, base, target, wantBase, wantTarget string }{
		{"identical", "a: 1\nb: 2", "a: 1\nb: 2", "==", "=="},
		{"both empty", "", "", "", ""},
		{"empty base", "", "a: 1", ".", "A"},
		{"empty target", "a: 1", "", "R", "."},
		{"changed value", "a: 1\nb: 2", "a: 9\nb: 2", "C=", "C="},
		{"pairs by key not position", "a: 1\nb: 2", "a: 9\nc: 3\nb: 5", "C.C", "CAC"},
		{"removed line", "a: 1\nb: 2\nc: 3", "a: 1\nc: 3", "=R=", "=.="},
		{"added at end", "a: 1", "a: 1\nb: 2", "=.", "=A"},
		{"unrelated keys are not paired", "old: 1", "new: 1", "R.", ".A"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := Align(SplitLines(tt.base), SplitLines(tt.target))
			if g := kinds(rows, 0); g != tt.wantBase {
				t.Errorf("base kinds = %q, want %q", g, tt.wantBase)
			}
			if g := kinds(rows, 1); g != tt.wantTarget {
				t.Errorf("target kinds = %q, want %q", g, tt.wantTarget)
			}
		})
	}
}

func TestAlignManyFiles(t *testing.T) {
	rows := Align(SplitLines("a: 1\nb: 2"), SplitLines("a: 1\nx: 0\nb: 2"), SplitLines("a: 7"))
	if g := kinds(rows, 0) + "|" + kinds(rows, 1) + "|" + kinds(rows, 2); g != "C.R|=A=|C.." {
		t.Fatalf("got %s", g)
	}
	if !rows[0].Changed() || Align([]string{"a"}, []string{"a"})[0].Changed() {
		t.Fatal("Changed() must report any differing cell")
	}
}

func TestAlignNoTargets(t *testing.T) {
	if g := kinds(Align([]string{"a", "b"}), 0); g != "==" {
		t.Fatalf("got %q", g)
	}
}

func TestAlignMarksChangedRunes(t *testing.T) {
	rows := Align([]string{"k: héllo-1-z"}, []string{"k: héllo-22-z"})
	b, g := rows[0].Cells[0], rows[0].Cells[1]
	if s := string([]rune(b.Text)[b.Spans[0].From:b.Spans[0].To]); s != "1" {
		t.Errorf("base span %q", s)
	}
	if s := string([]rune(g.Text)[g.Spans[0].From:g.Spans[0].To]); s != "22" {
		t.Errorf("target span %q", s)
	}
}

// Whatever the alignment chooses, each column must reproduce its file exactly.
func TestAlignIsLossless(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	file := func() []string {
		out := make([]string, rng.Intn(25))
		for i := range out {
			out[i] = fmt.Sprintf("k%d: %d", rng.Intn(6), rng.Intn(3))
		}
		return out
	}
	for range 3000 {
		files := [][]string{file(), file(), file()}
		rows := Align(files[0], files[1], files[2])
		for c, f := range files {
			next := 0
			for _, r := range rows {
				cell := r.Cells[c]
				if (cell.Kind == Absent) != (cell.Line == 0) {
					t.Fatal("absent cells have no line number")
				}
				if cell.Line == 0 {
					continue
				}
				if cell.Line != next+1 || cell.Text != f[next] {
					t.Fatalf("column %d broken at line %d", c, next+1)
				}
				if c > 0 && (cell.Kind == Same) != (r.Cells[0].Line > 0 && r.Cells[0].Text == cell.Text) {
					t.Fatalf("wrong kind for %q", cell.Text)
				}
				next++
			}
			if next != len(f) {
				t.Fatalf("column %d lost lines", c)
			}
		}
	}
}

func TestAlignHugeRewriteStaysBounded(t *testing.T) {
	a, b := make([]string, 6000), make([]string, 6000)
	for i := range a {
		a[i], b[i] = fmt.Sprintf("a%d: x", i), fmt.Sprintf("b%d: x", i)
	}
	if n := len(Align(a, b)); n != 12000 {
		t.Fatalf("rows = %d", n)
	}
}

func TestUnified(t *testing.T) {
	var base []string
	for i := 1; i <= 20; i++ {
		base = append(base, fmt.Sprintf("k%d: v", i))
	}
	target := append([]string(nil), base...)
	target[1], target[18] = "k2: new", "k19: new"
	sign := map[Kind]string{Same: " ", Removed: "-", Added: "+", Hunk: ""}
	var got []string
	for _, l := range Unified(Align(base, target), 1) {
		got = append(got, sign[l.Kind]+l.Text)
	}
	want := []string{
		"@@ -1,3 +1,3 @@", " k1: v", "-k2: v", "+k2: new", " k3: v",
		"@@ -18,3 +18,3 @@", " k18: v", "-k19: v", "+k19: new", " k20: v",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s", strings.Join(got, "\n"))
	}
	if Unified(Align(base, base), 3) != nil {
		t.Fatal("equal files must give no hunks")
	}
	if l := Unified(Align(nil, []string{"a"}), 3); l[0].Text != "@@ -0,0 +1,1 @@" {
		t.Fatalf("header %q", l[0].Text)
	}
}

func TestCount(t *testing.T) {
	rows := Align(SplitLines("a: 1\nb: 1\nc: 1"), SplitLines("a: 2\nc: 1\nd: 1\ne: 1"))
	if s := Count(rows, 1); s != (Stats{Added: 3, Removed: 2}) {
		t.Fatalf("got %+v", s)
	}
}
