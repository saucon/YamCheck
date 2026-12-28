// Package comparevim implements a small set of Vim commands on plain text. It is pure
// logic: the caller feeds keys and shows the resulting text and selection.
package comparevim

import "slices"

// Mode is the current input mode.
type Mode int

const (
	// Normal interprets keys as commands.
	Normal Mode = iota
	// Insert types text.
	Insert
	// Visual selects characters.
	Visual
	// VisualLine selects whole lines.
	VisualLine
)

func (m Mode) String() string {
	return [...]string{"NORMAL", "INSERT", "VISUAL", "VISUAL LINE"}[m]
}

// Esc is the rune of the Escape key.
const Esc = '\x1b'

const (
	halfPage    = 15
	indentWidth = 2
	// History limits bound the memory held by old versions of a text.
	maxHistory      = 500
	maxHistoryRunes = 4 << 20
)

// Key is one key press outside insert mode.
type Key struct {
	Rune rune
	Ctrl bool
}

// Register holds the last yanked or deleted text. It lives in the app only and never
// reaches the system clipboard.
type Register struct {
	text  []rune
	lines bool // whole lines, stored without the last line break
}

type snapshot struct {
	text   []rune
	cursor int
}

// Vim is the editing state of one text.
type Vim struct {
	reg            *Register
	mode           Mode
	text           []rune
	cursor, anchor int
	goal           int // column that vertical movement aims for, -1 if unset

	count, opCount int
	op             rune // pending operator: d c y > <
	prefix         rune // pending first key: g f F t T r i a

	findKind, findRune rune
	undo, redo         []snapshot
}

// New returns a state in normal mode that shares reg with other texts.
func New(reg *Register) *Vim { return &Vim{reg: reg, goal: -1} }

// Mode returns the current mode.
func (v *Vim) Mode() Mode { return v.mode }

// Text returns the current text.
func (v *Vim) Text() string { return string(v.text) }

// Selection returns the caret and the opposite end of the selection. Both are equal
// when nothing is selected.
func (v *Vim) Selection() (caret, other int) {
	switch v.mode {
	case Visual:
		if v.cursor >= v.anchor {
			return min(v.cursor+1, len(v.text)), v.anchor
		}
		return v.cursor, min(v.anchor+1, len(v.text))
	case VisualLine:
		from, to := v.lineStart(min(v.cursor, v.anchor)), v.lineEnd(max(v.cursor, v.anchor))
		if v.cursor >= v.anchor {
			return to, from
		}
		return from, to
	}
	return v.cursor, v.cursor
}

// Cursor returns the position of the character the cursor is on.
func (v *Vim) Cursor() int { return v.cursor }

// Sync adopts text and selection that changed outside, for example by the mouse.
func (v *Vim) Sync(text string, caret, other int) {
	v.text = []rune(text)
	n := len(v.text)
	caret, other = min(max(caret, 0), n), min(max(other, 0), n)
	if c, o := v.Selection(); c == caret && o == other && max(v.cursor, v.anchor) <= n {
		return
	}
	v.goal = -1
	if v.mode == Insert {
		v.cursor = caret
		return
	}
	if caret == other {
		v.mode, v.cursor = Normal, caret
		v.clamp()
		return
	}
	v.mode = Visual
	if caret > other {
		v.cursor, v.anchor = caret-1, other
	} else {
		v.cursor, v.anchor = caret, other-1
	}
}

// Type inserts text at the cursor in insert mode.
func (v *Vim) Type(s string) {
	r := []rune(s)
	v.splice(v.cursor, v.cursor, r)
	v.cursor += len(r)
}

// Press handles one key.
func (v *Vim) Press(k Key) {
	switch {
	case k.Rune == Esc:
		v.escape()
	case v.mode == Insert:
	case k.Ctrl:
		v.control(k.Rune)
	case v.prefix != 0:
		p := v.prefix
		v.prefix = 0
		v.prefixed(p, k.Rune)
	case k.Rune >= '1' && k.Rune <= '9' || k.Rune == '0' && v.count > 0:
		v.count = min(v.count*10+int(k.Rune-'0'), 9999)
	default:
		v.command(k.Rune)
	}
	if v.mode != Insert {
		v.clamp()
	}
}

