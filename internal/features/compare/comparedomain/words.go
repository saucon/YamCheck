package comparedomain

import (
	"slices"
	"unicode"
)

// longWord is the length from which a replaced word, such as a key or certificate, is
// narrowed to the characters that differ.
const longWord = 16

// Span is a half-open rune range [From,To) within a line.
type Span struct{ From, To int }

// changedWords returns the words that differ between two versions of a line.
func changedWords(a, b string) (inA, inB []Span) {
	wordsA, startA := splitWords(a)
	wordsB, startB := splitWords(b)
	pairs := match(wordsA, wordsB)
	i, j := 0, 0
	for end := 0; end <= len(wordsA); end++ {
		endB := len(wordsB)
		if end < len(wordsA) {
			if pairs[end] < 0 {
				continue
			}
			endB = pairs[end]
		}
		x, y := Span{startA[i], startA[end]}, Span{startB[j], startB[endB]}
		if end-i == 1 && endB-j == 1 && min(x.To-x.From, y.To-y.From) >= longWord {
			x, y = narrow(wordsA[i], wordsB[j], x.From, y.From)
		}
		if x.From < x.To {
			inA = append(inA, x)
		}
		if y.From < y.To {
			inB = append(inB, y)
		}
		if end < len(wordsA) {
			i, j = end+1, endB+1
		}
	}
	return inA, inB
}

// splitWords cuts a line into words and single other characters. starts holds the
// rune position of every piece, plus the end of the line.
func splitWords(line string) (words []string, starts []int) {
	runes := []rune(line)
	inWord := func(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) }
	for i := 0; i < len(runes); {
		end := i + 1
		for inWord(runes[i]) && end < len(runes) && inWord(runes[end]) {
			end++
		}
		words = append(words, string(runes[i:end]))
		starts = append(starts, i)
		i = end
	}
	return words, append(starts, len(runes))
}

// narrow strips the common beginning and end of two words located at atA and atB.
func narrow(a, b string, atA, atB int) (Span, Span) {
	x, y := []rune(a), []rune(b)
	start, endX, endY := 0, len(x), len(y)
	for start < endX && start < endY && x[start] == y[start] {
		start++
	}
	for endX > start && endY > start && x[endX-1] == y[endY-1] {
		endX--
		endY--
	}
	return Span{atA + start, atA + endX}, Span{atB + start, atB + endY}
}

// mergeSpans joins two span lists into one that is ordered and free of overlaps.
func mergeSpans(a, b []Span) []Span {
	all := slices.Concat(a, b)
	slices.SortFunc(all, func(x, y Span) int { return x.From - y.From })
	var out []Span
	for _, s := range all {
		if n := len(out); n > 0 && s.From <= out[n-1].To {
			out[n-1].To = max(out[n-1].To, s.To)
			continue
		}
		out = append(out, s)
	}
	return out
}
