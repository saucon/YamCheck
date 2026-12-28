package guard

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego/objc"
)

const (
	textType = "public.utf8-plain-text"
	// Clipboard managers that follow nospasteboard.org skip these types.
	concealedType = "org.nspasteboard.ConcealedType"
	transientType = "org.nspasteboard.TransientType"
	// currentHostOnly keeps the content away from Universal Clipboard.
	currentHostOnly = uint(1)
)

const (
	// ClipboardTTL is how long a copied secret waits to be pasted.
	ClipboardTTL = 30 * time.Second
	// pasteGrace is the time between the first read and clearing. A single paste in a
	// browser can read the clipboard several times.
	pasteGrace = time.Second
)

// Clipboard is the system clipboard with secret-aware writes. A copied secret is only
// promised to macOS and handed over when a program reads it. That makes the first read
// visible, and the clipboard is cleared right after it.
type Clipboard struct {
	board      func() objc.ID
	ttl, grace time.Duration
	now        func() time.Time

	mu    sync.Mutex // guards the pasteboard and the fields up to timer
	owned int        // change count of our last write, -1 if none
	timer *time.Timer

	// macOS asks for the text on the main thread, possibly while mu is held elsewhere,
	// so the promise has its own lock, which is never held during a system call.
	promise struct {
		sync.Mutex
		provider objc.ID
		item     objc.ID
		text     string
		taken    bool
	}
	notify         atomic.Pointer[func()]
	taken, expired atomic.Int64
}

// NewClipboard returns the general macOS clipboard.
func NewClipboard() *Clipboard {
	return newClipboard(func() objc.ID {
		return objc.ID(objc.GetClass("NSPasteboard")).Send(sel("generalPasteboard"))
	}, ClipboardTTL)
}

func newClipboard(board func() objc.ID, ttl time.Duration) *Clipboard {
	return &Clipboard{board: board, ttl: ttl, grace: pasteGrace, now: time.Now, owned: -1}
}

// OnChange sets a function to call after a copy was read or expired. It runs on its
// own goroutine.
func (c *Clipboard) OnChange(f func()) { c.notify.Store(&f) }

// Taken counts the copies that another program has read.
func (c *Clipboard) Taken() int { return int(c.taken.Load()) }

// Expired counts the copies that were cleared without having been read.
func (c *Clipboard) Expired() int { return int(c.expired.Load()) }

func (c *Clipboard) changed() {
	if f := c.notify.Load(); f != nil {
		go (*f)()
	}
}

// Read returns the clipboard text, or "" if there is none.
func (c *Clipboard) Read() (text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	withPool(func() {
		if c.isOwned() { // our own promise: no need to ask the system
			c.promise.Lock()
			defer c.promise.Unlock()
			text = c.promise.text
			return
		}
		if s := c.board().Send(sel("stringForType:"), nsString(textType)); s != 0 {
			text = objc.Send[string](s, sel("UTF8String"))
			if objc.Send[int](s, sel("lengthOfBytesUsingEncoding:"), uint(4)) != len(text) {
				text += "\x00" // C strings end at the first NUL: let the caller notice
			}
		}
	})
	return text
}

// Write copies a secret for one paste: hidden from clipboard managers and other
// devices, cleared after the first read or after the TTL, whichever comes first.
func (c *Clipboard) Write(text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	withPool(func() {
		item := objc.ID(objc.GetClass("NSPasteboardItem")).Send(sel("new"))
		item.Send(sel("setString:forType:"), nsString(""), nsString(concealedType))
		item.Send(sel("setString:forType:"), nsString(""), nsString(transientType))
		types := objc.ID(objc.GetClass("NSArray")).Send(sel("arrayWithObject:"), nsString(textType))
		item.Send(sel("setDataProvider:forTypes:"), c.provider(), types)
		c.setPromise(item, text)

		b := c.board()
		b.Send(sel("prepareForNewContentsWithOptions:"), currentHostOnly)
		b.Send(sel("writeObjects:"), objc.ID(objc.GetClass("NSArray")).Send(sel("arrayWithObject:"), item))
		c.owned = objc.Send[int](b, sel("changeCount"))
		item.Send(sel("release"))
	})
	if c.timer != nil {
		c.timer.Stop()
	}
	// Timers stand still while the Mac sleeps, so the deadline is checked against the
	// wall clock every second.
	deadline := c.now().Add(c.ttl).Round(0)
	c.timer = time.AfterFunc(min(c.ttl, time.Second), func() { c.expireAt(deadline, text) })
}

