package comparedomain

import (
	"strings"

	"go.yaml.in/yaml/v3"
)

// HiddenValue replaces values. Its length is fixed, so it says nothing about them.
const HiddenValue = "••••••••"

// KeyLines tells for every line whether an object key starts on it. Only the parser
// decides: text inside a value can look like a key and still be secret. For invalid
// YAML no line counts as holding a key.
func KeyLines(text string) []bool {
	keys := make([]bool, len(SplitLines(text)))
	docs, err := parse(text)
	if err != nil {
		return keys
	}
	eachNode(docs, func(n *yaml.Node) {
		if n.Kind != yaml.MappingNode {
			return
		}
		for i := 0; i < len(n.Content); i += 2 {
			if line := n.Content[i].Line; line >= 1 && line <= len(keys) {
				keys[line-1] = true
			}
		}
	})
	return keys
}

// HideValue returns the line with everything but its first key hidden.
func HideValue(line string, hasKey bool) string {
	if strings.TrimSpace(line) == "" {
		return line
	}
	if hasKey {
		if k, _, ok := strings.Cut(line, ": "); ok {
			return k + ": " + HiddenValue
		}
		if strings.HasSuffix(line, ":") {
			return line
		}
	}
	return HiddenValue
}
