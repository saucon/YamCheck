package comparedomain

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

var (
	errJoinRoot   = errors.New("every text needs exactly one document with keys at the top level")
	errJoinUnsafe = errors.New("the result would not carry exactly the same values and comments")
)

// ConflictError lists the keys that keep texts from becoming one.
type ConflictError struct{ Paths []string }

func (e *ConflictError) Error() string {
	const most = 3
	list := strings.Join(e.Paths[:min(len(e.Paths), most)], ", ")
	if more := len(e.Paths) - most; more > 0 {
		list += fmt.Sprintf(" and %d more", more)
	}
	return "defined differently in several texts: " + list
}

// JoinTexts writes several texts as one. Objects with the same path are combined, and a
// key that has the same value everywhere is kept once. Any other shared key is a
// ConflictError, because one value would get lost. The result is parsed again and must
// hold the same values and comments. Empty texts are skipped.
func JoinTexts(texts []string) (string, error) {
	texts = slices.DeleteFunc(slices.Clone(texts), func(t string) bool { return strings.TrimSpace(t) == "" })
	if len(texts) == 0 {
		return "", nil
	}
	var docs []*yaml.Node
	var entries []Entry
	for _, text := range texts {
		e, err := Flatten(text)
		if err != nil {
			return "", err
		}
		d, err := parse(text)
		if err != nil {
			return "", err
		}
		if len(d) != 1 || d[0].Content[0].Kind != yaml.MappingNode {
			return "", errJoinRoot
		}
		docs, entries = append(docs, d[0]), append(entries, e...)
	}
	merged := CheckMerge(texts)
	var j joiner
	for _, f := range merged.Findings {
		switch {
		case f.Kind == InvalidText:
			return "", errors.New(f.Message)
		case f.Kind.Fatal() && (f.Kind != SharedKey || !f.SameValue):
			j.conflicts = append(j.conflicts, f.Path)
		}
	}
	comments, style := collectComments(docs), detectStyle(docs)
	if hasRepeatedAnchor(docs) {
		return "", errors.New("an anchor name is defined more than once")
	}
	for _, d := range docs {
		commentsToKeys(d)
	}
	for _, d := range docs[1:] {
		j.join(docs[0].Content[0], d.Content[0], "")
	}
	if len(j.conflicts) > 0 {
		slices.Sort(j.conflicts)
		return "", &ConflictError{Paths: slices.Compact(j.conflicts)}
	}
	out, err := encode(docs[:1], style)
	if err != nil {
		return "", errJoinUnsafe
	}
	if !strings.HasSuffix(texts[len(texts)-1], "\n") {
		out = strings.TrimSuffix(out, "\n")
	}
	if !joinedSafely(entries, comments, merged, out) {
		return "", errJoinUnsafe
	}
	return out, nil
}

// commentsToKeys moves the comments around a document to its first and last key, so
// that they stay with them.
func commentsToKeys(doc *yaml.Node) {
	root := doc.Content[0]
	if len(root.Content) == 0 {
		return
	}
	first, last := root.Content[0], root.Content[len(root.Content)-2]
	first.HeadComment = joinLines(doc.HeadComment, root.HeadComment, first.HeadComment)
	last.FootComment = joinLines(last.FootComment, root.FootComment, doc.FootComment)
	doc.HeadComment, doc.FootComment, root.HeadComment, root.FootComment = "", "", "", ""
}

func joinLines(blocks ...string) string {
	return strings.Join(slices.DeleteFunc(blocks, func(b string) bool { return b == "" }), "\n")
}

type joiner struct{ conflicts []string }

// join adds the keys of an object to another one.
func (j *joiner) join(into, from *yaml.Node, path string) {
	index := map[string]int{}
	for i := 0; i+1 < len(into.Content); i += 2 {
		index[strings.ToLower(into.Content[i].Value)] = i
	}
	into.Style &^= yaml.FlowStyle
	for i := 0; i+1 < len(from.Content); i += 2 {
		k, v := from.Content[i], from.Content[i+1]
		at, shared := index[strings.ToLower(k.Value)]
		if !shared {
			into.Content = append(into.Content, k, v)
			continue
		}
		kept, value := into.Content[at], into.Content[at+1]
		child := joinPath(path, k.Value)
		switch {
		case kept.Value != k.Value: // the loader sees one key, other programs two
			j.conflicts = append(j.conflicts, child)
		case value.Kind == yaml.MappingNode && v.Kind == yaml.MappingNode:
			keepComments(kept, k, &yaml.Node{HeadComment: v.HeadComment, LineComment: v.LineComment, FootComment: v.FootComment})
			j.join(value, v, child)
		case sameValue(value, v):
			keepComments(kept, k, v)
		default:
			j.conflicts = append(j.conflicts, child)
		}
	}
}

// keepComments puts the comments of dropped nodes above the key that stays.
func keepComments(kept *yaml.Node, dropped ...*yaml.Node) {
	have := commentLines([]*yaml.Node{kept})
	for _, line := range commentLines(dropped) {
		if !slices.Contains(have, line) {
			have = append(have, line)
			kept.HeadComment = joinLines(kept.HeadComment, line)
		}
	}
}

func sameValue(a, b *yaml.Node) bool {
	w := textWalk{budget: maxMergeNodes}
	x, errX := w.render(a, 0)
	y, errY := w.render(b, 0)
	return errX == nil && errY == nil && x == y
}

// joinedSafely reports whether nothing got lost, neither for a reader of the text nor
// for the loader that CheckMerge predicts.
func joinedSafely(entries []Entry, comments []string, before Merge, out string) bool {
	after, err := Flatten(out)
	if err != nil {
		return false
	}
	docs, err := parse(out)
	if err != nil {
		return false
	}
	loaded := CheckMerge([]string{out})
	setting := func(a, b Setting) bool { return a.Path == b.Path && a.Value == b.Value }
	return slices.Equal(slices.Compact(leafSet(entries)), leafSet(after)) &&
		slices.Equal(slices.Compact(comments), slices.Compact(collectComments(docs))) &&
		!loaded.Fails() && loaded.count(SpellingVariant) <= before.count(SpellingVariant) &&
		slices.EqualFunc(before.Settings, loaded.Settings, setting)
}

func (m Merge) count(kind FindingKind) int {
	n := 0
	for _, f := range m.Findings {
		if f.Kind == kind {
			n++
		}
	}
	return n
}
