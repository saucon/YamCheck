package comparedomain

import (
	"fmt"
	"strings"
	"testing"
)

func TestFlatten(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"empty", "", ""},
		{"nested", "db:\n  host: h\n  port: 5432", "db.host=h db.port=5432"},
		{"list", "a: [x, y]", "a[0]=x a[1]=y"},
		{"string versus number", "a: \"1\"\nb: 1", `a="1" b=1`},
		{"empty containers", "a: {}\nb: []", "a={} b=[]"},
		{"dotted key", "a.b: 1", `["a.b"]=1`},
		{"alias is not expanded", "a: &x\n  k: 1\nb: *x", "a.k=1 b=*x"},
		{"plain text", "hello", "(root)=hello"},
		{"multi document", "a: 1\n---\na: 2", "doc1:a=1 doc2:a=2"},
		{"null", "a:", "a=null"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entries, err := Flatten(tt.src)
			if err != nil {
				t.Fatal(err)
			}
			var out []string
			for _, e := range entries {
				out = append(out, e.Path+"="+e.Value)
			}
			if g := strings.Join(out, " "); g != tt.want {
				t.Errorf("got %s want %s", g, tt.want)
			}
		})
	}
}

func TestFlattenErrors(t *testing.T) {
	if _, err := Flatten("a: [1"); err == nil {
		t.Error("syntax error must be reported")
	}
	_, err := Flatten("a: 1\nb:\n  c: 1\n  c: 2")
	if err == nil || !strings.Contains(err.Error(), "line 4") {
		t.Errorf("duplicate key must be reported with its line, got %v", err)
	}
	if _, err := Flatten("l:\n  - a: 1\n    a: 2"); err == nil {
		t.Error("duplicate key inside a list must be reported")
	}
}

func TestCompareKeys(t *testing.T) {
	base, _ := Flatten("a: 1\nb: 2\nc: 3")
	target, _ := Flatten("c: 3\nd: 4\na: 9")
	var got []string
	for _, r := range CompareKeys(base, target) {
		got = append(got, r.Path+":"+string(kindCodes[r.Cells[0].Kind])+string(kindCodes[r.Cells[1].Kind]))
	}
	if g := strings.Join(got, " "); g != "a:CC b:R. c:== d:.A" {
		t.Fatalf("got %s", g)
	}
}

func TestSortKeys(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"recursive", "b: 1\na:\n  z: 1\n  y: 2\n", "a:\n  y: 2\n  z: 1\nb: 1\n"},
		{"case insensitive", "b: 1\nC: 2\nA: 3\n", "A: 3\nb: 1\nC: 2\n"},
		{"list order kept, items sorted", "l:\n  - b: 1\n    a: 2\n  - 3\n", "l:\n  - a: 2\n    b: 1\n  - 3\n"},
		{"flush list style kept", "m:\n- b\n- a\nl: 1\n", "l: 1\nm:\n- b\n- a\n"},
		{"comments travel with key", "# about b\nb: 1 # tail\n# about a\na: 2\n", "# about a\na: 2\n# about b\nb: 1 # tail\n"},
		{"quoting kept", "b: \"1\"\na: '2'\n", "a: '2'\nb: \"1\"\n"},
		{"block scalar kept", "b: |\n  l1\n  l2\na: 1\n", "a: 1\nb: |\n  l1\n  l2\n"},
		{"indent kept", "b:\n    d: 1\n    c: 2\n", "b:\n    c: 2\n    d: 1\n"},
		{"no trailing newline kept", "b: 1\na: 2", "a: 2\nb: 1"},
		{"multi document", "b: 1\na: 1\n---\nd: 1\nc: 1\n", "a: 1\nb: 1\n---\nc: 1\nd: 1\n"},
		{"empty", "", ""},
		{"sorted text is untouched", "a:   1\n\n\nb: 2\n", "a:   1\n\n\nb: 2\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SortKeys(tt.src)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestSortKeysRefusesUnsafeInput(t *testing.T) {
	for name, src := range map[string]string{
		"syntax error":        "a: [1",
		"duplicate key":       "b: 1\nb: 2",
		"alias before anchor": "z: &x 1\na: *x\n",
	} {
		if got, err := SortKeys(src); err == nil || got != src {
			t.Errorf("%s: must fail and return the text unchanged, got %q, %v", name, got, err)
		}
	}
}

func TestSortKeysKeepsLongValues(t *testing.T) {
	long := strings.Repeat("word ", 200) + "end"
	got, err := SortKeys("b: " + long + "\na: 1\n")
	if err != nil || got != "a: 1\nb: "+long+"\n" {
		t.Fatalf("long value was rewritten: %v", err)
	}
}

func TestDeepNestingIsRefused(t *testing.T) {
	deep := strings.Repeat("[", 5000) + strings.Repeat("]", 5000)
	if _, err := Flatten("a: " + deep); err == nil || !strings.Contains(err.Error(), "levels deep") {
		t.Errorf("got %v", err)
	}
	if !CheckMerge([]string{"a: " + deep}).Fails() {
		t.Error("the merge check must refuse it as well")
	}
	if _, err := Flatten("a: " + strings.Repeat("[", 60) + strings.Repeat("]", 60)); err != nil {
		t.Errorf("60 levels are fine: %v", err)
	}
}

func TestNewAndRemovedKeys(t *testing.T) {
	flatten := func(text string) []Entry {
		e, err := Flatten(text)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	rows := CompareKeys(flatten("a: 1\nb: 1\nc: 1"), flatten("a: 1\nb: 2\nd: 1"), flatten("a: 1\nc: 1"))
	var got []string
	for _, r := range rows {
		got = append(got, fmt.Sprintf("%s %v %v", r.Path, r.IsNew(), r.RemovedIn()))
	}
	if g := strings.Join(got, " "); g != "a false [] b false [2] c false [1] d true []" {
		t.Errorf("got %s", g)
	}
	if s := CountKeys(rows, 1); s != (KeyStats{New: 1, Removed: 1, Changed: 1}) {
		t.Errorf("first version %+v", s)
	}
	if s := CountKeys(rows, 2); s != (KeyStats{Removed: 1}) {
		t.Errorf("second version %+v", s)
	}
}
