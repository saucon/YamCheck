package compareui

import (
	"encoding/base64"
	"strings"
	"testing"

	"gioui.org/io/key"
)

const samplePEM = "-----BEGIN CERTIFICATE-----\nQUJD\n-----END CERTIFICATE-----\n"

func openBase64(t *testing.T, plain string) *window {
	t.Helper()
	w := open(t)
	w.press("6")
	if plain != "" {
		w.clip.text = plain
		w.click("Paste", 0)
	}
	return w
}

func TestBase64OfPastedText(t *testing.T) {
	for name, plain := range map[string]string{
		"pem":                  samplePEM,
		"windows line endings": "a\r\nb\r\n",
		"unicode":              "é日",
		"no line break":        "abc",
	} {
		t.Run(name, func(t *testing.T) {
			w := openBase64(t, plain)
			if w.clip.text != "" {
				t.Fatal("pasting must clear the clipboard")
			}
			w.click("Copy", 0)
			got, err := base64.StdEncoding.DecodeString(w.clip.text)
			if err != nil || string(got) != plain {
				t.Fatalf("decodes to %q (%v), want %q", got, err, plain)
			}
			if strings.Contains(w.clip.text, "\n") {
				t.Fatal("the result must be one line")
			}
		})
	}
}

func TestBase64FollowsTyping(t *testing.T) {
	w := openBase64(t, "")
	w.router.Source().Execute(key.FocusCmd{Tag: &w.ui.base64.plain})
	w.frame()
	w.router.Queue(key.EditEvent{Text: "abc"})
	w.frame()
	if got := w.ui.base64.encoded.Text(); got != "YWJj" {
		t.Fatalf("got %q", got)
	}
}

func TestBase64TellsAboutFinalLineBreak(t *testing.T) {
	if w := openBase64(t, "ab\n"); !w.shows("3 bytes, including a line break at the end") {
		t.Error("line break not mentioned")
	}
	if w := openBase64(t, "ab"); !w.shows("2 bytes, no line break at the end") {
		t.Error("missing line break not mentioned")
	}
}

func TestBase64Clear(t *testing.T) {
	w := openBase64(t, "abc")
	if w.ui.AllowClose() {
		t.Fatal("closing must warn while there is text here")
	}
	w.click("Clear", 0)
	if w.ui.base64.encoded.Text() != "" || !w.shows("empty") {
		t.Fatal("not cleared")
	}
	w.clip.text = "other"
	w.click("Copy", 0)
	if w.clip.text != "other" {
		t.Fatal("copying nothing must not touch the clipboard")
	}
}

func TestBase64ResultCannotBeEdited(t *testing.T) {
	w := openBase64(t, "abc")
	out := &w.ui.base64.encoded
	w.router.Source().Execute(key.FocusCmd{Tag: out})
	w.frame()
	w.clip.text = "zzz"
	w.press("V")
	if out.Text() != "YWJj" || w.clip.text != "zzz" {
		t.Fatal("pasting into the result must do nothing")
	}
	out.SetCaret(0, 4)
	w.press("X")
	if out.Text() != "YWJj" || w.clip.text != "YWJj" {
		t.Fatalf("cutting must only copy, clipboard %q", w.clip.text)
	}
}

func TestBase64PasteShortcutKeepsExactBytes(t *testing.T) {
	w := openBase64(t, "")
	w.router.Source().Execute(key.FocusCmd{Tag: &w.ui.base64.plain})
	w.frame()
	w.clip.text = "a\r\nb"
	w.press("V")
	if w.ui.base64.plain.Text() != "a\r\nb" {
		t.Fatalf("got %q", w.ui.base64.plain.Text())
	}
}

func TestBase64IsHiddenToo(t *testing.T) {
	w := openBase64(t, "abc")
	w.press("L")
	if w.ui.base64.plain.Mask != hiddenRune || w.ui.base64.encoded.Mask != hiddenRune {
		t.Fatal("both sides hold the secret and must be hidden")
	}
}

func TestBase64ShowsNoFileControls(t *testing.T) {
	w := openBase64(t, "")
	for _, label := range []string{"Old", "Sort all A-Z", "Add file", "Next change", "Vim keys"} {
		if len(w.find(label)) != 0 {
			t.Errorf("%q has no meaning here", label)
		}
	}
}
