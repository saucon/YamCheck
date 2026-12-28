package comparedomain

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Entry is one leaf value of a YAML text.
type Entry struct {
	Path  string
	Value string
	Line  int
}

// Flatten parses a YAML text into its leaf values, in document order. It fails on
// syntax errors and on duplicate keys, where all but one value would silently lose.
func Flatten(text string) ([]Entry, error) {
	docs, err := parse(text)
	if err != nil {
		return nil, err
	}
	for _, d := range docs {
		if tooDeep(d, maxNesting) {
			return nil, errNesting
		}
	}
	var f flattener
	for i, d := range docs {
		prefix := ""
		if len(docs) > 1 {
			prefix = fmt.Sprintf("doc%d:", i+1)
		}
		if err := f.walk(d.Content[0], prefix, ""); err != nil {
			return nil, err
		}
	}
	return f.entries, nil
}

// maxNesting is far beyond real configuration. Paths repeat all outer keys, so deeply
// nested text would otherwise use memory out of proportion to its size.
const maxNesting = 100

var errNesting = fmt.Errorf("nested more than %d levels deep", maxNesting)

func tooDeep(n *yaml.Node, levels int) bool {
	if levels < 0 {
		return true
	}
	return slices.ContainsFunc(n.Content, func(c *yaml.Node) bool { return tooDeep(c, levels-1) })
}

func parse(text string) ([]*yaml.Node, error) {
	dec := yaml.NewDecoder(strings.NewReader(text))
	var docs []*yaml.Node
	for {
		var n yaml.Node
		err := dec.Decode(&n)
		if errors.Is(err, io.EOF) {
			return docs, nil
		}
		if err != nil {
			return nil, fmt.Errorf("invalid YAML: %w", err)
		}
		if len(n.Content) > 0 {
			docs = append(docs, &n)
		}
	}
}

type flattener struct{ entries []Entry }

func (f *flattener) walk(n *yaml.Node, prefix, path string) error {
	switch {
	case n.Kind == yaml.MappingNode && len(n.Content) > 0:
		return f.walkMap(n, prefix, path)
	case n.Kind == yaml.SequenceNode && len(n.Content) > 0:
		for i, c := range n.Content {
			if err := f.walk(c, prefix, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
		return nil
	}
	if path == "" {
		path = "(root)"
	}
	f.entries = append(f.entries, Entry{Path: prefix + path, Value: leafText(n), Line: n.Line})
	return nil
}

func (f *flattener) walkMap(n *yaml.Node, prefix, path string) error {
	seen := make(map[string]int, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := n.Content[i]
		name := keyText(k)
		if first, dup := seen[name]; dup {
			return fmt.Errorf("line %d: duplicate key %s (first on line %d)", k.Line, name, first)
		}
		seen[name] = k.Line
		child := name
		if path != "" && name[0] != '[' {
			child = "." + name
		}
		if err := f.walk(n.Content[i+1], prefix, path+child); err != nil {
			return err
		}
	}
	return nil
}

func keyText(k *yaml.Node) string {
	if k.Kind != yaml.ScalarNode && k.Kind != yaml.AliasNode {
		return fmt.Sprintf("[complex key on line %d]", k.Line)
	}
	s := leafText(k)
	if s[0] == '"' {
		return "[" + s + "]"
	}
	if strings.ContainsAny(s, ".[]\": \n") {
		return "[" + strconv.Quote(s) + "]"
	}
	return s
}

// leafText renders a leaf so that different values never look equal: strings that
// could be mistaken for another type or for YAML syntax are quoted.
func leafText(n *yaml.Node) string {
	switch n.Kind {
	case yaml.AliasNode:
		return "*" + n.Value
	case yaml.MappingNode:
		return "{}"
	case yaml.SequenceNode:
		return "[]"
	}
	switch tag := n.ShortTag(); tag {
	case "!!null":
		return "null"
	case "!!str":
		plain := yaml.Node{Kind: yaml.ScalarNode, Value: n.Value}
		if n.Value == "" || plain.ShortTag() != "!!str" || strings.ContainsAny(n.Value[:1], "\"*{[!") {
			return strconv.Quote(n.Value)
		}
		return n.Value
	case "!!int", "!!float", "!!bool", "!!timestamp", "!!merge":
		return n.Value
	default:
		return tag + " " + strconv.Quote(n.Value)
	}
}

// KeyCell is one file's value for a key.
type KeyCell struct {
	Kind  Kind
	Value string
	Line  int
	Spans []Span
}

// KeyRow is one key across all files; Cells[0] belongs to the base.
type KeyRow struct {
	Path  string
	Cells []KeyCell
}

// Changed reports whether any file differs from the base on this key.
func (r KeyRow) Changed() bool {
	for _, c := range r.Cells {
		if c.Kind != Same {
			return true
		}
	}
	return false
}

// IsNew reports whether the base does not have the key.
func (r KeyRow) IsNew() bool { return r.Cells[0].Kind == Absent }

// RemovedIn returns the columns that miss a key of the base.
func (r KeyRow) RemovedIn() []int {
	var out []int
	for i, c := range r.Cells[1:] {
		if !r.IsNew() && c.Kind == Absent {
			out = append(out, i+1)
		}
	}
	return out
}

// KeyStats counts keys by what happened to them.
type KeyStats struct{ New, Removed, Changed int }

// CountKeys compares column col with the base.
func CountKeys(rows []KeyRow, col int) KeyStats {
	var s KeyStats
	for _, r := range rows {
		switch r.Cells[col].Kind {
		case Added:
			s.New++
		case Changed:
			s.Changed++
		case Absent:
			if !r.IsNew() {
				s.Removed++
			}
		}
	}
	return s
}

// CompareKeys compares files key by key, ignoring order, formatting and comments.
// Base keys come first in base order, followed by keys only other files have.
func CompareKeys(base []Entry, targets ...[]Entry) []KeyRow {
	var rows []KeyRow
	index := map[string]int{}
	for col, entries := range append([][]Entry{base}, targets...) {
		for _, e := range entries {
			i, ok := index[e.Path]
			if !ok {
				i = len(rows)
				index[e.Path] = i
				rows = append(rows, newKeyRow(e.Path, len(targets)+1))
			}
			rows[i].Cells[col] = KeyCell{Kind: Same, Value: e.Value, Line: e.Line}
		}
	}
	for _, r := range rows {
		classify(r.Cells)
	}
	return rows
}

func newKeyRow(path string, n int) KeyRow {
	r := KeyRow{Path: path, Cells: make([]KeyCell, n)}
	for i := range r.Cells {
		r.Cells[i].Kind = Absent
	}
	return r
}

func classify(cells []KeyCell) {
	base := &cells[0]
	hasBase := base.Kind != Absent
	for i := 1; i < len(cells); i++ {
		c := &cells[i]
		switch {
		case !hasBase && c.Kind != Absent:
			c.Kind = Added
		case hasBase && c.Kind == Absent:
			if base.Kind == Same {
				base.Kind = Removed
			}
		case hasBase && c.Value != base.Value:
			var inBase []Span
			inBase, c.Spans = changedWords(base.Value, c.Value)
			c.Kind, base.Kind, base.Spans = Changed, Changed, mergeSpans(base.Spans, inBase)
		}
	}
}
