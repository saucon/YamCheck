package comparevim

import (
	"math/rand"
	"strings"
	"testing"
)

// run types keys on a text whose cursor is marked by '|' and returns the result in the
// same notation. '<' stands for Escape.
func run(t *testing.T, v *Vim, marked, keys string) string {
	t.Helper()
	at := strings.Index(marked, "|")
	text := strings.Replace(marked, "|", "", 1)
	at = len([]rune(text[:at]))
	v.Sync(text, at, at)
	send(v, keys)
	r := []rune(v.Text())
	caret, _ := v.Selection()
	return string(r[:caret]) + "|" + string(r[caret:])
}

func send(v *Vim, keys string) {
	for _, k := range keys {
		if k == '<' {
			v.Press(Key{Rune: Esc})
		} else if v.Mode() == Insert {
			v.Type(string(k))
		} else {
			v.Press(Key{Rune: k})
		}
	}
}

func TestCommands(t *testing.T) {
	tests := []struct{ name, from, keys, want string }{
		// movement
		{"left stops at line start", "a\n|bc", "hh", "a\n|bc"},
		{"right stops on last character", "|ab\nc", "lll", "a|b\nc"},
		{"down keeps column over short lines", "abc|d\nx\nabcd", "jj", "abcd\nx\nabc|d"},
		{"up at top", "a|b", "k", "a|b"},
		{"count", "|a\nb\nc\nd", "2j", "a\nb\n|c\nd"},
		{"word forward", "|host: db.x", "ww", "host: |db.x"},
		{"big word forward", "|host: db.x", "W", "host: |db.x"},
		{"word forward over lines", "|a\n\nb", "ww", "a\n\n|b"},
		{"word end", "|host: db", "e", "hos|t: db"},
		{"big word end", "|host: db", "EE", "host: d|b"},
		{"word back", "host: d|b", "bb", "host|: db"},
		{"big word back", "host: d|b", "BB", "|host: db"},
		{"line start and end", "a b|c d", "0$", "a bc |d"},
		{"first text", "  ab|c", "^", "  |abc"},
		{"file end and start", "a\nb|c\nd", "G", "a\nbc\n|d"},
		{"to first line", "a\nb\n|c", "gg", "|a\nb\nc"},
		{"to line number", "|a\nb\nc", "2G", "a\n|b\nc"},
		{"to line with gg", "|a\nb\nc", "3gg", "a\nb\n|c"},
		{"paragraph down", "|a\nb\n\nc", "}", "a\nb\n|\nc"},
		{"paragraph up", "a\n\nb\n|c", "{", "a\n|\nb\nc"},
		{"find", "|a:b:c", "f:;", "a:b|:c"},
		{"find not present", "|abc", "fz", "|abc"},
		{"find back and reverse", "a:b:|c", "F:,", "a:b|:c"},
		{"till", "|abc:d", "t:", "ab|c:d"},
		{"till back", "a:bc|d", "T:", "a:|bcd"},
		// delete
		{"x", "a|bc", "x", "a|c"},
		{"x at line end moves back", "ab|c", "x", "a|b"},
		{"x on empty line", "a\n|\nb", "x", "a\n|\nb"},
		{"X", "ab|c", "X", "a|c"},
		{"dw", "|foo bar", "dw", "|bar"},
		{"dw keeps the line break", "a |b\nc", "dw", "a| \nc"},
		{"d2w", "|a b c", "d2w", "|c"},
		{"2dw", "|a b c", "2dw", "|c"},
		{"de", "|foo bar", "de", "| bar"},
		{"db", "foo |bar", "db", "|bar"},
		{"d$", "ab|cd\ne", "d$", "a|b\ne"},
		{"D", "ab|cd", "D", "a|b"},
		{"d0", "ab|cd", "d0", "|cd"},
		{"dd", "a\n|b\nc", "dd", "a\n|c"},
		{"dd last line", "a\n|b", "dd", "|a"},
		{"dd only line", "|a", "dd", "|"},
		{"2dd", "|a\nb\nc", "2dd", "|c"},
		{"dj", "|a\nb\nc", "dj", "|c"},
		{"dG", "a\n|b\nc", "dG", "|a"},
		{"dgg", "a\n|b\nc", "dgg", "|c"},
		{"df", "|k: v", "df:", "| v"},
		{"dt", "|k: v", "dt:", "|: v"},
		{"diw", "a: f|oo b", "diw", "a: | b"},
		{"daw", "a f|oo b", "daw", "a |b"},
		{"escape cancels operator", "a|b", "d<x", "|a"},
		{"unknown motion cancels operator", "a|b", "dqx", "|a"},
		// change
		{"cw", "|foo bar", "cwx<", "|x bar"},
		{"cc keeps indent", "a:\n  |b: 1", "ccc<", "a:\n  |c"},
		{"C", "k: |old", "Cnew<", "k: ne|w"},
		{"s", "|abc", "sx<", "|xbc"},
		{"S", "  a|b", "Sx<", "  |x"},
		{"ci quote", `k: "o|ld"`, `ci"new<`, `k: "ne|w"`},
		{"ci quote from before", `|k: 'old'`, "ci'n<", `k: '|n'`},
		{"da quote", `k: "o|ld" #`, `da"`, `k: | #`},
		{"r", "a|bc", "rx", "a|xc"},
		{"r with count", "|abc", "2rx", "x|xc"},
		{"indent", "|a\nb", ">>", "  |a\nb"},
		{"indent down", "|a\nb", ">j", "  |a\n  b"},
		// insert
		{"i", "a|b", "ix<", "a|xb"},
		{"a", "|ab", "ax<", "a|xb"},
		{"a on empty line", "|", "ax<", "|x"},
		{"I", "  a|b", "Ix<", "  |xab"},
		{"A", "|ab", "Ax<", "ab|x"},
		{"o copies indent", "  |a\nb", "ox<", "  a\n  |x\nb"},
		{"O copies indent", "  |a", "Ox<", "  |x\n  a"},
		// copy and paste
		{"yy p", "|a\nb", "yyp", "a\n|a\nb"},
		{"yy P", "a\n|b", "yyP", "a\n|b\nb"},
		{"yy p on last line", "a\n|b", "yyp", "a\nb\n|b"},
		{"2yy", "|a\nb\nc", "2yyGp", "a\nb\nc\n|a\nb"},
		{"Y", "|a", "Yp", "a\n|a"},
		{"yw P", "|foo bar", "yw$p", "foo barfoo| "},
		{"yiw moves to word start", "a fo|o", "yiw", "a |foo"},
		{"p with count", "|a", "x3p", "aa|a"},
		{"dd p swaps lines", "|a\nb", "ddp", "b\n|a"},
		{"p without register", "|a", "p", "|a"},
		// select
		{"v d", "a|bcd", "vld", "a|d"},
		{"v backwards", "abc|d", "vhhd", "|a"},
		{"v y p", "|ab c", "vly$p", "ab ca|b"},
		{"v c", "|abc", "vlcx<", "|xc"},
		{"viw", "a b|cd e", "viwd", "a | e"},
		{"v o", "ab|cd", "vloh", "a|bcd"},
		{"V d", "a\n|b\nc\nd", "Vjd", "a\n|d"},
		{"V indent", "|a\nb\nc", "Vj>", "  |a\n  b\nc"},
		{"v p replaces", "|ab cd", "yiwwviwp", "ab a|b"},
		{"V p replaces line", "|a\nb", "yyjVp", "a\n|a"},
		{"v p with lines", "|a\nbcd", "yyjlvp", "a\nb\n|a\nd"},
		{"V p with word", "|ab\ncd", "yiwjVp", "ab\na|b"},
		{"v v leaves", "a|bc", "vlvx", "a|b"},
		{"v V switches", "a\nb|c", "vVd", "|a"},
		{"v escape", "|abc", "vl<x", "a|c"},
		// undo
		{"undo", "|abc", "xxu", "|bc"},
		{"undo insert as one step", "|a", "ixyz<u", "|a"},
		{"undo twice", "|abc", "xxuu", "|abc"},
		{"undo nothing", "|a", "u", "|a"},
		{"unicode", "é|ü日", "x", "é|日"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := run(t, New(&Register{}), tt.from, tt.keys); got != tt.want {
				t.Errorf("%s: got %q, want %q", tt.keys, got, tt.want)
			}
		})
	}
}

