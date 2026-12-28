package comparedomain

import (
	"strings"
	"testing"
)

func hideAll(text string) string {
	keys := KeyLines(text)
	var out []string
	for i, l := range SplitLines(text) {
		out = append(out, strings.ReplaceAll(HideValue(l, keys[i]), HiddenValue, "*"))
	}
	return strings.Join(out, "|")
}

func TestHideValue(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"keys stay", "db:\n  host: h\n\nport: 1", "db:|  host: *||port: *"},
		{"list items", "l:\n  - x\n  - k: v", "l:|*|  - k: *"},
		{"comments", "# note: x\na: 1 # y", "*|a: *"},
		{"block text that looks like a key", "a: |\n  user: x\n  end:", "a: *|*|*"},
		{"value over several lines", "a: \"x\n  b: y\"", "a: *|*"},
		{"flow object", "a: {b: x, c: y}", "a: *"},
		{"invalid YAML hides all", "a: [x\nb: y", "*|*"},
		{"plain text", "word", "*"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hideAll(tt.src); got != tt.want {
				t.Errorf("got %s want %s", got, tt.want)
			}
		})
	}
}