func (v *Vim) escape() {
	if v.mode == Insert && v.cursor > v.lineStart(v.cursor) {
		v.cursor--
	}
	v.mode = Normal
	v.reset()
}

func (v *Vim) reset() { v.count, v.opCount, v.op, v.prefix = 0, 0, 0, 0 }

func (v *Vim) control(k rune) {
	v.reset()
	switch k {
	case 'd', 'f':
		v.vertical(halfPage)
	case 'u', 'b':
		v.vertical(-halfPage)
	case 'r':
		v.Redo()
	}
}

// times returns the repeat count of the whole command.
func (v *Vim) times() int { return max(v.count, 1) * max(v.opCount, 1) }

func (v *Vim) command(k rune) {
	switch k {
	case 'g', 'f', 'F', 't', 'T':
		v.prefix = k
		return
	case 'i', 'a':
		if v.op != 0 || v.mode != Normal {
			v.prefix = k
			return
		}
	}
	if m, ok := v.motion(k); ok {
		v.move(m)
		return
	}
	switch {
	case v.op != 0:
		if k == v.op {
			v.applyLines(v.op, v.cursor, v.down(v.cursor, v.times()-1))
		}
	case v.mode != Normal:
		v.visualCommand(k)
		if v.prefix != 0 {
			return
		}
	default:
		if v.normalCommand(k) {
			return
		}
	}
	v.reset()
}

// normalCommand runs a command and reports whether it waits for more keys.
func (v *Vim) normalCommand(k rune) (pending bool) {
	n := v.times()
	switch k {
	case 'd', 'c', 'y', '>', '<':
		v.op, v.opCount, v.count = k, v.count, 0
		return true
	case 'r':
		v.prefix = k
		return true
	case 'v':
		v.mode, v.anchor = Visual, v.cursor
	case 'V':
		v.mode, v.anchor = VisualLine, v.cursor
	case 'u':
		for range n {
			v.Undo()
		}
	case 'p', 'P':
		v.put(k == 'P', n)
	case 'x':
		v.apply('d', v.cursor, min(v.cursor+n, v.lineEnd(v.cursor)))
	case 'X':
		v.apply('d', max(v.cursor-n, v.lineStart(v.cursor)), v.cursor)
	case 'D':
		v.apply('d', v.cursor, v.lineEnd(v.cursor))
	case 'C':
		v.apply('c', v.cursor, v.lineEnd(v.cursor))
	case 's':
		v.apply('c', v.cursor, min(v.cursor+n, v.lineEnd(v.cursor)))
	case 'S':
		v.applyLines('c', v.cursor, v.down(v.cursor, n-1))
	case 'Y':
		v.applyLines('y', v.cursor, v.down(v.cursor, n-1))
	default:
		v.startInsert(k)
	}
	return false
}

func (v *Vim) startInsert(k rune) {
	start, end := v.lineStart(v.cursor), v.lineEnd(v.cursor)
	switch k {
	case 'i', 'a', 'I', 'A', 'o', 'O':
		v.Checkpoint()
		v.mode = Insert
	}
	switch k {
	case 'a':
		v.cursor = min(v.cursor+1, end)
	case 'I':
		v.cursor = v.firstText(v.cursor)
	case 'A':
		v.cursor = end
	case 'o':
		line := append([]rune{'\n'}, v.indent(start)...)
		v.splice(end, end, line)
		v.cursor = end + len(line)
	case 'O':
		indent := v.indent(start)
		v.splice(start, start, append(slices.Clone(indent), '\n'))
		v.cursor = start + len(indent)
	}
}

