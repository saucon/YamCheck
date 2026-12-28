package comparedomain

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// This file predicts how a strict loader merges several secrets into one configuration.
// It parses each text with viper and merges the results in order:
//   - objects with the same path are combined; any other shared path is fatal
//   - keys ignore upper and lower case, and "a.b" means b inside a
//   - lists are a single value
//   - empty values and empty objects disappear
//   - only the first YAML document of a text counts
//
// A loader stops at the first problem. Here all of them are reported, with lines.

// FindingKind classifies what CheckMerge reports.
type FindingKind int

const (
	// SharedKey is a value defined in more than one text.
	SharedKey FindingKind = iota
	// ShapeConflict is a path that is a value in one text and an object in another.
	ShapeConflict
	// RepeatedKey is a key written twice in the same object, which is invalid.
	RepeatedKey
	// InvalidText cannot be parsed.
	InvalidText
	// NotAnObject has no keys at the top level.
	NotAnObject
	// SpellingVariant is one path spelled differently in the same text. Only one is
	// used and the rest is lost without an error.
	SpellingVariant
	// EmptyValue is dropped on loading.
	EmptyValue
	// ExtraDocument is content after a "---" that is never read.
	ExtraDocument
)

// Fatal reports whether the configuration cannot be loaded.
func (k FindingKind) Fatal() bool { return k < SpellingVariant }

// Place points to a line of one of the merged texts.
type Place struct {
	Text  int // index of the text
	Line  int // 1-based, 0 if unknown
	Value string
}

// Finding is one problem or remark.
type Finding struct {
	Kind      FindingKind
	Path      string
	Message   string // parser message of InvalidText; can quote the text
	Places    []Place
	SameValue bool // all places hold the same value
}

// Setting is one value of the merged configuration.
type Setting struct {
	Path string
	Place
}

// Merge is the predicted result: settings sorted by path, findings by severity.
type Merge struct {
	Settings []Setting
	Findings []Finding
}

// Fails reports whether loading stops with an error.
func (m Merge) Fails() bool {
	return slices.ContainsFunc(m.Findings, func(f Finding) bool { return f.Kind.Fatal() })
}

// CheckMerge merges the texts in the given order.
func CheckMerge(texts []string) Merge {
	var m Merge
	shared := map[string][]occurrence{}
	for i, text := range texts {
		w := loadText(i, text)
		m.Findings = append(m.Findings, w.findings...)
		for path, found := range w.found {
			shared[path] = append(shared[path], strongest(found))
		}
		m.Settings = append(m.Settings, w.settings...)
	}
	for path, found := range shared {
		objects := 0
		for _, o := range found {
			if o.object {
				objects++
			}
		}
		if len(found) < 2 || objects == len(found) {
			continue
		}
		kind := SharedKey
		if objects > 0 {
			kind = ShapeConflict
		}
		m.Findings = append(m.Findings, newFinding(kind, path, found))
	}
	slices.SortFunc(m.Findings, func(a, b Finding) int {
		if a.Kind != b.Kind {
			return int(a.Kind - b.Kind)
		}
		if a.Path != b.Path {
			return strings.Compare(a.Path, b.Path)
		}
		return a.Places[0].Text - b.Places[0].Text
	})
	// The first text wins, like in the merge up to the point where it fails.
	slices.SortStableFunc(m.Settings, func(a, b Setting) int { return strings.Compare(a.Path, b.Path) })
	m.Settings = slices.CompactFunc(m.Settings, func(a, b Setting) bool { return a.Path == b.Path })
	return m
}

// strongest picks the occurrence that counts for other texts: a value blocks the path
// for everyone, objects can be combined.
func strongest(found []occurrence) occurrence {
	for _, o := range found {
		if !o.object {
			return o
		}
	}
	return found[0]
}

func newFinding(kind FindingKind, path string, found []occurrence) Finding {
	f := Finding{Kind: kind, Path: path, SameValue: true}
	for _, o := range found {
		f.Places = append(f.Places, o.Place)
		f.SameValue = f.SameValue && !o.object && o.Value == found[0].Value
	}
	return f
}

// occurrence is one definition of a path in a text.
type occurrence struct {
	Place
	object bool
	dotted bool // the key was written as "a.b"
}

const (
	// Limits against texts that explode through nested aliases.
	maxMergeNodes = 200_000
	maxMergeDepth = 200
)

var errTooComplex = errors.New("aliases refer to themselves or expand to too much data")

type textWalk struct {
	text     int
	budget   int
	values   int // values seen, including repeated ones
	found    map[string][]occurrence
	settings []Setting
	findings []Finding
}

