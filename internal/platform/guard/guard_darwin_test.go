package guard

import (
	"os"
	"runtime"
	"slices"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// AppKit windows only work on the main thread, which TestMain owns.
var mainJobs = make(chan func())

func init() { runtime.LockOSThread() }

func TestMain(m *testing.M) {
	if name := os.Getenv(readerEnv); name != "" {
		runReader(name)
		return
	}
	if name := os.Getenv(writerEnv); name != "" {
		runWriter(name)
	}
	code := make(chan int)
	go func() { code <- m.Run() }()
	for {
		select {
		case job := <-mainJobs:
			job()
		case c := <-code:
			os.Exit(c)
		default:
			// Like the app: macOS asks for promised clipboard text on this run loop.
			withPool(func() {
				until := objc.ID(objc.GetClass("NSDate")).Send(sel("dateWithTimeIntervalSinceNow:"), 0.005)
				objc.ID(objc.GetClass("NSRunLoop")).Send(sel("mainRunLoop")).Send(sel("runUntilDate:"), until)
			})
			time.Sleep(time.Millisecond)
		}
	}
}

func onMain(f func()) {
	done := make(chan struct{})
	mainJobs <- func() { defer close(done); withPool(f) }
	<-done
}

// privateClipboard never touches the user's real clipboard.
func privateClipboard(t *testing.T, ttl time.Duration) *Clipboard {
	t.Helper()
	board := objc.ID(objc.GetClass("NSPasteboard")).Send(sel("pasteboardWithUniqueName"))
	board.Send(sel("retain"))
	t.Cleanup(func() { board.Send(sel("releaseGlobally")) })
	return newClipboard(func() objc.ID { return board }, ttl)
}

func TestClipboardRoundTrip(t *testing.T) {
	c := privateClipboard(t, time.Hour)
	if got := c.Read(); got != "" {
		t.Fatalf("empty board gave %q", got)
	}
	text := "a: héllo\nb: \"日本\"\n"
	c.Write(text)
	if got := c.Read(); got != text {
		t.Fatalf("got %q", got)
	}
	if !c.hasType(concealedType) {
		t.Error("clipboard managers must be told the content is a secret")
	}
	c.Clear()
	if got := c.Read(); got != "" {
		t.Fatalf("still holds %q", got)
	}
}

func TestClipboardExpires(t *testing.T) {
	c := privateClipboard(t, 20*time.Millisecond)
	c.Write("v")
	deadline := time.Now().Add(3 * time.Second)
	for c.Read() != "" {
		if time.Now().After(deadline) {
			t.Fatal("secret was never cleared")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestClipboardKeepsWhatOthersCopied(t *testing.T) {
	c := privateClipboard(t, time.Hour)
	c.Write("mine")
	newClipboard(c.board, time.Hour).Write("someone else's")
	c.ClearOwned()
	if got := c.Read(); got != "someone else's" {
		t.Fatalf("cleared foreign content, got %q", got)
	}
}

func syntheticKey(pid int64) objc.ID {
	ev := cgEventCreateKeyboardEvent(0, 0, true)
	cgEventSetIntegerValueField(ev, eventSourcePID, pid)
	return objc.ID(objc.GetClass("NSEvent")).Send(sel("eventWithCGEvent:"), ev)
}

func TestFilterDropsEventsFromOtherProcesses(t *testing.T) {
	g := New(privateClipboard(t, time.Hour))
	withPool(func() {
		hardware := syntheticKey(0)
		if g.filter(hardware) != hardware {
			t.Error("a real key press must pass")
		}
		if g.filter(syntheticKey(4242)) != 0 {
			t.Error("a key press injected by a process must be dropped")
		}
	})
	if g.Blocked() != 1 {
		t.Errorf("blocked=%d", g.Blocked())
	}
}

// The window toolkit holds a lock while the main thread redraws and takes the same
// lock again on that thread. Calling it from a main thread callback froze the app.
func TestOnChangeNeverRunsInsideCallback(t *testing.T) {
	g := New(privateClipboard(t, time.Hour))
	returned := make(chan struct{})
	notified := make(chan struct{}, 2)
	g.onChange = func() {
		<-returned // stands for the lock that is free only after the callback
		notified <- struct{}{}
	}
	g.allowClose = func() bool { return false }
	go func() {
		withPool(func() { g.filter(syntheticKey(4242)) })
		g.confirmClose()
		close(returned)
	}()
	for _, what := range []string{"blocked input", "refused close"} {
		select {
		case <-notified:
		case <-time.After(3 * time.Second):
			t.Fatalf("%s: the callback waits for itself", what)
		}
	}
}

func TestAttachProtectsWindow(t *testing.T) {
	g := New(privateClipboard(t, time.Hour))
	allow := false
	onMain(func() {
		win, view := testWindow()
		if err := g.Attach(uintptr(view), Hooks{AllowClose: func() bool { return allow }}); err != nil {
			t.Error(err)
			return
		}
		if n := objc.Send[uint](win, sel("sharingType")); n != 0 {
			t.Errorf("sharingType = %d, screen capture is possible", n)
		}
		if objc.Send[bool](win, sel("isRestorable")) {
			t.Error("window state must not be saved to disk")
		}
		if err := g.Attach(uintptr(view), Hooks{}); err != nil {
			t.Errorf("second attach: %v", err)
		}
		if g.confirmClose() {
			t.Error("close must be refused while the hook says no")
		}
		allow = true
		g.clip.Write("v")
		if !g.confirmClose() {
			t.Error("close must be allowed")
		}
		if g.clip.Read() != "" {
			t.Error("closing must clear our secret from the clipboard")
		}
	})
}

func TestAttachWithoutWindow(t *testing.T) {
	g := New(privateClipboard(t, time.Hour))
	if err := g.Attach(0, Hooks{}); err == nil {
		t.Fatal("must fail loudly when there is nothing to protect")
	}
}

func testWindow() (win, view objc.ID) {
	objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
	win = objc.ID(objc.GetClass("NSWindow")).Send(sel("new"))
	return win, win.Send(sel("contentView"))
}

func TestSecureInputIsBalanced(t *testing.T) {
	g := New(privateClipboard(t, time.Hour))
	calls := []string{}
	g.enableSecure = func() int32 { calls = append(calls, "on"); return 0 }
	g.disableSecure = func() int32 { calls = append(calls, "off"); return 0 }
	g.SetFocused(false)
	g.SetFocused(true)
	g.SetFocused(true)
	g.SetFocused(false)
	if len(calls) != 2 || calls[0] != "on" || calls[1] != "off" {
		t.Fatalf("calls = %v", calls)
	}
}

func TestHardenDisablesCoreDumps(t *testing.T) {
	var before syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CORE, &before); err != nil {
		t.Fatal(err)
	}
	if err := Harden(); err != nil {
		t.Fatal(err)
	}
	var after syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CORE, &after); err != nil || after.Cur != 0 || after.Max != 0 {
		t.Fatalf("limit %+v, %v", after, err)
	}
}

func TestNetworkBlockedIsHonestOutsideSandbox(t *testing.T) {
	if NetworkBlocked() {
		t.Skip("test itself runs in a sandbox without network")
	}
}

func TestEnableKeyRepeat(t *testing.T) {
	EnableKeyRepeat()
	withPool(func() {
		d := defaults()
		if d.Send(sel("objectForKey:"), nsString(pressAndHold)) == 0 {
			t.Fatal("setting not registered")
		}
		if objc.Send[bool](d, sel("boolForKey:"), nsString(pressAndHold)) {
			t.Skip("the user's own global setting wins over ours")
		}
	})
}

func TestFilteredEvents(t *testing.T) {
	const leftMouseDown, keyDown, flagsChanged = 1, 10, 12
	if !slices.Contains(filteredEvents, leftMouseDown) || !slices.Contains(filteredEvents, keyDown) {
		t.Error("clicks and keys must be filtered")
	}
	if slices.Contains(filteredEvents, flagsChanged) {
		t.Error("the screenshot tool must not count as an attack")
	}
}

func TestOnlyLatinInputMethods(t *testing.T) {
	onMain(func() {
		view := objc.ID(objc.GetClass("NSTextView")).Send(sel("new"))
		restrictInputMethods(view)
		allowed := view.Send(sel("inputContext")).Send(sel("allowedInputSourceLocales"))
		if objc.Send[int](allowed, sel("count")) != 1 {
			t.Fatal("no restriction set")
		}
		system, err := purego.Dlsym(purego.RTLD_DEFAULT, allLatinInput)
		if err != nil {
			t.Fatal(err)
		}
		want := **(**objc.ID)(unsafe.Pointer(&system))
		if !objc.Send[bool](allowed.Send(sel("firstObject")), sel("isEqualToString:"), want) {
			t.Fatal("macOS uses another value for Latin keyboards")
		}
	})
}

func TestNoVersionOutsideAppBundle(t *testing.T) {
	if v := New(privateClipboard(t, time.Hour)).AppVersion(); v != "" {
		t.Fatalf("got %q for a bare binary", v)
	}
}

func TestOpenReleasePageDoesNotBlock(t *testing.T) {
	g := New(privateClipboard(t, time.Hour))
	opened, finish := make(chan struct{}), make(chan struct{})
	g.openPage = func() bool {
		close(opened)
		<-finish // a browser that starts slowly
		return true
	}
	g.OpenReleasePage()
	select {
	case <-opened:
	case <-time.After(3 * time.Second):
		t.Fatal("page not opened")
	}
	close(finish)
}
