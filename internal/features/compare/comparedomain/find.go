package comparedomain

import (
	"regexp"
	"unicode"
	"unicode/utf8"
)

// FindOptions are the switches of a text search.
type FindOptions struct {
	MatchCase bool
	WholeWord bool
	Regex     bool
}

// Finder searches texts for a query.
type Finder struct {
	pattern   *regexp.Regexp
	wholeWord bool
}

// NewFinder prepares a search. It fails only on an invalid regular expression.
func NewFinder(query string, o FindOptions) (*Finder, error) {
	if !o.Regex {
		query = regexp.QuoteMeta(query)
	}
	flags := "(?m)"
	if !o.MatchCase {
		flags = "(?mi)"
	}
	pattern, err := regexp.Compile(flags + query)
	if err != nil {
		return nil, err
	}
	return &Finder{pattern: pattern, wholeWord: o.WholeWord}, nil
}

// Find returns up to limit matches as rune ranges, in order. Empty matches are left out.
func (f *Finder) Find(text string, limit int) []Span {
	var out []Span
	at, runes := 0, 0 // the same position in bytes and runes
	advance := func(to int) int {
		runes += utf8.RuneCountInString(text[at:to])
		at = to
		return runes
	}
	for _, m := range f.pattern.FindAllStringIndex(text, -1) {
		if len(out) >= limit {
			break
		}
		if m[0] == m[1] || f.wholeWord && (insideWord(text, m[0]) || insideWord(text, m[1])) {
			continue
		}
		from := advance(m[0])
		out = append(out, Span{From: from, To: advance(m[1])})
	}
	return out
}

// insideWord reports whether the characters on both sides of a position belong to one word.
func insideWord(text string, at int) bool {
	before, _ := utf8.DecodeLastRuneInString(text[:at])
	after, _ := utf8.DecodeRuneInString(text[at:])
	return at > 0 && at < len(text) && isWordRune(before) && isWordRune(after)
}

func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}