func loadText(i int, text string) *textWalk {
	w := &textWalk{text: i, budget: maxMergeNodes, found: map[string][]occurrence{}}
	dec := yaml.NewDecoder(strings.NewReader(text))
	var doc, more yaml.Node
	err := dec.Decode(&doc)
	if errors.Is(err, io.EOF) {
		return w
	}
	if err != nil {
		w.report(Finding{Kind: InvalidText, Message: err.Error()}, 0)
		return w
	}
	if err := dec.Decode(&more); !errors.Is(err, io.EOF) {
		line := more.Line
		if len(more.Content) > 0 {
			line = more.Content[0].Line
		}
		w.report(Finding{Kind: ExtraDocument}, line)
	}
	root := doc.Content[0]
	if root.ShortTag() == "!!null" {
		return w
	}
	if root.Kind != yaml.MappingNode {
		w.report(Finding{Kind: NotAnObject}, root.Line)
		return w
	}
	if tooDeep(root, maxNesting) {
		return refuse(i, errNesting)
	}
	w.repeated(root, "")
	if err := w.object(root, "", 0); err != nil {
		return refuse(i, err)
	}
	w.variants()
	return w
}

// refuse drops everything found so far, because expansion stopped half way.
func refuse(i int, err error) *textWalk {
	w := &textWalk{text: i}
	w.report(Finding{Kind: InvalidText, Message: err.Error()}, 0)
	return w
}

func (w *textWalk) report(f Finding, line int) {
	f.Places = append(f.Places, Place{Text: w.text, Line: line})
	w.findings = append(w.findings, f)
}

func joinPath(parent, key string) string {
	if parent == "" {
		return key
	}
	return parent + "." + key
}

// repeated finds keys written twice in the same object, also inside lists.
func (w *textWalk) repeated(n *yaml.Node, path string) {
	switch n.Kind {
	case yaml.SequenceNode:
		for i, c := range n.Content {
			w.repeated(c, fmt.Sprintf("%s[%d]", path, i))
		}
	case yaml.MappingNode:
		seen := map[string][]occurrence{}
		var order []string
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if k.Kind == yaml.ScalarNode {
				if seen[k.Value] == nil {
					order = append(order, k.Value)
				}
				value, _ := w.render(v, 0)
				seen[k.Value] = append(seen[k.Value], occurrence{Place: Place{w.text, k.Line, value}, object: v.Kind == yaml.MappingNode})
			}
			w.repeated(v, joinPath(path, strings.ToLower(k.Value)))
		}
		for _, key := range order {
			if len(seen[key]) > 1 {
				w.findings = append(w.findings, newFinding(RepeatedKey, joinPath(path, strings.ToLower(key)), seen[key]))
			}
		}
	}
}

