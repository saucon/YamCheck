package guard

import (
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
)

// readerEnv turns the test binary into another program that reads a clipboard.
const readerEnv = "YAMCHECK_TEST_READ_BOARD"

func runReader(name string) {
	withPool(func() {
		board := objc.ID(objc.GetClass("NSPasteboard")).Send(sel("pasteboardWithName:"), nsString(name))
		if s := board.Send(sel("stringForType:"), nsString(textType)); s != 0 {
			_, _ = os.Stdout.WriteString("text:" + objc.Send[string](s, sel("UTF8String")))
		}
	})
}

// writerEnv turns the test binary into an app that copies a secret and then hangs.
const writerEnv = "YAMCHECK_TEST_WRITE_BOARD"

func runWriter(name string) {
	board := objc.ID(objc.GetClass("NSPasteboard")).Send(sel("pasteboardWithName:"), nsString(name))
	newClipboard(func() objc.ID { return board }, time.Hour).Write("s3cret")
	_, _ = os.Stdout.WriteString("copied\n")
	time.Sleep(time.Minute)
	os.Exit(1)
}

// readElsewhere reads the clipboard from a second process, like a browser would.
func readElsewhere(t *testing.T, c *Clipboard) string {
	t.Helper()
	var name string
	withPool(func() { name = objc.Send[string](c.board().Send(sel("name")), sel("UTF8String")) })
	cmd := exec.Command(os.Args[0]) // #nosec G204 G702 -- the test binary itself
	cmd.Env = append(os.Environ(), readerEnv+"="+name)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimPrefix(string(out), "text:")
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("timeout: " + what)
		}
	}
}

func TestSecretCanBePastedOnce(t *testing.T) {
	c := privateClipboard(t, time.Hour)
	c.grace = 300 * time.Millisecond
	notified := make(chan struct{}, 4)
	c.OnChange(func() { notified <- struct{}{} })
	secret := "a: héllo\nb: \"日本\"\n" + strings.Repeat("x", 100_000)
	c.Write(secret)
	if c.Taken() != 0 {
		t.Fatal("nobody has read it yet")
	}
	if got := readElsewhere(t, c); got != secret {
		t.Fatalf("the first paste must work, got %d bytes", len(got))
	}
	select {
	case <-notified:
	case <-time.After(3 * time.Second):
		t.Fatal("the read went unnoticed")
	}
	eventually(t, "cleared after the first paste", func() bool { return !c.hasType(textType) })
	if got := readElsewhere(t, c); got != "" {
		t.Fatal("a second paste must get nothing")
	}
	if c.Taken() != 1 || c.Expired() != 0 {
		t.Fatalf("taken %d expired %d", c.Taken(), c.Expired())
	}
}

func TestReadingOwnCopyDoesNotUseItUp(t *testing.T) {
	c := privateClipboard(t, time.Hour)
	c.Write("v")
	for range 2 {
		if c.Read() != "v" || c.Taken() != 0 {
			t.Fatal("pasting inside the app is not a read by another program")
		}
	}
	if got := readElsewhere(t, c); got != "v" {
		t.Fatalf("got %q", got)
	}
}

// Browsers read the clipboard more than once for a single paste.
func TestOnePasteMayReadSeveralTimes(t *testing.T) {
	c := privateClipboard(t, time.Hour)
	c.grace = 5 * time.Second
	c.Write("v")
	for range 3 {
		if got := readElsewhere(t, c); got != "v" {
			t.Fatalf("got %q", got)
		}
	}
	if c.Taken() != 1 {
		t.Fatalf("counted %d pastes", c.Taken())
	}
}

func TestExpiredCopyIsReported(t *testing.T) {
	c := privateClipboard(t, 30*time.Millisecond)
	c.Write("v")
	eventually(t, "expiry", func() bool { return c.Expired() == 1 })
	if got := readElsewhere(t, c); got != "" || c.Taken() != 0 {
		t.Fatalf("got %q after expiry", got)
	}
}

func TestSecondCopyReplacesFirst(t *testing.T) {
	c := privateClipboard(t, time.Hour)
	c.grace = 200 * time.Millisecond
	c.Write("first")
	if readElsewhere(t, c) != "first" {
		t.Fatal("first copy")
	}
	c.Write("second") // within the grace period of the first
	time.Sleep(2 * c.grace)
	if got := readElsewhere(t, c); got != "second" {
		t.Fatalf("clearing the first copy must not touch the second, got %q", got)
	}
}

func TestTextIsForgottenWhenSomethingElseIsCopied(t *testing.T) {
	c := privateClipboard(t, 30*time.Millisecond)
	c.Write("mine")
	newClipboard(c.board, time.Hour).Write("other")
	eventually(t, "own text dropped", func() bool {
		c.promise.Lock()
		defer c.promise.Unlock()
		return c.promise.text == ""
	})
	if c.Expired() != 0 || !c.hasType(textType) {
		t.Fatal("the other content must stay")
	}
}

// A killed app cannot clear anything, but its promise dies with it.
func TestKilledAppLeavesNothingBehind(t *testing.T) {
	c := privateClipboard(t, time.Hour)
	var name string
	withPool(func() { name = objc.Send[string](c.board().Send(sel("name")), sel("UTF8String")) })
	app := exec.Command(os.Args[0]) // #nosec G204 G702 -- the test binary itself
	app.Env = append(os.Environ(), writerEnv+"="+name)
	out, err := app.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := out.Read(make([]byte, 7)); err != nil {
		t.Fatal(err)
	}
	if !c.hasType(textType) {
		t.Fatal("precondition: the copy is offered")
	}
	_ = app.Process.Kill()
	_ = app.Wait()
	if got := readElsewhere(t, c); got != "" {
		t.Fatalf("still readable: %q", got)
	}
}

func TestExpiryCountsTimeAsleep(t *testing.T) {
	c := privateClipboard(t, 2*time.Hour)
	asleep := atomic.Bool{}
	c.now = func() time.Time {
		if asleep.Load() {
			return time.Now().Add(3 * time.Hour)
		}
		return time.Now()
	}
	c.Write("v")
	asleep.Store(true)
	eventually(t, "expiry right after waking up", func() bool { return c.Expired() == 1 })
}

func TestTextWithNULIsMarked(t *testing.T) {
	c := privateClipboard(t, time.Hour)
	withPool(func() {
		s := objc.ID(objc.GetClass("NSString")).Send(sel("alloc")).Send(sel("initWithBytes:length:encoding:"), &[]byte("a\x00b")[0], uint(3), uint(4))
		b := c.board()
		b.Send(sel("clearContents"))
		b.Send(sel("setString:forType:"), s, nsString(textType))
	})
	if got := c.Read(); !strings.ContainsRune(got, 0) {
		t.Fatalf("cut off without a sign: %q", got)
	}
}
