// Package guard keeps other processes away from the secrets on screen, on the
// clipboard and in memory, using macOS facilities. It calls the system through
// purego, so the project contains no C or Objective-C.
package guard

import (
	"errors"
	"fmt"
	"sync/atomic"
	"syscall"

	"github.com/ebitengine/purego/objc"
)

// Harden blocks debuggers and core dumps for the running process.
func Harden() error {
	if err := syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{}); err != nil {
		return fmt.Errorf("disable core dumps: %w", err)
	}
	const denyAttach = 31 // PT_DENY_ATTACH
	if ptrace(denyAttach, 0, 0, 0) != 0 {
		return errors.New("deny debugger attach: refused by the system")
	}
	return nil
}

// Hooks connects the guard to the application.
type Hooks struct {
	// AllowClose decides whether the window may close or the app may quit. It runs on
	// the main thread and must not call into the window toolkit.
	AllowClose func() bool
	// OnChange is called after an injected event was blocked or closing was refused.
	// It runs on its own goroutine, never on the main thread, so it may redraw.
	OnChange func()
}

// Guard protects the application window.
type Guard struct {
	clip       *Clipboard
	allowClose func() bool
	onChange   func()
	blocked    atomic.Int64
	attached   bool
	secure     bool
	delegate   objc.ID // windows reference their delegate weakly

	enableSecure, disableSecure func() int32
	openPage                    func() bool
}

// New returns a guard that also cleans the given clipboard when the app closes.
func New(clip *Clipboard) *Guard {
	return &Guard{
		clip:          clip,
		allowClose:    func() bool { return true },
		onChange:      func() {},
		enableSecure:  enableSecureEventInput,
		disableSecure: disableSecureEventInput,
		openPage:      openReleasePage,
	}
}

// Blocked returns how many injected input events were dropped.
func (g *Guard) Blocked() int { return int(g.blocked.Load()) }

// NetworkBlocked reports whether the sandbox denies this process network access.
func (g *Guard) NetworkBlocked() bool { return NetworkBlocked() }

// AppVersion returns the version of the running app, or "" outside an app bundle.
func (g *Guard) AppVersion() string { return bundleVersion() }

// OpenReleasePage shows the available versions in the browser. The app itself makes no
// connection. It returns at once, because macOS can take a while to start a browser.
func (g *Guard) OpenReleasePage() { go g.openPage() }

// Attach protects the window that shows view. It must run on the main thread.
func (g *Guard) Attach(view uintptr, hooks Hooks) error {
	win := objc.ID(0)
	if view != 0 {
		win = objc.ID(view).Send(sel("window"))
	}
	if win == 0 {
		return errors.New("no window to protect")
	}
	win.Send(sel("setSharingType:"), uint(0)) // NSWindowSharingNone: not capturable
	win.Send(sel("setRestorable:"), false)    // no saved state on disk
	objc.ID(view).Send(sel("setAccessibilityElement:"), false)
	restrictInputMethods(objc.ID(view))
	if g.attached {
		return nil
	}
	if hooks.AllowClose != nil {
		g.allowClose = hooks.AllowClose
	}
	if hooks.OnChange != nil {
		g.onChange = hooks.OnChange
	}
	g.installEventFilter()
	if err := g.installCloseHooks(win); err != nil {
		return err
	}
	g.attached = true
	return nil
}

// restrictInputMethods allows only Latin keyboards, like password fields do. An input
// method can read the text around the caret, so it should be one that macOS trusts.
func restrictInputMethods(view objc.ID) {
	if context := view.Send(sel("inputContext")); context != 0 {
		withPool(func() {
			latin := objc.ID(objc.GetClass("NSArray")).Send(sel("arrayWithObject:"), nsString(allLatinInput))
			context.Send(sel("setAllowedInputSourceLocales:"), latin)
		})
	}
}

// allLatinInput is the value of NSAllRomanInputSourcesLocaleIdentifier.
const allLatinInput = "NSAllRomanInputSourcesLocaleIdentifier"

// filteredEvents are the NSEvent types for pressed, released and dragged mouse buttons
// and for keys. Changes of modifier keys alone (12) are left out: they enter nothing,
// and the macOS screenshot tool sends them to every app.
var filteredEvents = []int{1, 2, 3, 4, 6, 7, 10, 11, 25, 26, 27}

// installEventFilter drops keyboard and mouse button events that another process
// generated, before the window sees them. Scrolling reveals nothing by itself and
// is commonly rewritten by mouse utilities, so it is let through.
func (g *Guard) installEventFilter() {
	var mask uint64
	for _, eventType := range filteredEvents {
		mask |= 1 << eventType
	}
	block := objc.NewBlock(func(_ objc.Block, event objc.ID) objc.ID { return g.filter(event) })
	objc.ID(objc.GetClass("NSEvent")).Send(sel("addLocalMonitorForEventsMatchingMask:handler:"), mask, block)
}

func (g *Guard) filter(event objc.ID) objc.ID {
	cg := objc.Send[uintptr](event, sel("CGEvent"))
	if cg == 0 || cgEventGetIntegerValueField(cg, eventSourcePID) == 0 {
		return event
	}
	g.blocked.Add(1)
	go g.onChange()
	return 0
}

// installCloseHooks asks AllowClose before the window closes or the app quits.
func (g *Guard) installCloseHooks(win objc.ID) error {
	const terminateCancel, terminateNow = uint(0), uint(1)
	app := objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
	if d := app.Send(sel("delegate")); d != 0 {
		imp := objc.NewIMP(func(_ objc.ID, _ objc.SEL, _ objc.ID) uint {
			if g.confirmClose() {
				return terminateNow
			}
			return terminateCancel
		})
		d.Class().AddMethod(sel("applicationShouldTerminate:"), imp, "Q@:@")
		app.Send(sel("setDelegate:"), d) // makes AppKit look up the methods again
	}

	current := win.Send(sel("delegate"))
	if current == 0 {
		return nil
	}
	shouldClose := sel("windowShouldClose:")
	class, err := objc.RegisterClass("YamCheckWindowDelegate", current.Class(), nil, nil, []objc.MethodDef{{
		Cmd: shouldClose,
		Fn: func(self objc.ID, _ objc.SEL, w objc.ID) bool {
			return g.confirmClose() && objc.SendSuper[bool](self, shouldClose, w)
		},
	}})
	if err != nil {
		return fmt.Errorf("install close confirmation: %w", err)
	}
	g.delegate = objc.ID(class).Send(sel("new"))
	win.Send(sel("setDelegate:"), g.delegate)
	return nil
}

func (g *Guard) confirmClose() bool {
	if !g.allowClose() {
		go g.onChange()
		return false
	}
	g.clip.ClearOwned()
	return true
}

// SetFocused turns secure keyboard entry on while the window has focus, which stops
// other processes from observing key presses. It must run on the main thread.
func (g *Guard) SetFocused(focused bool) {
	if focused == g.secure {
		return
	}
	g.secure = focused
	if focused {
		g.enableSecure()
	} else {
		g.disableSecure()
	}
}
