// Package comparedomain holds the pure comparison logic: line alignment, unified
// output, key-level comparison and key sorting. It performs no I/O.
package comparedomain

import "strings"

// maxEdits bounds time and memory of the diff. Texts further apart than this are
// reported as fully rewritten instead of being matched line by line.
const maxEdits = 2000

// SplitLines splits text the way an editor numbers it: a trailing newline yields a
// last empty line, so its presence or absence stays visible in a comparison.
func SplitLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// pairLines returns, for every line of a, the index of its partner in b or -1.
// Identical lines are matched first; inside each remaining gap, lines holding the
// same YAML key are paired. Partner indexes are strictly increasing.
func pairLines(a, b []string) []int {
	pairs := match(a, b)
	i, j := 0, 0
	for end := 0; end <= len(a); end++ {
		if end < len(a) && pairs[end] < 0 {
			continue
		}
		endB := len(b)
		if end < len(a) {
			endB = pairs[end]
		}
		for k, p := range match(lineKeys(a[i:end]), lineKeys(b[j:endB])) {
			if p >= 0 {
				pairs[i+k] = j + p
			}
		}
		i, j = end+1, endB+1
	}
	return pairs
}

func lineKeys(lines []string) []string {
	keys := make([]string, len(lines))
	for i, l := range lines {
		keys[i] = lineKey(l)
	}
	return keys
}

// lineKey reduces a line to its mapping key. Lines without one share a class, so
// continuation lines of a block value pair up with each other.
func lineKey(line string) string {
	s := strings.TrimSpace(line)
	for strings.HasPrefix(s, "- ") {
		s = strings.TrimLeft(s[2:], " ")
	}
	switch {
	case s == "":
		return "<blank>"
	case s[0] == '#':
		return "<comment>"
	}
	if k, _, ok := strings.Cut(s, ": "); ok {
		return k + ":"
	}
	if strings.HasSuffix(s, ":") {
		return s
	}
	return "<text>"
}

// match returns the longest common subsequence as partner indexes (-1: none).
func match(a, b []string) []int {
	pairs := make([]int, len(a))
	for i := range pairs {
		pairs[i] = -1
	}
	start, endA, endB := 0, len(a), len(b)
	for start < endA && start < endB && a[start] == b[start] {
		pairs[start] = start
		start++
	}
	for endA > start && endB > start && a[endA-1] == b[endB-1] {
		endA--
		endB--
		pairs[endA] = endB
	}
	myers(a[start:endA], b[start:endB], func(x, y int) { pairs[start+x] = start + y })
	return pairs
}

// myers runs the greedy O(ND) diff and reports every matched index pair.
func myers(a, b []string, matched func(x, y int)) {
	n, m := len(a), len(b)
	if n == 0 || m == 0 {
		return
	}
	limit := min(n+m, maxEdits)
	// v[k+limit+1] is the furthest x reached on diagonal k.
	v := make([]int32, 2*limit+3)
	at := func(k int) int { return k + limit + 1 }
	var trace [][]int32
	for d := 0; d <= limit; d++ {
		trace = append(trace, append([]int32(nil), v[at(-d-1):at(d+1)+1]...))
		for k := -d; k <= d; k += 2 {
			x := int(v[at(k-1)]) + 1
			if k == -d || (k != d && v[at(k-1)] < v[at(k+1)]) {
				x = int(v[at(k+1)])
			}
			for x < n && x-k < m && a[x] == b[x-k] {
				x++
			}
			v[at(k)] = int32(x) // #nosec G115 -- x is a line index, bounded by the input size limit
			if x >= n && x-k >= m {
				backtrack(trace, n, m, matched)
				return
			}
		}
	}
}

func backtrack(trace [][]int32, x, y int, matched func(x, y int)) {
	for d := len(trace) - 1; d >= 0; d-- {
		// trace[d] covers diagonals -d-1..d+1.
		prev := func(k int) int { return int(trace[d][k+d+1]) }
		k := x - y
		from := k - 1
		if k == -d || (k != d && prev(k-1) < prev(k+1)) {
			from = k + 1
		}
		prevX := prev(from)
		prevY := prevX - from
		for x > 0 && y > 0 && x > prevX && y > prevY {
			x--
			y--
			matched(x, y)
		}
		x, y = prevX, prevY
	}
}
