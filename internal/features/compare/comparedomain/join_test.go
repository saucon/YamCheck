package comparedomain

import (
	"errors"
	"strings"
	"testing"
)

func TestJoinTexts(t *testing.T) {
	tests := []struct {
		name  string
		texts []string
		want  string
	}{
		{"different keys", []string{"a: 1\n", "b: 2\n"}, "a: 1\nb: 2\n"},
		{"shared object", []string{"db:\n  host: x\nz: 1\n", "db:\n  port: 1\n"}, "db:\n  host: x\n  port: 1\nz: 1\n"},
		{"same value once", []string{"a: 1\nb: [1, 2]", "b: [1, 2]\nc: 3"}, "a: 1\nb: [1, 2]\nc: 3"},
		{"comments", []string{"# one\na: 1 # tail\n", "# two\nb: 2\n"}, "# one\na: 1 # tail\n# two\nb: 2\n"},
		{"comments of a key kept once", []string{"# one\na: 1\n", "# two\na: 1\n"}, "# one\n# two\na: 1\n"},
		{"block text", []string{"pem: |\n  A\n  B\n", "b: \"1\"\n"}, "pem: |\n  A\n  B\nb: \"1\"\n"},
		{"flow object", []string{"{a: 1}", "b: 2"}, "a: 1\nb: 2"},
		{"anchors", []string{"x: &x\n  p: 1\ny: *x\n", "b: 2\n"}, "x: &x\n  p: 1\ny: *x\nb: 2\n"},
		{"empty text", []string{"", "a: 1\n", "\n"}, "a: 1\n"},
		{"nothing", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := JoinTexts(tt.texts)
			if err != nil || got != tt.want {
				t.Errorf("got %q (%v)\nwant %q", got, err, tt.want)
			}
		})
	}
}

func TestJoinTextsNamesConflicts(t *testing.T) {
	for name, tt := range map[string]struct {
		texts []string
		want  string
	}{
		"other value":    {[]string{"db:\n  host: a", "db:\n  host: b"}, "db.host"},
		"other type":     {[]string{"a: 1", "a: \"1\""}, "a"},
		"other shape":    {[]string{"a: 1", "a:\n  b: 1"}, "a"},
		"other spelling": {[]string{"Port: 1", "port: 1"}, "port"},
		"empty value":    {[]string{"a:", "a: 1"}, "a"},
		"dotted key":     {[]string{"a.b: 1", "a:\n  b: 2"}, "a.b"},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := JoinTexts(tt.texts)
			var conflict *ConflictError
			if !errors.As(err, &conflict) || strings.Join(conflict.Paths, " ") != tt.want || out != "" {
				t.Errorf("got %q, %v", out, err)
			}
		})
	}
}

func TestJoinTextsRefuses(t *testing.T) {
	for name, texts := range map[string][]string{
		"invalid":          {"a: [", "b: 1"},
		"list":             {"- a", "b: 1"},
		"second document":  {"a: 1\n---\nc: 1", "b: 1"},
		"only a comment":   {"# note", "b: 1"},
		"same anchor name": {"a: &x 1", "b: &x 2"},
	} {
		t.Run(name, func(t *testing.T) {
			if out, err := JoinTexts(texts); err == nil || out != "" {
				t.Errorf("got %q", out)
			}
		})
	}
}
