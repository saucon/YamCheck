package guard

import (
	"sync"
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

// ClipboardTTL is how long a copied secret stays on the clipboard.
const ClipboardTTL = 30 * time.Second

// Clipboard is the system clipboard with secret-aware writes.
type Clipboard struct {
	board func() objc.ID
	ttl   time.Duration

	mu    sync.Mutex
	owned int // change count of our last write, -1 if none
	timer *time.Timer
}

// NewClipboard returns the general macOS clipboard.
func NewClipboard() *Clipboard {
	return newClipboard(func() objc.ID {
		return objc.ID(objc.GetClass("NSPasteboard")).Send(sel("generalPasteboard"))
	}, ClipboardTTL)
}

func newClipboard(board func() objc.ID, ttl time.Duration) *Clipboard {
	return &Clipboard{board: board, ttl: ttl, owned: -1}
}

// Read returns the clipboard text, or "" if there is none.
func (c *Clipboard) Read() (text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	withPool(func() {
		if s := c.board().Send(sel("stringForType:"), nsString(textType)); s != 0 {
			text = objc.Send[string](s, sel("UTF8String"))
		}
	})
	return text
}

// Write copies a secret: hidden from clipboard managers and other devices, and
// cleared after the TTL unless something else was copied meanwhile.
func (c *Clipboard) Write(text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	withPool(func() {
		b := c.board()
		b.Send(sel("prepareForNewContentsWithOptions:"), currentHostOnly)
		b.Send(sel("setString:forType:"), nsString(text), nsString(textType))
		b.Send(sel("setString:forType:"), nsString(""), nsString(concealedType))
		b.Send(sel("setString:forType:"), nsString(""), nsString(transientType))
		c.owned = objc.Send[int](b, sel("changeCount"))
	})
	if c.timer != nil {
		c.timer.Stop()
	}
	c.timer = time.AfterFunc(c.ttl, c.ClearOwned)
}

// Clear empties the clipboard.
func (c *Clipboard) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clear()
}

// ClearOwned empties the clipboard only if it still holds what Write put there.
func (c *Clipboard) ClearOwned() {
	c.mu.Lock()
	defer c.mu.Unlock()
	current := -2
	withPool(func() { current = objc.Send[int](c.board(), sel("changeCount")) })
	if current == c.owned {
		c.clear()
	}
}

func (c *Clipboard) clear() {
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