func (c *Clipboard) expireAt(deadline time.Time, text string) {
	if left := deadline.Sub(c.now().Round(0)); left > 0 {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.timer.Reset(min(left, time.Second))
		return
	}
	c.expire()
}

func (c *Clipboard) setPromise(item objc.ID, text string) {
	c.promise.Lock()
	defer c.promise.Unlock()
	c.promise.item, c.promise.text, c.promise.taken = item, text, false
}

// fulfill hands the promised text to the program that reads the clipboard.
func (c *Clipboard) fulfill(item objc.ID, kind objc.ID) {
	c.promise.Lock()
	if item != c.promise.item || c.promise.text == "" {
		c.promise.Unlock()
		return
	}
	text, first := c.promise.text, !c.promise.taken
	c.promise.taken = true
	c.promise.Unlock()

	withPool(func() { item.Send(sel("setString:forType:"), nsString(text), kind) })
	if first {
		c.taken.Add(1)
		c.changed()
		time.AfterFunc(c.grace, func() { c.clearItem(item) })
	}
}

// clearItem clears the clipboard if it still holds the given copy.
func (c *Clipboard) clearItem(item objc.ID) {
	c.promise.Lock()
	current := c.promise.item == item
	c.promise.Unlock()
	if current {
		c.ClearOwned()
	}
}

func (c *Clipboard) expire() {
	c.promise.Lock()
	unread := c.promise.text != "" && !c.promise.taken
	c.promise.Unlock()
	if c.clearOwned() && unread {
		c.expired.Add(1)
		c.changed()
	}
}

// Clear empties the clipboard.
func (c *Clipboard) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clear()
}

// ClearOwned empties the clipboard only if it still holds what Write put there.
func (c *Clipboard) ClearOwned() { c.clearOwned() }

func (c *Clipboard) clearOwned() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	owned := false
	withPool(func() { owned = c.isOwned() })
	if owned {
		c.clear()
		return true
	}
	c.setPromise(0, "") // something else was copied, so our text is not needed anymore
	return false
}

func (c *Clipboard) isOwned() bool {
	return c.owned >= 0 && objc.Send[int](c.board(), sel("changeCount")) == c.owned
}

func (c *Clipboard) clear() {
	c.setPromise(0, "")
	withPool(func() { c.board().Send(sel("clearContents")) })
	c.owned = -1
}

func (c *Clipboard) hasType(name string) (found bool) {
	withPool(func() {
		types := c.board().Send(sel("types"))
		found = objc.Send[bool](types, sel("containsObject:"), nsString(name))
	})
	return found
}

// providers maps the Objective-C objects that macOS calls back to their clipboard.
var providers sync.Map

var providerClass = sync.OnceValue(func() objc.Class {
	var protocols []*objc.Protocol
	if p := objc.GetProtocol("NSPasteboardItemDataProvider"); p != nil {
		protocols = append(protocols, p)
	}
	class, err := objc.RegisterClass("YamCheckClipboardProvider", objc.GetClass("NSObject"), protocols, nil, []objc.MethodDef{{
		Cmd: sel("pasteboard:item:provideDataForType:"),
		Fn: func(self objc.ID, _ objc.SEL, _, item, kind objc.ID) {
			if c, ok := providers.Load(self); ok {
				c.(*Clipboard).fulfill(item, kind)
			}
		},
	}})
	if err != nil {
		// Without it secrets could only be copied in the open.
		panic("guard: cannot register the clipboard provider: " + err.Error())
	}
	return class
})

// provider returns the callback object, which lives as long as the process.
func (c *Clipboard) provider() objc.ID {
	c.promise.Lock()
	defer c.promise.Unlock()
	if c.promise.provider == 0 {
		c.promise.provider = objc.ID(providerClass()).Send(sel("new"))
		providers.Store(c.promise.provider, c)
	}
	return c.promise.provider
}
