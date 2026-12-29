package comparedomain

import (
	"fmt"
	"testing"
)

func TestFind(t *testing.T) {
	tests := []struct {
		name, query, text string
		o                 FindOptions
		want              string
	}{
		{"ignores case", "HOST", "host: Host", FindOptions{}, "[{0 4} {6 10}]"},
		{"match case", "Host", "host: Host", FindOptions{MatchCase: true}, "[{6 10}]"},
		{"counts runes", "x", "é日x", FindOptions{}, "[{2 3}]"},
		{"plain text is no pattern", "a.b", "axb a.b", FindOptions{}, "[{4 7}]"},
		{"whole word", "port", "port ports port_a :port", FindOptions{WholeWord: true}, "[{0 4} {19 23}]"},
		{"whole word of symbols", "-", "a-b", FindOptions{WholeWord: true}, "[{1 2}]"},
		{"regex", "[0-9]+", "a1 b22", FindOptions{Regex: true}, "[{1 2} {4 6}]"},
		{"empty matches", "x*", "abc", FindOptions{Regex: true}, "[]"},
		{"limit", "a", "aaaaaaa", FindOptions{}, "[{0 1} {1 2} {2 3} {3 4} {4 5}]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := NewFinder(tt.query, tt.o)
			if err != nil {
				t.Fatal(err)
			}
			if got := fmt.Sprint(f.Find(tt.text, 5)); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
	if _, err := NewFinder("(", FindOptions{Regex: true}); err == nil {
		t.Error("an invalid pattern must be reported")
	}
}
