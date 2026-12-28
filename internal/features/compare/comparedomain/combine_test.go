package comparedomain

import (
	"fmt"
	"strings"
	"testing"
)

func TestCombineKeys(t *testing.T) {
	entries := func(texts ...string) [][]Entry {
		var out [][]Entry
		for _, text := range texts {
			e, err := Flatten(text)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, e)
		}
		return out
	}
	tests := []struct {
		name          string
		before, after [][]Entry
		want          string
	}{
		{"alphabetical over files", entries("b: 1", "a: 1"), entries("b: 1", "a: 1"), "a:== 1>1 b:== 0>0"},
		{"changed, removed, added", entries("a: 1\nb: 1", ""), entries("a: 2", "c: 1"), "a:CC 0>0 b:R. 0>- c:.A ->1"},
		{"moved", entries("a: 1", ""), entries("", "a: 1"), "a:== 0>1 moved"},
		{"moved and changed", entries("a: 1", ""), entries("", "a: 2"), "a:CC 0>1 moved"},
		{"same key in two files", entries("a: 1", "a: 2"), entries("a: 1", "a: 3"), "a:== 0>0 a:CC 1>1"},
		{"second definition added", entries("a: 1", ""), entries("a: 1", "a: 1"), "a:== 0>0 a:.A ->1"},
		{"nothing", nil, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, r := range CombineKeys(tt.before, tt.after) {
				s := fmt.Sprintf("%s:%c%c %d>%d", r.Path, kindCodes[r.Cells[0].Kind], kindCodes[r.Cells[1].Kind], r.Files[0], r.Files[1])
				s = strings.ReplaceAll(s, "-1", "-")
				if r.Moved() {
					s += " moved"
				}
				if r.Changed() != (r.Moved() || !strings.Contains(s, "==")) {
					t.Errorf("%s: Changed() = %v", s, r.Changed())
				}
				got = append(got, s)
			}
			if g := strings.Join(got, " "); g != tt.want {
				t.Errorf("got  %s\nwant %s", g, tt.want)
			}
		})
	}
}