func resolve(n *yaml.Node) *yaml.Node {
	for n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

// pairs lists keys and values of an object with "<<" expanded. Own keys win over
// merged ones, and the first of a repeated key wins.
func (w *textWalk) pairs(n *yaml.Node, depth int) ([][2]*yaml.Node, error) {
	if w.budget -= len(n.Content) + 1; w.budget < 0 || depth > maxMergeDepth {
		return nil, errTooComplex
	}
	var out [][2]*yaml.Node
	var merged []*yaml.Node
	seen := map[string]bool{}
	add := func(p [2]*yaml.Node) {
		if !seen[p[0].Value] {
			seen[p[0].Value] = true
			out = append(out, p)
		}
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := resolve(n.Content[i]), resolve(n.Content[i+1])
		switch {
		case k.ShortTag() != "!!merge":
			add([2]*yaml.Node{k, v})
		case v.Kind == yaml.SequenceNode:
			merged = append(merged, v.Content...)
		default:
			merged = append(merged, v)
		}
	}
	for _, m := range merged {
		if m = resolve(m); m.Kind != yaml.MappingNode {
			continue
		}
		inherited, err := w.pairs(m, depth+1)
		if err != nil {
			return nil, err
		}
		for _, p := range inherited {
			add(p)
		}
	}
	return out, nil
}

func (w *textWalk) object(n *yaml.Node, path string, depth int) error {
	pairs, err := w.pairs(n, depth)
	if err != nil {
		return err
	}
	for _, p := range w.oneSpelling(pairs, path) {
		if err := w.entry(p[0], p[1], path, depth); err != nil {
			return err
		}
	}
	return nil
}

// oneSpelling reports keys of an object that differ only in case and keeps the one
// that viper keeps: a spelling with capitals replaces the lower case one.
func (w *textWalk) oneSpelling(pairs [][2]*yaml.Node, path string) [][2]*yaml.Node {
	groups := map[string][]occurrence{}
	kept := map[string]int{}
	var out [][2]*yaml.Node
	for _, p := range pairs {
		name := strings.ToLower(p[0].Value)
		value := ""
		if p[1].Kind != yaml.MappingNode {
			value, _ = w.render(p[1], 0)
		}
		groups[name] = append(groups[name], occurrence{Place: Place{w.text, p[0].Line, value}, object: p[1].Kind == yaml.MappingNode})
		i, seen := kept[name]
		switch {
		case !seen:
			kept[name] = len(out)
			out = append(out, p)
		case out[i][0].Value == name:
			out[i] = p
		}
	}
	for name, group := range groups {
		if len(group) > 1 {
			w.findings = append(w.findings, newFinding(SpellingVariant, joinPath(path, name), group))
		}
	}
	return out
}

func (w *textWalk) entry(k, v *yaml.Node, parent string, depth int) error {
	name := strings.ToLower(k.Value)
	path := joinPath(parent, name)
	o := occurrence{Place: Place{Text: w.text, Line: k.Line}, dotted: strings.Contains(name, ".")}
	if v.ShortTag() == "!!null" || v.Kind == yaml.MappingNode && len(v.Content) == 0 {
		w.findings = append(w.findings, newFinding(EmptyValue, path, []occurrence{o}))
		return nil
	}
	before := w.values
	if v.Kind == yaml.MappingNode {
		o.object = true
		if err := w.object(v, path, depth+1); err != nil {
			return err
		}
	} else {
		value, err := w.render(v, 0)
		if err != nil {
			return err
		}
		o.Value = value
		w.values++
		at := slices.IndexFunc(w.settings, func(s Setting) bool { return s.Path == path })
		switch {
		case at < 0:
			w.settings = append(w.settings, Setting{Path: path, Place: o.Place})
		case o.dotted: // viper looks for the longest key first
			w.settings[at].Place = o.Place
		}
	}
	if w.values == before {
		return nil // an object without any value disappears as well
	}
	w.found[path] = append(w.found[path], o)
	for i, r := range name {
		if r == '.' {
			outer := joinPath(parent, name[:i])
			w.found[outer] = append(w.found[outer], occurrence{Place: Place{Text: w.text, Line: k.Line}, object: true})
		}
	}
	return nil
}

// variants reports paths that dotted keys define a second time. Objects are combined,
// but next to a value anything else is lost. Paths inside a reported one are left out.
func (w *textWalk) variants() {
	var paths []string
	for path, found := range w.found {
		if len(found) > 1 && !strongest(found).object {
			paths = append(paths, path)
		}
	}
	slices.Sort(paths)
	last := ""
	for _, path := range paths {
		if last != "" && strings.HasPrefix(path, last+".") {
			continue
		}
		last = path
		w.findings = append(w.findings, newFinding(SpellingVariant, path, w.found[path]))
	}
}

// render writes a value on one line, so that equal text means equal value.
func (w *textWalk) render(n *yaml.Node, depth int) (string, error) {
	if w.budget--; w.budget < 0 || depth > maxMergeDepth {
		return "", errTooComplex
	}
	n = resolve(n)
	if len(n.Content) == 0 {
		return leafText(n), nil
	}
	var parts []string
	if n.Kind == yaml.SequenceNode {
		for _, c := range n.Content {
			s, err := w.render(c, depth+1)
			if err != nil {
				return "", err
			}
			parts = append(parts, s)
		}
		return "[" + strings.Join(parts, ", ") + "]", nil
	}
	pairs, err := w.pairs(n, depth)
	if err != nil {
		return "", err
	}
	for _, p := range pairs {
		s, err := w.render(p[1], depth+1)
		if err != nil {
			return "", err
		}
		parts = append(parts, p[0].Value+": "+s)
	}
	return "{" + strings.Join(parts, ", ") + "}", nil
}

// ChangeKind classifies a difference between two merged configurations.
type ChangeKind int

const (
	// Missing settings existed before and do not anymore.
	Missing ChangeKind = iota
	// Different settings have another value.
	Different
	// MovedDifferent settings have another value and come from another text.
	MovedDifferent
	// Moved settings kept their value but come from another text.
	Moved
	// Fresh settings did not exist before.
	Fresh
)

// SettingChange is one difference. Before is zero for Fresh, After for Missing.
type SettingChange struct {
	Kind          ChangeKind
	Path          string
	Before, After Place
}

// CompareSettings compares two merged configurations, ordered by kind and path.
func CompareSettings(before, after []Setting) []SettingChange {
	var out []SettingChange
	now := map[string]Place{}
	for _, s := range after {
		now[s.Path] = s.Place
	}
	was := map[string]bool{}
	for _, s := range before {
		was[s.Path] = true
		p, ok := now[s.Path]
		switch {
		case !ok:
			out = append(out, SettingChange{Kind: Missing, Path: s.Path, Before: s.Place})
		case p.Value != s.Value && p.Text != s.Text:
			out = append(out, SettingChange{Kind: MovedDifferent, Path: s.Path, Before: s.Place, After: p})
		case p.Value != s.Value:
			out = append(out, SettingChange{Kind: Different, Path: s.Path, Before: s.Place, After: p})
		case p.Text != s.Text:
			out = append(out, SettingChange{Kind: Moved, Path: s.Path, Before: s.Place, After: p})
		}
	}
	for _, s := range after {
		if !was[s.Path] {
			out = append(out, SettingChange{Kind: Fresh, Path: s.Path, After: s.Place})
		}
	}
	slices.SortStableFunc(out, func(a, b SettingChange) int { return int(a.Kind - b.Kind) })
	return out
}