func (v *Vim) visualCommand(k rune) {
	from, to := min(v.cursor, v.anchor), max(v.cursor, v.anchor)
	switch k {
	case 'v', 'V':
		target := Visual
		if k == 'V' {
			target = VisualLine
		}
		if v.mode == target {
			target = Normal
		}
		v.mode = target
	case 'o':
		v.cursor, v.anchor = v.anchor, v.cursor
	case 'p', 'P':
		v.replaceSelection(from, to)
	case 'x', 'd', 'c', 's', 'y', '>', '<':
		op := k
		switch k {
		case 'x':
			op = 'd'
		case 's':
			op = 'c'
		}
		lines := v.mode == VisualLine
		v.mode = Normal
		if lines {
			v.applyLines(op, from, to)
		} else {
			v.apply(op, from, min(to+1, len(v.text)))
		}
	}
}

// prefixed handles the second key of a two-key command.
func (v *Vim) prefixed(p, k rune) {
	defer func() {
		if v.prefix == 0 {
			v.reset()
		}
	}()
	switch p {
	case 'g':
		if k == 'g' {
			v.move(motion{to: v.lineAt(max(v.count, 1)), lines: true})
		}
	case 'f', 'F', 't', 'T':
		v.findKind, v.findRune = p, k
		if m, ok := v.find(p, k, false); ok {
			v.move(m)
		}
	case 'r':
		v.replaceRunes(k)
	case 'i', 'a':
		from, to, ok := v.object(k, p == 'a')
		switch {
		case !ok:
		case v.op != 0:
			v.apply(v.op, from, to)
		case to > from:
			v.mode, v.anchor, v.cursor = Visual, from, to-1
		}
	}
}

func (v *Vim) replaceRunes(k rune) {
	n := v.times()
	if v.cursor+n > v.lineEnd(v.cursor) {
		return
	}
	v.Checkpoint()
	v.splice(v.cursor, v.cursor+n, slices.Repeat([]rune{k}, n))
	v.cursor += n - 1
}

// move applies a motion: to the cursor, or as the range of the pending operator.
func (v *Vim) move(m motion) {
	defer v.reset()
	if !m.vertical {
		v.goal = -1
	}
	if v.op == 0 {
		v.cursor = m.to
		return
	}
	if m.lines {
		v.applyLines(v.op, v.cursor, m.to)
		return
	}
	from, to := min(v.cursor, m.to), max(v.cursor, m.to)
	if m.inclusive {
		to = min(to+1, len(v.text))
	}
	v.apply(v.op, from, to)
}

// apply runs an operator on the range [from,to).
func (v *Vim) apply(op rune, from, to int) {
	if op == '>' || op == '<' {
		v.applyLines(op, from, max(from, to-1))
		return
	}
	if from >= to && op != 'c' {
		return
	}
	if from < to {
		v.reg.text, v.reg.lines = slices.Clone(v.text[from:to]), false
	}
	v.cursor = from
	if op == 'y' {
		return
	}
	v.Checkpoint()
	v.splice(from, to, nil)
	if op == 'c' {
		v.mode = Insert
	}
}

// applyLines runs an operator on all lines touched by the two positions.
func (v *Vim) applyLines(op rune, a, b int) {
	from, to := v.lineStart(min(a, b)), v.lineEnd(max(a, b))
	if op == '>' || op == '<' {
		v.shift(from, to, op == '>')
		return
	}
	v.reg.text, v.reg.lines = slices.Clone(v.text[from:to]), true
	switch op {
	case 'y':
		v.cursor = min(a, b)
		return
	case 'c':
		v.Checkpoint()
		from = min(from+len(v.indent(from)), to)
		v.splice(from, to, nil)
		v.mode, v.cursor = Insert, from
		return
	}
	v.Checkpoint()
	switch {
	case to < len(v.text):
		to++
	case from > 0:
		from--
	}
	v.splice(from, to, nil)
	v.cursor = v.firstText(min(from, len(v.text)))
}

