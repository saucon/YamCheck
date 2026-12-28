package guard

import (
	"os"
	"runtime"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// eventSourcePID is kCGEventSourceUnixProcessID: 0 for hardware input, the sender's
// process id for injected input.
const eventSourcePID = uint32(41)

var (
	cgEventGetIntegerValueField func(event uintptr, field uint32) int64
	cgEventSetIntegerValueField func(event uintptr, field uint32, value int64)
	cgEventCreateKeyboardEvent  func(source uintptr, key uint16, down bool) uintptr
	enableSecureEventInput      func() int32
	disableSecureEventInput     func() int32
	ptrace                      func(request, pid int32, addr uintptr, data int32) int32
	sandboxCheck                func(pid int32, operation string, filter int32) int32
)

func init() {
	open := func(path string) uintptr {
		lib, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			// Part of every macOS install. Running without it means running unprotected.
			panic("guard: cannot load " + path)
		}
		return lib
	}
	open("/System/Library/Frameworks/AppKit.framework/AppKit")
	cg := open("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics")
	purego.RegisterLibFunc(&cgEventGetIntegerValueField, cg, "CGEventGetIntegerValueField")
	purego.RegisterLibFunc(&cgEventSetIntegerValueField, cg, "CGEventSetIntegerValueField")
	purego.RegisterLibFunc(&cgEventCreateKeyboardEvent, cg, "CGEventCreateKeyboardEvent")
	carbon := open("/System/Library/Frameworks/Carbon.framework/Carbon")
	purego.RegisterLibFunc(&enableSecureEventInput, carbon, "EnableSecureEventInput")
	purego.RegisterLibFunc(&disableSecureEventInput, carbon, "DisableSecureEventInput")
	system := open("/usr/lib/libSystem.B.dylib")
	purego.RegisterLibFunc(&ptrace, system, "ptrace")
	purego.RegisterLibFunc(&sandboxCheck, system, "sandbox_check")
}

func sel(name string) objc.SEL { return objc.RegisterName(name) }

func nsString(s string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), s)
}

// withPool frees temporary Objective-C objects right after f, so copies of secrets
// do not linger in memory.
func withPool(f func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))
	f()
}

// EnableKeyRepeat makes held letter keys repeat instead of opening the accent menu.
// The setting lives in memory and only for this process. Call it before the window
// opens.
func EnableKeyRepeat() {
	withPool(func() {
		no := objc.ID(objc.GetClass("NSNumber")).Send(sel("numberWithBool:"), false)
		values := objc.ID(objc.GetClass("NSDictionary")).Send(
			sel("dictionaryWithObject:forKey:"), no, nsString(pressAndHold))
		defaults().Send(sel("registerDefaults:"), values)
	})
}

const pressAndHold = "ApplePressAndHoldEnabled"

func defaults() objc.ID {
	return objc.ID(objc.GetClass("NSUserDefaults")).Send(sel("standardUserDefaults"))
}

// bundleVersion returns the version in the Info.plist of the running app, or "" when it
// runs outside an app bundle.
func bundleVersion() (version string) {
	withPool(func() {
		bundle := objc.ID(objc.GetClass("NSBundle")).Send(sel("mainBundle"))
		if v := bundle.Send(sel("objectForInfoDictionaryKey:"), nsString("CFBundleShortVersionString")); v != 0 {
			version = objc.Send[string](v, sel("UTF8String"))
		}
	})
	return version
}

// releasePage is fixed, so no content of the app can become part of a web address.
const releasePage = "https://github.com/saucon/YamCheck/releases/latest"

// openReleasePage asks macOS to show the page in the default browser.
func openReleasePage() (ok bool) {
	withPool(func() {
		url := objc.ID(objc.GetClass("NSURL")).Send(sel("URLWithString:"), nsString(releasePage))
		workspace := objc.ID(objc.GetClass("NSWorkspace")).Send(sel("sharedWorkspace"))
		ok = objc.Send[bool](workspace, sel("openURL:"), url)
	})
	return ok
}

// NetworkBlocked asks the kernel sandbox whether this process may open connections.
func NetworkBlocked() bool {
	return sandboxCheck(int32(os.Getpid()), "network-outbound", 0) != 0 // #nosec G115 -- pids fit in int32
}