func TestOutdent(t *testing.T) {
	for _, keys := range []string{"<<", "V<"} {
		v := New(&Register{})
		v.Sync("    a\nb", 4, 4)
		for _, k := range keys {
			v.Press(Key{Rune: k})
		}
		if v.Text() != "  a\nb" {
			t.Errorf("%s: got %q", keys, v.Text())
		}
	}
}

func TestRedo(t *testing.T) {
	v := New(&Register{})
	run(t, v, "|abc", "xxuu")
	v.Press(Key{Rune: 'r', Ctrl: true})
	if v.Text() != "bc" {
		t.Fatalf("got %q", v.Text())
	}
	send(v, "x")
	v.Press(Key{Rune: 'r', Ctrl: true})
	if v.Text() != "c" {
		t.Fatalf("a new change must drop the redo history, got %q", v.Text())
	}
}

func TestHalfPages(t *testing.T) {
	v := New(&Register{})
	run(t, v, "|"+strings.Repeat("a\n", 100), "")
	v.Press(Key{Rune: 'd', Ctrl: true})
	if c, _ := v.Selection(); c != 2*halfPage {
		t.Fatalf("down: %d", c)
	}
	v.Press(Key{Rune: 'u', Ctrl: true})
	if c, _ := v.Selection(); c != 0 {
		t.Fatalf("up: %d", c)
	}
	v.Press(Key{Rune: 'q', Ctrl: true})
}

