package comparedomain

import (
	"strings"
	"testing"
)

func hideAll(text string) string {
	keys := KeyEnds(text)
	var out []string
	for i, l := range SplitLines(text) {
		out = append(out, strings.ReplaceAll(HideValue(l, keys[i]), HiddenValue, "*"))
	}
	return strings.Join(out, "|")
}

func TestHideValue(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"keys stay", "db:\n  host: h\n\nport: 1", "db:|  host: *||port: *"},
		{"list items", "l:\n  - x\n  - k: v\n  - - n: v", "l:|*|  - k: *|  - - n: *"},
		{"comments", "# note: x\na: 1 # y\nb: # z\n  c: 1", "*|a: *|b: *|  c: *"},
		{"block text that looks like a key", "a: |\n  user: x\n  end:", "a: *|*|*"},
		{"value over several lines", "a: \"x\n  b: y\"", "a: *|*"},
		{"flow object", "a: {b: x, c: y}", "a: *"},
		{"quoted and accented keys", "\"a: b\": x\né: y", "\"a: b\": *|é: *"},
		{"invalid YAML hides all", "a: [x\nb: y", "*|*"},
		{"plain text", "word", "*"},
		{"compact JSON", `{"password":"hunter2", "url": "x"}`, "*"},
		{"text with a colon in compact JSON", `{"dsn":"u:pw@h?o=a: b"}`, "*"},
		{"second line of a flow list", "l: [a,\n  bob, {k: v}]", "l: *|*"},
		{"object over several lines", "{\"a\": x,\n  \"b\": y}", "*|  \"b\": *"},
		{"value in front of a key", "l: [\n  x, k: v]", "l: *|*"},
		{"tagged key", "!!str a: x", "*"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hideAll(tt.src); got != tt.want {
				t.Errorf("got %s want %s", got, tt.want)
			}
		})
	}
}

// Whatever the text looks like, no part of a value may survive.
func TestHideValueNeverShowsValues(t *testing.T) {
	parts := []string{"k", ": ", ":", "\"", "'", ", ", "{", "}", "[", "]", "\n", "\n  ", "- ", "# ", "SECRET", "\"SECRET\"", "|", "&a ", "é"}
	seed := uint32(11)
	for range 60_000 {
		var b strings.Builder
		for range 12 {
			seed = seed*1664525 + 1013904223
			b.WriteString(parts[int(seed>>16)%len(parts)])
		}
		src := b.String()
		entries, err := Flatten(src)
		if err != nil {
			continue
		}
		keyed := false // SECRET as part of a key is shown on purpose
		for _, e := range entries {
			keyed = keyed || strings.Contains(e.Path, "SECRET")
		}
		if !keyed && strings.Contains(hideAll(src), "SECRET") && !strings.Contains(keyNames(src), "SECRET") {
			t.Fatalf("%q shows %q", src, hideAll(src))
		}
	}
}

func keyNames(src string) string {
	var b strings.Builder
	for i, tokens := range Highlight(src) {
		for _, tok := range tokens {
			if tok.Class == ClassKey {
				b.WriteString(string([]rune(SplitLines(src)[i])[tok.From:tok.To]) + " ")
			}
		}
	}
	return b.String()
}
