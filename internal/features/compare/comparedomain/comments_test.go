package comparedomain

import (
	"slices"
	"strings"
	"testing"
)

func TestVisibleHidesOnlyComments(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"own line", "# top\na: 1\n  # indented\nb: 2", "a: 1|b: 2"},
		{"after a value", "a: 1   # why", "a: 1"},
		{"hash inside a value", "a: x#y\nb: 1 # c", "a: x#y|b: 1"},
		{"double quotes", "a: \"x # \\\" # y\" # c", `a: "x # \" # y"`},
		{"single quotes", "a: 'it''s # y' # c", "a: 'it''s # y'"},
		{"apostrophe in plain text", "a: it's # c", "a: it's"},
		{"quotes over two lines", "a: \"x\n  # y\" # c", "a: \"x|  # y\""},
		{"block value", "a: |\n  # keep\n\n  x # keep\n# drop\nb: 1", "a: ||  # keep||  x # keep|b: 1"},
		{"block value in list", "l:\n  - k: >-\n      # keep\n    # drop\n    m: 1", "l:|  - k: >-|      # keep|    m: 1"},
		{"block item in list", "l:\n- |\n  # keep\n# drop\n- 2", "l:|- ||  # keep|- 2"},
		{"block header with comment", "a: | # drop\n  # keep", "a: ||  # keep"},
		{"block at root", "|\n # keep\n", "|| # keep|"},
		{"flow", "a: {\"k\":\"x # y\", l: ['# z', &q \"# w\"]} # c", `a: {"k":"x # y", l: ['# z', &q "# w"]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			comments := FindComments(tt.src)
			if comments == nil && strings.Contains(tt.name+tt.src, "drop") {
				t.Fatal("comments not found")
			}
			lines, _ := Visible(tt.src, comments)
			if g := strings.Join(lines, "|"); g != tt.want {
				t.Errorf("got  %s\nwant %s", g, tt.want)
			}
		})
	}
}

func TestVisibleKeepsOriginalLineNumbers(t *testing.T) {
	src := "# c\na: 1\n# c\nb: 1"
	if _, n := Visible(src, FindComments(src)); !slices.Equal(n, []int{2, 4}) {
		t.Fatalf("got %v", n)
	}
	if lines, n := Visible(src, nil); len(lines) != 4 || !slices.Equal(n, []int{1, 2, 3, 4}) {
		t.Fatalf("without hiding got %v %v", lines, n)
	}
}

func TestFindCommentsReportsRunePosition(t *testing.T) {
	if got := FindComments("a: é # c\nb: 1"); !slices.Equal(got, []int{5, -1}) {
		t.Fatalf("got %v", got)
	}
}

func TestFindCommentsGivesUpWhenUnsure(t *testing.T) {
	for name, src := range map[string]string{
		"no comments":  "a: 1",
		"empty":        "",
		"invalid YAML": "a: [1 # c",
	} {
		if got := FindComments(src); got != nil {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestChangedWords(t *testing.T) {
	long := strings.Repeat("A", 30)
	tests := []struct{ name, a, b, wantA, wantB string }{
		{"whole word", "port: 5432", "port: 6432", "5432", "6432"},
		{"several words", "say red and blue now", "say tan and pink now", "red|blue", "tan|pink"},
		{"inserted word", "a b", "a x b", "", "x "},
		{"host part", "url: cache.internal", "url: cache-2.internal", "", "-2"},
		{"long token shows the exact spot", long + "x" + long, long + "y" + long, "x", "y"},
		{"equal", "a", "a", "", ""},
		{"accents", "é: ü", "é: ö", "ü", "ö"},
	}
	cut := func(s string, spans []Span) string {
		var out []string
		for _, sp := range spans {
			out = append(out, string([]rune(s)[sp.From:sp.To]))
		}
		return strings.Join(out, "|")
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, b := changedWords(tt.a, tt.b)
			if g := cut(tt.a, a); g != tt.wantA {
				t.Errorf("old side %q, want %q", g, tt.wantA)
			}
			if g := cut(tt.b, b); g != tt.wantB {
				t.Errorf("new side %q, want %q", g, tt.wantB)
			}
		})
	}
}

func TestBaseCollectsWordsChangedInAnyFile(t *testing.T) {
	rows := Align([]string{"k: a b c"}, []string{"k: x b c"}, []string{"k: a b y"})
	if got := rows[0].Cells[0].Spans; !slices.Equal(got, []Span{{3, 4}, {7, 8}}) {
		t.Fatalf("got %v", got)
	}
	if got := mergeSpans([]Span{{5, 9}, {1, 3}}, []Span{{2, 6}}); !slices.Equal(got, []Span{{1, 9}}) {
		t.Fatalf("merged %v", got)
	}
}

func TestCompareKeysMarksWords(t *testing.T) {
	a, _ := Flatten("k: red car")
	b, _ := Flatten("k: tan car")
	c := CompareKeys(a, b)[0].Cells
	if !slices.Equal(c[0].Spans, []Span{{0, 3}}) || !slices.Equal(c[1].Spans, []Span{{0, 3}}) {
		t.Fatalf("got %v %v", c[0].Spans, c[1].Spans)
	}
}
