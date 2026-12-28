package comparevim

import (
	"slices"
	"unicode"
)

// motion is the target of a movement and how an operator uses it.
type motion struct {
	to        int
	lines     bool // operators act on whole lines
	inclusive bool // operators include the target character
	vertical  bool // keeps the remembered column
}

// motion resolves single-key movements.
func (v *Vim) motion(k rune) (motion, bool) {
	n := v.times()
	p := v.cursor
	switch k {
	case 'h':
		return motion{to: max(p-n, v.lineStart(p))}, true
	case 'l', ' ':
		limit := v.lineEnd(p)
		if v.op == 0 {
			limit = max(limit-1, v.lineStart(p))
		}
		return motion{to: min(p+n, limit)}, true
	case 'j', 'k':
		if k == 'k' {
			n = -n
		}
		return motion{to: v.verticalTarget(n), lines: true, vertical: true}, true
	case '0':
		return motion{to: v.lineStart(p)}, true
	case '^':
		return motion{to: v.firstText(p)}, true
	case '$':
		return motion{to: v.lineEnd(v.down(p, n-1))}, true
	case 'G':
		if v.count == 0 {
			return motion{to: v.firstText(len(v.text)), lines: true}, true
		}
		return motion{to: v.lineAt(v.count), lines: true}, true
	case '{', '}':
		for range n {
			p = v.paragraph(p, k == '}')
		}
		return motion{to: p}, true
	case 'w', 'W':
		return v.wordForward(n, k == 'W'), true
	case 'e', 'E':
		for range n {
			p = v.wordEnd(p, k == 'E')
		}
		return motion{to: p, inclusive: true}, true
	case 'b', 'B':
		for range n {
			p = v.wordBack(p, k == 'B')
		}
		return motion{to: p}, true
	case ';', ',':
		if v.findKind == 0 {
			return motion{to: p}, true
		}
		kind := v.findKind
		if k == ',' {
			kind = map[rune]rune{'f': 'F', 'F': 'f', 't': 'T', 'T': 't'}[kind]
		}
		m, ok := v.find(kind, v.findRune, true)
		if !ok {
			m = motion{to: p}
		}
		return m, true
	}
	return motion{}, false
}

func (v *Vim) lineStart(p int) int {
	for p > 0 && v.text[p-1] != '\n' {
		p--
	}
	return p
}

func (v *Vim) lineEnd(p int) int {
	for p < len(v.text) && v.text[p] != '\n' {
		p++
	}
	return p
}

// down returns a position n lines below p, stopping at the last line.
func (v *Vim) down(p, n int) int {
	for ; n > 0; n-- {
		end := v.lineEnd(p)
		if end == len(v.text) {
			break
		}
		p = end + 1
	}
	return p
}

// lineAt returns the first text of the given 1-based line.
func (v *Vim) lineAt(line int) int { return v.firstText(v.down(0, line-1)) }

func (v *Vim) indent(start int) []rune {
	end := start
	for end < len(v.text) && v.text[end] == ' ' {
		end++
	}
	return slices.Clone(v.text[start:end])
}

func (v *Vim) firstText(p int) int {
	start := v.lineStart(p)
	return start + len(v.indent(start))
}

func (v *Vim) vertical(n int) { v.cursor = v.verticalTarget(n) }

func (v *Vim) verticalTarget(n int) int {
	if v.goal < 0 {
		v.goal = v.cursor - v.lineStart(v.cursor)
	}
	start := v.lineStart(v.cursor)
	for ; n < 0 && start > 0; n++ {
		start = v.lineStart(start - 1)
	}
	if n > 0 {
		start = v.lineStart(v.down(start, n))
	}
	end := v.lineEnd(start)
	return min(start+v.goal, max(end-1, start))
}

func (v *Vim) paragraph(p int, forward bool) int {
	p = v.lineStart(p)
	for {
		if forward {
			next := v.down(p, 1)
			if next == p {
				return v.lineEnd(p)
			}
			p = next
		} else {
			if p == 0 {
				return 0
			}
			p = v.lineStart(p - 1)
		}
		if v.lineEnd(p) == p {
			return p
		}
	}
}

// class groups characters: 0 space, 1 word, 2 punctuation. Big words only know
// spaces and everything else.
func (v *Vim) class(p int, big bool) int {
	r := v.text[p]
	switch {
	case unicode.IsSpace(r):
		return 0
	case big, r == '_', unicode.IsLetter(r), unicode.IsDigit(r), unicode.IsMark(r):
		return 1
	}
	return 2
}

