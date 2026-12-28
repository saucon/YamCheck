package comparedomain

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// FindComments returns, per line, the rune position where a comment starts, or -1.
// It returns nil if there are none, or if leaving them out would change any value:
// showing a comment is harmless, hiding part of a secret is not.
func FindComments(text string) []int {
	before, err := Flatten(text)
	if err != nil {
		return nil
	}
	lines := SplitLines(text)
	starts := make([]int, len(lines))
	found := false
	var s commentScanner
	for i, l := range lines {
		starts[i] = s.scan(l)
		if starts[i] >= 0 {
			starts[i] = utf8.RuneCountInString(l[:starts[i]])
			found = true
		}
	}
	if !found {
		return nil
	}
	visible, _ := Visible(text, starts)
	after, err := Flatten(strings.Join(visible, "\n"))
	if err != nil || !slices.Equal(leafSet(before), leafSet(after)) {
		return nil
	}
	return starts
}

// Visible returns the lines of text without the given comments, together with their
// original 1-based line numbers. Lines holding only a comment are left out.
func Visible(text string, comments []int) (lines []string, numbers []int) {
	for i, l := range SplitLines(text) {
		if comments != nil && comments[i] >= 0 {
			l = strings.TrimRight(string([]rune(l)[:comments[i]]), " \t")
			if l == "" {
				continue
			}
		}
		lines = append(lines, l)
		numbers = append(numbers, i+1)
	}
	return lines, numbers
}

// blockHeader matches a line whose value is a block scalar, such as "key: |-".
var blockHeader = regexp.MustCompile(`(?:^|:[ \t]+|-[ \t]+)(?:[&!]\S*[ \t]+)*[|>][-+0-9]{0,2}[ \t]*$`)

// commentScanner tracks the constructs that can span lines and contain a '#'.
type commentScanner struct {
	quote       byte // open quote character, 0 if none
	flow        int  // nesting depth of [] and {}
	block       bool // inside a block scalar
	blockParent int  // block content is indented deeper than this column
}

// scan returns the byte position of the comment in the next line, or -1.
func (s *commentScanner) scan(l string) int {
	if s.block {
		if strings.TrimSpace(l) == "" || indentOf(l) > s.blockParent {
			return -1
		}
		s.block = false
	}
	start := true // a new value may begin here, so a quote would open a string
	for i := 0; i < len(l); i++ {
		c := l[i]
		if s.quote != 0 {
			i = s.inQuote(l, i)
			start = false
			continue
		}
		switch {
		case c == ' ' || c == '\t':
		case c == '#' && (i == 0 || isBlank(l[i-1])):
			s.openBlock(l[:i])
			return i
		case start && (c == '"' || c == '\''):
			s.quote = c
		case start && (c == '&' || c == '!'):
			for i+1 < len(l) && !isBlank(l[i+1]) {
				i++
			}
		default:
			start = s.next(l, i, start)
		}
	}
	s.openBlock(l)
	return -1
}

// inQuote consumes one character of a quoted string and returns its last position.
func (s *commentScanner) inQuote(l string, i int) int {
	switch {
	case s.quote == '"' && l[i] == '\\':
		return i + 1
	case s.quote == '\'' && strings.HasPrefix(l[i:], "''"):
		return i + 1
	case l[i] == s.quote:
		s.quote = 0
	}
	return i
}

// next handles an ordinary character and reports whether a value may begin after it.
func (s *commentScanner) next(l string, i int, start bool) bool {
	separated := i+1 == len(l) || isBlank(l[i+1])
	switch l[i] {
	case '[', '{':
		if start || s.flow > 0 {
			s.flow++
			return true
		}
	case ']', '}':
		s.flow = max(0, s.flow-1)
	case ',':
		return s.flow > 0
	case ':':
		return separated || s.flow > 0
	case '-', '?':
		return start && separated
	}
	return false
}

func (s *commentScanner) openBlock(head string) {
	if s.quote != 0 || s.flow > 0 || !blockHeader.MatchString(head) {
		return
	}
	s.block, s.blockParent = true, -1
	column := indentOf(head)
	rest := head[column:]
	for strings.HasPrefix(rest, "- ") {
		s.blockParent = column
		trimmed := strings.TrimLeft(rest[1:], " ")
		column += len(rest) - len(trimmed)
		rest = trimmed
	}
	if strings.Contains(rest, ":") {
		s.blockParent = column
	}
}

func isBlank(c byte) bool { return c == ' ' || c == '\t' }

func indentOf(l string) int { return len(l) - len(strings.TrimLeft(l, " ")) }
