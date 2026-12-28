package comparedomain

import (
	"cmp"
	"slices"
)

// CombinedKey is one key of a list that spans several files. Cells[0] is the old value
// and Cells[1] the new one. Files tells which file each comes from, -1 if there is none.
type CombinedKey struct {
	KeyRow
	Files [2]int
}

// Moved reports whether the key is in another file than before.
func (k CombinedKey) Moved() bool {
	return k.Files[0] >= 0 && k.Files[1] >= 0 && k.Files[0] != k.Files[1]
}

// Changed reports whether the value or the file differs.
func (k CombinedKey) Changed() bool { return k.KeyRow.Changed() || k.Moved() }

// CombineKeys lists the keys of all files alphabetically. before and after hold the
// entries per file. A key keeps its row while it stays in its file. What is left is
// paired across files, as a key that moved. A key that several files define gets
// several rows, so no definition is hidden.
func CombineKeys(before, after [][]Entry) []CombinedKey {
	type place struct {
		file int
		path string
	}
	var rows []CombinedKey
	inFile := map[place]int{}
	for file, entries := range before {
		for _, e := range entries {
			row := CombinedKey{KeyRow: newKeyRow(e.Path, 2), Files: [2]int{file, -1}}
			row.Cells[0] = KeyCell{Kind: Same, Value: e.Value, Line: e.Line}
			inFile[place{file, e.Path}] = len(rows)
			rows = append(rows, row)
		}
	}
	fill := func(i, file int, e Entry) {
		rows[i].Files[1] = file
		rows[i].Cells[1] = KeyCell{Kind: Same, Value: e.Value, Line: e.Line}
	}
	rest := make([][]Entry, len(after))
	for file, entries := range after {
		for _, e := range entries {
			if i, ok := inFile[place{file, e.Path}]; ok {
				fill(i, file, e)
			} else {
				rest[file] = append(rest[file], e)
			}
		}
	}
	unmatched := map[string][]int{}
	for i, r := range rows {
		if r.Files[1] < 0 {
			unmatched[r.Path] = append(unmatched[r.Path], i)
		}
	}
	for file, entries := range rest {
		for _, e := range entries {
			if open := unmatched[e.Path]; len(open) > 0 {
				unmatched[e.Path] = open[1:]
				fill(open[0], file, e)
				continue
			}
			rows = append(rows, CombinedKey{KeyRow: newKeyRow(e.Path, 2), Files: [2]int{-1, -1}})
			fill(len(rows)-1, file, e)
		}
	}
	for _, r := range rows {
		classify(r.Cells)
	}
	slices.SortStableFunc(rows, func(a, b CombinedKey) int { return cmp.Compare(a.Path, b.Path) })
	return rows
}
