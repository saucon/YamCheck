package comparedomain

import (
	"fmt"
	"strings"
	"testing"
)

func describeFindings(m Merge) string {
	names := map[FindingKind]string{
		SharedKey: "shared", ShapeConflict: "shape", RepeatedKey: "repeated", InvalidText: "invalid",
		NotAnObject: "root", SpellingVariant: "spelling", EmptyValue: "empty", ExtraDocument: "extra",
	}
	var out []string
	for _, f := range m.Findings {
		s := names[f.Kind] + ":" + f.Path
		for _, p := range f.Places {
			s += fmt.Sprintf("@%d.%d", p.Text, p.Line)
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func describeSettings(m Merge) string {
	var out []string
	for _, s := range m.Settings {
		out = append(out, fmt.Sprintf("%s=%s@%d.%d", s.Path, s.Value, s.Text, s.Line))
	}
	return strings.Join(out, " ")
}

func TestCheckMerge(t *testing.T) {
	tests := []struct {
		name               string
		texts              []string
		findings, settings string
	}{
		{"combines objects", []string{"abc:\n  def: wa", "abc:\n  haha: we"}, "", "abc.def=wa@0.2 abc.haha=we@1.2"},
		{"duplicate leaf", []string{"abc:\n  def: wa", "x: 1\nabc:\n  def: we"}, "shared:abc.def@0.2@1.3", "abc.def=wa@0.2 x=1@1.1"},
		{"all files are named", []string{"a: 1", "a: 1", "a: 1"}, "shared:a@0.1@1.1@2.1", "a=1@0.1"},
		{"all duplicates are found", []string{"a: 1\nb: 1", "b: 2\na: 2"}, "shared:a@0.1@1.2 shared:b@0.2@1.1", "a=1@0.1 b=1@0.2"},
		{"value versus object", []string{"a: 1", "a:\n  b: 2"}, "shape:a@0.1@1.1", "a=1@0.1 a.b=2@1.2"},
		{"lists are one value", []string{"l: [1]", "l: [2]"}, "shared:l@0.1@1.1", "l=[1]@0.1"},
		{"case is ignored across files", []string{"Port: 1", "port: 2"}, "shared:port@0.1@1.1", "port=1@0.1"},
		{"case variants in one file", []string{"Port: 1\nport: 2"}, "spelling:port@0.1@0.2", "port=1@0.1"},
		{"case variants of objects report once", []string{"Db:\n  a: 1\ndb:\n  a: 2"}, "spelling:db@0.1@0.3", "db.a=1@0.2"},
		{"dotted key is nested", []string{"a.b: 1", "a:\n  b: 2"}, "shared:a.b@0.1@1.2", "a.b=1@0.1"},
		{"dotted next to nested", []string{"a.b: 1\na:\n  c: 2"}, "", "a.b=1@0.1 a.c=2@0.3"},
		{"dotted equals nested", []string{"a.b: 1\na:\n  b: 2"}, "spelling:a.b@0.1@0.3", "a.b=1@0.1"},
		{"dotted key wins over nested", []string{"a:\n  b: 2\na.b: 1"}, "spelling:a.b@0.2@0.3", "a.b=1@0.3"},
		{"dotted and nested objects combine", []string{"a.b:\n  c: 1\na:\n  b:\n    d: 2"}, "", "a.b.c=1@0.2 a.b.d=2@0.5"},
		{"value next to dotted object", []string{"a.b: 1\na: 0", "a:\n  c: 1"}, "shape:a@0.2@1.1 spelling:a@0.1@0.2", "a=0@0.2 a.b=1@0.1 a.c=1@1.2"},
		{"capitals win", []string{"port: 1\nPort: 2"}, "spelling:port@0.1@0.2", "port=2@0.2"},
		{"dotted key against value", []string{"a.b: 1", "a: 2"}, "shape:a@0.1@1.1", "a=2@1.1 a.b=1@0.1"},
		{"repeated in one file", []string{"a: 1\nb: 2\na: 3"}, "repeated:a@0.1@0.3", "a=1@0.1 b=2@0.2"},
		{"repeated inside a list", []string{"l:\n  - a: 1\n    a: 2"}, "repeated:l[0].a@0.2@0.3", "l=[{a: 1}]@0.1"},
		{"number and text key repeat", []string{"x:\n  1: a\n  \"1\": b"}, "repeated:x.1@0.2@0.3", "x.1=a@0.2"},
		{"empty values are dropped", []string{"a:\nb: {}\nc: \"\"\nd: []", "a: 1"}, "empty:a@0.1 empty:b@0.2", `a=1@1.1 c=""@0.3 d=[]@0.4`},
		{"object of empties does not clash", []string{"a:\n  x:", "a: 1"}, "empty:a.x@0.2", "a=1@1.1"},
		{"invalid text", []string{"a: [", "b: 1"}, "invalid:@0.0", "b=1@1.1"},
		{"root is a list", []string{"- a"}, "root:@0.1", ""},
		{"root is text", []string{"hello"}, "root:@0.1", ""},
		{"nothing", []string{"", "# only a comment", "~"}, "", ""},
		{"second document", []string{"a: 1\n---\nb: 2"}, "extra:@0.3", "a=1@0.1"},
		{"aliases are expanded", []string{"a: &x\n  k: 1\nb: *x", "b:\n  k: 2"}, "shared:b.k@0.2@1.2", "a.k=1@0.2 b.k=1@0.2"},
		{"merge key does not count as repeated", []string{"a: &x\n  k: 1\n  m: 1\nb:\n  <<: *x\n  k: 2"}, "", "a.k=1@0.2 a.m=1@0.3 b.k=2@0.6 b.m=1@0.3"},
		{"merge key list", []string{"a: &x {k: 1}\nb: &y {k: 2, m: 3}\nc:\n  <<: [*x, *y]"}, "", "a.k=1@0.1 b.k=2@0.2 b.m=3@0.2 c.k=1@0.1 c.m=3@0.2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := CheckMerge(tt.texts)
			if g := describeFindings(m); g != tt.findings {
				t.Errorf("findings\n got %s\nwant %s", g, tt.findings)
			}
			if g := describeSettings(m); g != tt.settings {
				t.Errorf("settings\n got %s\nwant %s", g, tt.settings)
			}
		})
	}
}

func TestMergeFails(t *testing.T) {
	if !CheckMerge([]string{"a: 1", "a: 2"}).Fails() || !CheckMerge([]string{"a: ["}).Fails() {
		t.Error("must fail")
	}
	if CheckMerge([]string{"a: 1\nA: 2\nb:"}).Fails() {
		t.Error("warnings do not stop the service")
	}
}

func TestMergeSaysWhetherDuplicatesAgree(t *testing.T) {
	if !CheckMerge([]string{"a: 1", "a: 1"}).Findings[0].SameValue {
		t.Error("values agree")
	}
	if CheckMerge([]string{"a: 1", "a: \"1\""}).Findings[0].SameValue {
		t.Error("number and text differ")
	}
}

func TestMergeSurvivesHostileAliases(t *testing.T) {
	bomb := "a0: &a0 [x, x]\n"
	for i := 1; i < 40; i++ {
		bomb += fmt.Sprintf("a%d: &a%d [*a%d, *a%d]\n", i, i, i-1, i-1)
	}
	objects := "o0: &o0 {k: 1, l: 1}\n"
	for i := 1; i < 40; i++ {
		objects += fmt.Sprintf("o%d: &o%d {a: *o%d, b: *o%d}\n", i, i, i-1, i-1)
	}
	for _, text := range []string{bomb, objects, "a: &x\n  b: *x", "a: &x\n  <<: *x"} {
		if !CheckMerge([]string{text}).Fails() {
			t.Error("must be refused instead of expanded")
		}
	}
}

func TestCompareSettings(t *testing.T) {
	before := CheckMerge([]string{"gone: 1\nsame: 1\nother: 1", "moved: 1\nboth: 1\nshifted: 1"}).Settings
	after := CheckMerge([]string{"same: 1\nother: 2\nmoved: 1\nshifted: 2", "fresh: 1\nemptied:"}).Settings
	names := map[ChangeKind]string{Missing: "missing", Different: "changed", MovedDifferent: "moved+changed", Fresh: "added", Moved: "moved"}
	var got []string
	for _, c := range CompareSettings(before, after) {
		got = append(got, names[c.Kind]+":"+c.Path)
	}
	if g := strings.Join(got, " "); g != "missing:both missing:gone changed:other moved+changed:shifted moved:moved added:fresh" {
		t.Fatalf("got %s", g)
	}
}