func TestSelectionIsVisible(t *testing.T) {
	v := New(&Register{})
	run(t, v, "a|bcd", "vl")
	if caret, other := v.Selection(); caret != 3 || other != 1 || v.Mode() != Visual {
		t.Fatalf("forward %d %d", caret, other)
	}
	send(v, "hhh")
	if caret, other := v.Selection(); caret != 0 || other != 2 {
		t.Fatalf("backward %d %d", caret, other)
	}
	send(v, "V")
	if caret, other := v.Selection(); caret != 0 || other != 4 || v.Mode() != VisualLine {
		t.Fatalf("line %d %d", caret, other)
	}
}

func TestSyncFollowsMouse(t *testing.T) {
	v := New(&Register{})
	v.Sync("abcd", 3, 1) // dragged from 1 to 3
	if v.Mode() != Visual {
		t.Fatal("a mouse selection must start visual mode")
	}
	send(v, "d")
	if v.Text() != "ad" {
		t.Fatalf("got %q", v.Text())
	}
	v.Sync("abcd", 1, 3) // dragged backwards
	send(v, "d")
	if v.Text() != "ad" {
		t.Fatalf("got %q", v.Text())
	}
	v.Sync("abcd", 1, 2)
	v.Sync("abcd", 0, 0) // clicked elsewhere
	if v.Mode() != Normal {
		t.Fatal("a click must end the selection")
	}
	v.Sync("ab\n", 2, 2) // clicked behind the last character
	if c, _ := v.Selection(); c != 1 {
		t.Fatalf("cursor %d must be on a character", c)
	}
}

func TestCheckpointMakesOutsideChangesUndoable(t *testing.T) {
	v := New(&Register{})
	v.Sync("old", 0, 0)
	v.Checkpoint()
	v.Sync("pasted", 0, 0)
	v.Undo()
	if v.Text() != "old" {
		t.Fatalf("got %q", v.Text())
	}
	v.Redo()
	if v.Text() != "pasted" {
		t.Fatalf("got %q", v.Text())
	}
}

func TestRegisterIsSharedBetweenFiles(t *testing.T) {
	reg := &Register{}
	a, b := New(reg), New(reg)
	run(t, a, "|x: 1", "yy")
	if got := run(t, b, "|y: 1", "p"); got != "y: 1\n|x: 1" {
		t.Fatalf("got %q", got)
	}
}

func TestHistoryIsBounded(t *testing.T) {
	v := New(&Register{})
	big := strings.Repeat("a", maxHistoryRunes/10)
	v.Sync(big, 0, 0)
	for range 30 {
		send(v, "x")
	}
	if len(v.undo) > 11 {
		t.Fatalf("%d snapshots kept", len(v.undo))
	}
}

func TestModeNames(t *testing.T) {
	for m, want := range map[Mode]string{Normal: "NORMAL", Insert: "INSERT", Visual: "VISUAL", VisualLine: "VISUAL LINE"} {
		if m.String() != want {
			t.Errorf("%d: %s", m, m)
		}
	}
}

// No key sequence may crash or leave the cursor outside the text.
func TestRandomKeysNeverBreak(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	keys := []rune("hjklwbeWBE0^$gGfFtT;,{}dcyDCYxXsSriaIAoOpPuvV><\"' 123:\x1b\x1b\x1b")
	for range 400 {
		v := New(&Register{})
		v.Sync([]string{"", "\n", "a: 1\n  b: \"x y\"\n\nc: 'z'", "é\n"}[rng.Intn(4)], 0, 0)
		var typed strings.Builder
		for range 60 {
			k := keys[rng.Intn(len(keys))]
			typed.WriteRune(k)
			if v.Mode() == Insert && k != Esc {
				v.Type(string(k))
			} else {
				v.Press(Key{Rune: k, Ctrl: rng.Intn(20) == 0})
			}
			caret, other := v.Selection()
			n := len([]rune(v.Text()))
			if caret < 0 || other < 0 || caret > n || other > n {
				t.Fatalf("%q: selection %d %d outside %d", typed.String(), caret, other, n)
			}
			if n > 5000 {
				break
			}
		}
	}
}
