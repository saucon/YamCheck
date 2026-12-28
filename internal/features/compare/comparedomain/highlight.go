package comparedomain

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// Class is the syntactic role of a piece of YAML, used to color it.
type Class int

const (
	// ClassString is text, quoted or not.
	ClassString Class = iota
	// ClassKey is an object key.
	ClassKey
	// ClassNumber is a number or date.
	ClassNumber
	// ClassConstant is true, false or null.
	ClassConstant
	// ClassComment is a comment.
	ClassComment
	// ClassSymbol is punctuation.
	ClassSymbol
	// ClassReference is an anchor, alias or tag.
	ClassReference
)

// Token is a colored rune range of a line.
type Token struct {
	Span
	Class Class
}

// Highlight splits every line into tokens. It works line by line and never fails, so
// text that is being typed is colored as well as possible.
func Highlight(text string) [][]Token {
	lines := SplitLines(text)
	out := make([][]Token, len(lines))
	var s commentScanner
	for i, l := range lines {
		inBlock := s.block && (strings.TrimSpace(l) == "" || indentOf(l) > s.blockParent)
		lx := lexer{line: l, end: len(l), quote: s.quote, flow: s.flow}
		comment := s.scan(l)
		if inBlock {
			lx.emit(0, len(l), ClassString)
			out[i] = lx.tokens
			continue
		}
		if comment >= 0 {
			lx.end = comment
		}
		lx.run()
		if comment >= 0 {
			lx.emit(comment, len(l), ClassComment)
		}
		out[i] = lx.tokens
	}
	return out
}

// HighlightValue classifies a value as Flatten prints it.
func HighlightValue(value string) Class {
	n := yaml.Node{Kind: yaml.ScalarNode, Value: value}
	switch n.ShortTag() {
	case "!!int", "!!float", "!!timestamp":
		return ClassNumber
	case "!!bool", "!!null":
		if value != "" {
			return ClassConstant
		}
	}
	return ClassString
}

var blockIndicator = regexp.MustCompile(`^[|>][-+0-9]{0,2}[ \t]*$`)

// lexer splits one line. Positions are bytes until emit converts them to runes.
type lexer struct {
	line   string
	end    int // the code ends here, a comment may follow
	quote  byte
	flow   int
	tokens []Token

	bytes, runes int // conversion progress
}

func (lx *lexer) emit(from, to int, class Class) {
	if from >= to {
		return
	}
	at := func(b int) int {
		lx.runes += utf8.RuneCountInString(lx.line[lx.bytes:b])
		lx.bytes = b
		return lx.runes
	}
	start := at(from)
	lx.tokens = append(lx.tokens, Token{Span{start, at(to)}, class})
}

func (lx *lexer) run() {
	i := 0
	if lx.quote != 0 {
		i = lx.closeQuote(0, lx.quote)
		lx.emit(0, i, ClassString)
	}
	if code := lx.line[:lx.end]; i > 0 {
		// The line starts inside a quoted text, so it cannot be a document marker.
	} else if code == "---" || code == "..." || strings.HasPrefix(code, "--- ") {
		lx.emit(0, 3, ClassSymbol)
		i = 3
	}
	start := true // a new value may begin here
	for i < lx.end {
		if isBlank(lx.line[i]) {
			i++
			continue
		}
		i, start = lx.token(i, start)
	}
}

// token emits the token at i and returns the next position and whether another value
// may begin there.
func (lx *lexer) token(i int, start bool) (next int, value bool) {
	c := lx.line[i]
	switch {
	case start && (c == '-' || c == '?') && lx.separated(i):
		lx.emit(i, i+1, ClassSymbol)
		return i + 1, true
	case c == ':', c == ',' && lx.flow > 0:
		lx.emit(i, i+1, ClassSymbol)
		return i + 1, true
	case (c == '[' || c == '{') && (start || lx.flow > 0):
		lx.flow++
		lx.emit(i, i+1, ClassSymbol)
		return i + 1, true
	case (c == ']' || c == '}') && lx.flow > 0:
		lx.flow--
		lx.emit(i, i+1, ClassSymbol)
		return i + 1, false
	case start && (c == '"' || c == '\''):
		end := lx.closeQuote(i+1, c)
		class := ClassString
		if strings.HasPrefix(strings.TrimLeft(lx.line[end:lx.end], " \t"), ":") {
			class = ClassKey
		}
		lx.emit(i, end, class)
		return end, false
	case start && (c == '&' || c == '*' || c == '!'):
		end := i + 1
		for end < lx.end && !isBlank(lx.line[end]) && (lx.flow == 0 || !strings.ContainsRune(",]}", rune(lx.line[end]))) {
			end++
		}
		lx.emit(i, end, ClassReference)
		return end, true
	case start && blockIndicator.MatchString(lx.line[i:lx.end]):
		end := i + len(strings.TrimRight(lx.line[i:lx.end], " \t"))
		lx.emit(i, end, ClassSymbol)
		return lx.end, false
	}
	return lx.plain(i), false
}

func (lx *lexer) separated(i int) bool { return i+1 >= lx.end || isBlank(lx.line[i+1]) }

// closeQuote returns the position behind the closing quote, or the end of the code.
func (lx *lexer) closeQuote(i int, quote byte) int {
	s := commentScanner{quote: quote}
	for ; i < lx.end; i++ {
		i = s.inQuote(lx.line, i)
		if s.quote == 0 {
			return i + 1
		}
	}
	return lx.end
}

func (lx *lexer) plain(i int) int {
	end := i + 1
	for ; end < lx.end; end++ {
		c := lx.line[end]
		if c == ':' && lx.separated(end) || lx.flow > 0 && strings.IndexByte(",]}", c) >= 0 {
			break
		}
	}
	text := strings.TrimRight(lx.line[i:end], " \t")
	class := HighlightValue(text)
	if end < lx.end && lx.line[end] == ':' {
		class = ClassKey
	}
	lx.emit(i, i+len(text), class)
	return end
}