func (v *Vim) shift(from, to int, right bool) {
	v.Checkpoint()
	for p := v.lineStart(to); ; p = v.lineStart(p - 1) {
		if right {
			if v.lineEnd(p) > p {
				v.splice(p, p, slices.Repeat([]rune{' '}, indentWidth))
			}
		} else {
			v.splice(p, p+min(len(v.indent(p)), indentWidth), nil)
		}
		if p <= from {
			break
		}
	}
	v.cursor = v.firstText(from)
}

// put pastes the register next to the cursor.
func (v *Vim) put(before bool, n int) {
	if len(v.reg.text) == 0 && !v.reg.lines {
		return
	}
	v.Checkpoint()
	if !v.reg.lines {
		at := v.cursor
		if !before {
			at = min(at+1, v.lineEnd(v.cursor))
		}
		text := slices.Repeat(v.reg.text, n)
		v.splice(at, at, text)
		v.cursor = at + len(text) - 1
		return
	}
	if before {
		at := v.lineStart(v.cursor)
		v.splice(at, at, slices.Repeat(append(slices.Clone(v.reg.text), '\n'), n))
		v.cursor = v.firstText(at)
		return
	}
	at := v.lineEnd(v.cursor)
	v.splice(at, at, slices.Repeat(append([]rune{'\n'}, v.reg.text...), n))
	v.cursor = v.firstText(at + 1)
}

// replaceSelection swaps the selection with the register.
func (v *Vim) replaceSelection(from, to int) {
	old := *v.reg
	lines := v.mode == VisualLine
	v.mode = Normal
	if lines {
		from, to = v.lineStart(from), v.lineEnd(to)
	} else {
		to = min(to+1, len(v.text))
	}
	v.Checkpoint()
	v.reg.text, v.reg.lines = slices.Clone(v.text[from:to]), lines
	text := slices.Clone(old.text)
	first := from
	if old.lines && !lines {
		text = slices.Concat([]rune{'\n'}, text, []rune{'\n'})
		first++
	}
	v.splice(from, to, text)
	v.cursor = first
	if !old.lines {
		v.cursor = max(from, from+len(text)-1)
	}
}

func (v *Vim) splice(from, to int, with []rune) {
	v.text = slices.Concat(v.text[:from], with, v.text[to:])
}

// Checkpoint saves the current text as an undo step.
func (v *Vim) Checkpoint() {
	v.redo = nil
	if n := len(v.undo); n > 0 && slices.Equal(v.undo[n-1].text, v.text) {
		return
	}
	v.undo = append(v.undo, v.snapshot())
	size := 0
	for i := len(v.undo) - 1; i >= 0; i-- {
		size += len(v.undo[i].text)
		if size > maxHistoryRunes || len(v.undo)-i > maxHistory {
			v.undo = slices.Clone(v.undo[i+1:])
			return
		}
	}
}

func (v *Vim) snapshot() snapshot { return snapshot{slices.Clone(v.text), v.cursor} }

// Undo returns to the previous version of the text.
func (v *Vim) Undo() { v.step(&v.undo, &v.redo) }

// Redo reverts the last Undo.
func (v *Vim) Redo() { v.step(&v.redo, &v.undo) }

func (v *Vim) step(from, to *[]snapshot) {
	for len(*from) > 0 {
		last := (*from)[len(*from)-1]
		*from = (*from)[:len(*from)-1]
		if slices.Equal(last.text, v.text) {
			continue
		}
		*to = append(*to, v.snapshot())
		v.text, v.cursor, v.mode = last.text, last.cursor, Normal
		v.reset()
		v.clamp()
		return
	}
}

// clamp keeps the cursor on a character, or at the start of an empty line.
func (v *Vim) clamp() {
	v.cursor = min(max(v.cursor, 0), len(v.text))
	v.anchor = min(max(v.anchor, 0), len(v.text))
	if v.cursor == v.lineEnd(v.cursor) && v.cursor > v.lineStart(v.cursor) {
		v.cursor--
	}
}
