package comparedomain

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

var errSortUnsafe = errors.New("not sorted: result would not carry exactly the same values and comments")

// SortKeys orders the keys of every object alphabetically, ignoring case, at every
// depth. List order is data and stays as it is. The result is parsed again and must
// hold the same values and comments; otherwise the text is returned unchanged with
// an error. Text that is already sorted is returned byte for byte.
func SortKeys(text string) (string, error) {
	before, err := Flatten(text)
	if err != nil {
		return text, err
	}
	docs, err := parse(text)
	if err != nil {
		return text, err
	}
	comments := collectComments(docs)
	if hasRepeatedAnchor(docs) {
		return text, errors.New("not sorted: an anchor name is defined more than once")
	}
	style := detectStyle(docs)
	changed := false
	for _, d := range docs {
		changed = sortNode(d) || changed
	}
	if !changed {
		return text, nil
	}
	out, err := encode(docs, style)
	if err != nil {
		return text, err
	}
	if !strings.HasSuffix(text, "\n") {
		out = strings.TrimSuffix(out, "\n")
	}
	if err := verifySorted(before, comments, out); err != nil {
		return text, err
	}
	return out, nil
}

func sortNode(n *yaml.Node) bool {
	changed := false
	for _, c := range n.Content {
		changed = sortNode(c) || changed
	}
	if n.Kind != yaml.MappingNode {
		return changed
	}
	pairs := make([][2]*yaml.Node, 0, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		pairs = append(pairs, [2]*yaml.Node{n.Content[i], n.Content[i+1]})
	}
	less := func(i, j int) bool { return keyLess(pairs[i][0].Value, pairs[j][0].Value) }
	if sort.SliceIsSorted(pairs, less) {
		return changed
	}
	sort.SliceStable(pairs, less)
	for i, p := range pairs {
		n.Content[2*i], n.Content[2*i+1] = p[0], p[1]
	}
	return true
}

func keyLess(a, b string) bool {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	if la != lb {
		return la < lb
	}
	return a < b
}

type yamlStyle struct {
	indent   int
	flushSeq bool
}

// detectStyle reads the indentation of the source so sorting does not reformat it.
func detectStyle(docs []*yaml.Node) yamlStyle {
	style := yamlStyle{indent: 0}
	seqSeen := false
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.MappingNode && n.Style&yaml.FlowStyle == 0 {
			for i := 0; i+1 < len(n.Content); i += 2 {
				k, v := n.Content[i], n.Content[i+1]
				if v.Line <= k.Line || len(v.Content) == 0 {
					continue
				}
				step := v.Column - k.Column
				if v.Kind == yaml.SequenceNode && !seqSeen {
					seqSeen, style.flushSeq = true, step == 0
				}
				if style.indent == 0 && step >= 2 && step <= 9 {
					style.indent = step
				}
			}
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	for _, d := range docs {
		walk(d)
	}
	if style.indent == 0 {
		style.indent = 2
	}
	return style
}

func encode(docs []*yaml.Node, style yamlStyle) (string, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(style.indent)
	if style.flushSeq {
		enc.CompactSeqIndent()
	}
	for _, d := range docs {
		if err := enc.Encode(d); err != nil {
			return "", fmt.Errorf("not sorted: %w", err)
		}
	}
	if err := enc.Close(); err != nil {
		return "", fmt.Errorf("not sorted: %w", err)
	}
	return buf.String(), nil
}

func verifySorted(before []Entry, comments []string, out string) error {
	after, err := Flatten(out)
	if err != nil {
		return errSortUnsafe
	}
	docs, err := parse(out)
	if err != nil {
		return errSortUnsafe
	}
	if !slices.Equal(leafSet(before), leafSet(after)) || !slices.Equal(comments, collectComments(docs)) {
		return errSortUnsafe
	}
	return nil
}

func leafSet(entries []Entry) []string {
	set := make([]string, len(entries))
	for i, e := range entries {
		set[i] = e.Path + "\x00" + e.Value
	}
	slices.Sort(set)
	return set
}

func eachNode(nodes []*yaml.Node, visit func(*yaml.Node)) {
	for _, n := range nodes {
		visit(n)
		eachNode(n.Content, visit)
	}
}

func collectComments(docs []*yaml.Node) []string {
	out := commentLines(docs)
	slices.Sort(out)
	return out
}

// commentLines returns the lines of all comments in document order.
func commentLines(nodes []*yaml.Node) []string {
	var out []string
	eachNode(nodes, func(n *yaml.Node) {
		for _, block := range []string{n.HeadComment, n.LineComment, n.FootComment} {
			for _, line := range strings.Split(block, "\n") {
				if line = strings.TrimSpace(line); line != "" {
					out = append(out, line)
				}
			}
		}
	})
	return out
}

func hasRepeatedAnchor(docs []*yaml.Node) bool {
	seen, repeated := map[string]bool{}, false
	eachNode(docs, func(n *yaml.Node) {
		if n.Anchor != "" {
			repeated = repeated || seen[n.Anchor]
			seen[n.Anchor] = true
		}
	})
	return repeated
}