func (v *Vim) wordForward(n int, big bool) motion {
	p := v.cursor
	if v.op == 'c' && p < len(v.text) && v.class(p, big) != 0 {
		// Like Vim: changing a word leaves the space behind it alone.
		return motion{to: v.changeEnd(n, big), inclusive: true}
	}
	for i := range n {
		next := v.nextWord(p, big)
		if v.op != 0 && i == n-1 && next > v.lineEnd(p) {
			next = v.lineEnd(p) // the last word of a line does not take the break along
		}
		p = next
	}
	return motion{to: p}
}

func (v *Vim) changeEnd(n int, big bool) int {
	p := v.cursor
	for p+1 < len(v.text) && v.class(p+1, big) == v.class(p, big) {
		p++
	}
	for range n - 1 {
		p = v.wordEnd(p, big)
	}
	return p
}

func (v *Vim) nextWord(p int, big bool) int {
	if p >= len(v.text) {
		return p
	}
	if c := v.class(p, big); c != 0 {
		for p < len(v.text) && v.class(p, big) == c {
			p++
		}
	}
	for start := p; p < len(v.text) && v.class(p, big) == 0; p++ {
		if p > start && v.text[p] == '\n' && v.text[p-1] == '\n' {
			break // an empty line counts as a word
		}
	}
	return p
}

func (v *Vim) wordEnd(p int, big bool) int {
	next := p + 1
	for next < len(v.text) && v.class(next, big) == 0 {
		next++
	}
	if next >= len(v.text) {
		return max(p, len(v.text)-1)
	}
	for next+1 < len(v.text) && v.class(next+1, big) == v.class(next, big) {
		next++
	}
	return next
}

func (v *Vim) wordBack(p int, big bool) int {
	p--
	for p > 0 && v.class(p, big) == 0 {
		p--
	}
	if p <= 0 {
		return 0
	}
	for p > 0 && v.class(p-1, big) == v.class(p, big) {
		p--
	}
	return p
}

// find looks for r on the current line. A repeated till search skips the character
// it already stands next to.
func (v *Vim) find(kind, r rune, repeat bool) (motion, bool) {
	step, till := 1, kind == 't' || kind == 'T'
	if kind == 'F' || kind == 'T' {
		step = -1
	}
	p := v.cursor
	if till && repeat {
		p += step
	}
	for range v.times() {
		p += step
		for p >= 0 && p < len(v.text) && v.text[p] != '\n' && v.text[p] != r {
			p += step
		}
		if p < 0 || p >= len(v.text) || v.text[p] != r {
			return motion{}, false
		}
	}
	if till {
		p -= step
	}
	return motion{to: p, inclusive: step > 0}, true
}

// object returns the range of a text object: w, W or a quoted string.
func (v *Vim) object(k rune, around bool) (from, to int, ok bool) {
	switch k {
	case 'w', 'W':
		return v.wordObject(k == 'W', around)
	case '"', '\'':
		return v.quoteObject(k, around)
	}
	return 0, 0, false
}

func (v *Vim) wordObject(big, around bool) (from, to int, ok bool) {
	start, end := v.lineStart(v.cursor), v.lineEnd(v.cursor)
	if v.cursor >= end {
		return 0, 0, false
	}
	c := v.class(v.cursor, big)
	from, to = v.cursor, v.cursor+1
	for from > start && v.class(from-1, big) == c {
		from--
	}
	for to < end && v.class(to, big) == c {
		to++
	}
	if !around {
		return from, to, true
	}
	wordEnd := to
	for to < end && v.class(to, big) == 0 {
		to++
	}
	for to == wordEnd && from > start && v.class(from-1, big) == 0 {
		from-- // no space behind the word, so take the one in front
	}
	return from, to, true
}

func (v *Vim) quoteObject(q rune, around bool) (from, to int, ok bool) {
	end := v.lineEnd(v.cursor)
	open := -1
	for p := v.lineStart(v.cursor); p < end; p++ {
		if q == '"' && v.text[p] == '\\' {
			p++
			continue
		}
		if v.text[p] != q {
			continue
		}
		if open < 0 {
			open = p
			continue
		}
		if v.cursor <= p {
			if around {
				return open, p + 1, true
			}
			return open + 1, p, true
		}
		open = -1
	}
	return 0, 0, false
}
