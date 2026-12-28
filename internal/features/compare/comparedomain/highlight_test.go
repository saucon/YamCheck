package comparedomain

import (
	"strings"
	"testing"
)

func TestHighlight(t *testing.T) {
	letters := map[Class]string{
		ClassKey: "K", ClassString: "S", ClassNumber: "N", ClassConstant: "C",
		ClassComment: "#", ClassSymbol: "P", ClassReference: "R",
	}
	tests := []struct{ name, src, want string }{
		{"pair", "host: db", "K<host>P<:>S<db>"},
		{"key only", "db:", "K<db>P<:>"},
		{"number", "port: 5432", "K<port>P<:>N<5432>"},
		{"constants", "a: true\nb: null\nc: ~", "K<a>P<:>C<true>|K<b>P<:>C<null>|K<c>P<:>C<~>"},
		{"quoted", `a: "x: 1 # y" # z`, `K<a>P<:>S<"x: 1 # y">#<# z>`},
		{"escaped quote", `a: "x\"y"`, `K<a>P<:>S<"x\"y">`},
		{"single quote", "a: 'it''s'", "K<a>P<:>S<'it''s'>"},
		{"quoted key", `"a b": 1`, `K<"a b">P<:>N<1>`},
		{"list", "  - x\n  - k: v", "P<->S<x>|P<->K<k>P<:>S<v>"},
		{"url is one value", "u: http://h:80/x", "K<u>P<:>S<http://h:80/x>"},
		{"flow", "a: {b: 1, c: [x, y z]}", "K<a>P<:>P<{>K<b>P<:>N<1>P<,>K<c>P<:>P<[>S<x>P<,>S<y z>P<]>P<}>"},
		{"flow over lines", "a: [x,\n  2]", "K<a>P<:>P<[>S<x>P<,>|N<2>P<]>"},
		{"block text", "a: |-\n  k: 1\n\nb: 1", "K<a>P<:>P<|->|S<  k: 1>||K<b>P<:>N<1>"},
		{"quote over lines", "a: \"x\n  y: 1\" # c", `K<a>P<:>S<"x>|S<  y: 1">#<# c>`},
		{"anchor, alias, tag", "a: &x !!str 1\nb: *x", "K<a>P<:>R<&x>R<!!str>N<1>|K<b>P<:>R<*x>"},
		{"document", "---\na: 1", "P<--->|K<a>P<:>N<1>"},
		{"comment line", "  # x", "#<# x>"},
		{"unfinished", "a: \"x", `K<a>P<:>S<"x>`},
		{"accents", "é: ü", "K<é>P<:>S<ü>"},
		{"empty", "", ""},
		{"open quote before a document marker", "a: \"\n---\nb", `K<a>P<:>S<">|S<--->|S<b>`},
		{"open quote before an end marker", "a: '\n...", "K<a>P<:>S<'>|S<...>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines := SplitLines(tt.src)
			var out []string
			for i, tokens := range Highlight(tt.src) {
				var b strings.Builder
				for _, tok := range tokens {
					b.WriteString(letters[tok.Class] + "<" + string([]rune(lines[i])[tok.From:tok.To]) + ">")
				}
				out = append(out, b.String())
			}
			if g := strings.Join(out, "|"); g != tt.want {
				t.Errorf("got  %s\nwant %s", g, tt.want)
			}
		})
	}
}

func TestHighlightNeverBreaks(t *testing.T) {
	parts := []string{"a", ":", " ", "\"", "'", "#", "[", "]", "{", "}", ",", "|", "-", "\n", "&", "*", "\\", "é", "1", "\n---\n", "\n...\n"}
	seed := uint32(7)
	for range 5000 {
		var b strings.Builder
		for range 14 {
			seed = seed*1664525 + 1013904223
			b.WriteString(parts[int(seed>>16)%len(parts)])
		}
		lines := SplitLines(b.String())
		tokens := Highlight(b.String())
		if len(tokens) != len(lines) {
			t.Fatalf("%q: %d lines", b.String(), len(tokens))
		}
		for i, line := range tokens {
			at := 0
			for _, tok := range line {
				if tok.From < at || tok.To <= tok.From || tok.To > len([]rune(lines[i])) {
					t.Fatalf("%q: bad token %+v", b.String(), tok)
				}
				at = tok.To
			}
		}
	}
}

func TestHighlightValue(t *testing.T) {
	for v, want := range map[string]Class{"1.5": ClassNumber, "true": ClassConstant, `"1"`: ClassString, "x": ClassString, "": ClassString} {
		if got := HighlightValue(v); got != want {
			t.Errorf("%q: %d", v, got)
		}
	}
}
