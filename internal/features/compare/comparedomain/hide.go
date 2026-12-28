package comparedomain

import (
	"strings"

	"go.yaml.in/yaml/v3"
)

// HiddenValue replaces values. Its length is fixed, so it says nothing about them.
const HiddenValue = "••••••••"

// KeyEnds returns for every line the rune position behind the key it starts with, or 0
// if nothing of the line may be shown. A key counts only if the parser and the lexer
// agree on it and nothing but indentation and list dashes comes before it. Text inside
// values can look like a key, and compact objects can have values in front of one.
func KeyEnds(text string) []int {
	lines := SplitLines(text)
	ends := make([]int, len(lines))
	docs, err := parse(text)
	if err != nil {
		return ends
	}
	tokens := Highlight(text)
	eachNode(docs, func(n *yaml.Node) {
		if n.Kind != yaml.MappingNode {
			return
		}
		for i := 0; i < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind == yaml.ScalarNode && k.Line >= 1 && k.Line <= len(lines) {
				if end := leadingKey(tokens[k.Line-1], []rune(lines[k.Line-1]), k.Column-1); end > 0 {
					ends[k.Line-1] = end
				}
			}
		}
	})
	return ends
}

func leadingKey(tokens []Token, line []rune, start int) int {
	for _, t := range tokens {
		switch {
		case t.Class == ClassKey && t.From == start:
			return t.To
		case t.Class != ClassSymbol || string(line[t.From:t.To]) != "-":
			return 0
		}
	}
	return 0
}

// HideValue returns the line up to keyEnd with everything behind it hidden.
func HideValue(line string, keyEnd int) string {
	if strings.TrimSpace(line) == "" {
		return line
	}
	runes := []rune(line)
	if keyEnd <= 0 || keyEnd > len(runes) {
		return HiddenValue
	}
	key, rest := string(runes[:keyEnd]), strings.TrimSpace(string(runes[keyEnd:]))
	if rest == ":" {
		return key + ":"
	}
	return key + ": " + HiddenValue
}
