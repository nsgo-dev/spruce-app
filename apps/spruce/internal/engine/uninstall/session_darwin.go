package uninstall

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const appKitPath = "/System/Library/Frameworks/AppKit.framework/AppKit"

// loadAppKit makes AppKit's classes available to the Objective-C runtime (the app has loaded it already, a test has not).
var loadAppKit = sync.OnceValue(func() error {
	if _, err := purego.Dlopen(appKitPath, purego.RTLD_GLOBAL|purego.RTLD_NOW); err != nil {
		return fmt.Errorf("load AppKit: %w", err)
	}
	return nil
})

var (
	selNew             = objc.RegisterName("new")
	selDrain           = objc.RegisterName("drain")
	selSharedWorkspace = objc.RegisterName("sharedWorkspace")
	selRunningApps     = objc.RegisterName("runningApplications")
	selCount           = objc.RegisterName("count")
	selObjectAtIndex   = objc.RegisterName("objectAtIndex:")
	selProcessID       = objc.RegisterName("processIdentifier")
	selBundleURL       = objc.RegisterName("bundleURL")
	selPath            = objc.RegisterName("path")
	selUTF8String      = objc.RegisterName("UTF8String")
	selRunningAppByPID = objc.RegisterName("runningApplicationWithProcessIdentifier:")
	selTerminate       = objc.RegisterName("terminate")
)

// workspace is the session as NSWorkspace and NSRunningApplication know it, called with purego, without cgo; both may be used from any thread.
type workspace struct{}

func systemSession() Session { return workspace{} }

// pooled runs fn with an autorelease pool of its own: pools belong to a thread, and what fn makes is drained before the thread is released.
func pooled(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(selNew)
	defer pool.Send(selDrain)
	fn()
}

func (workspace) Open() ([]OpenApp, error) {
	if err := loadAppKit(); err != nil {
		return nil, err
	}
	var out []OpenApp
	var err error
	pooled(func() {
		ws := objc.ID(objc.GetClass("NSWorkspace")).Send(selSharedWorkspace)
		apps := ws.Send(selRunningApps)
		if apps == 0 {
			err = errors.New("NSWorkspace gave no running applications")
			return
		}
		for i := range objc.Send[uint](apps, selCount) {
			app := apps.Send(selObjectAtIndex, i)
			url := app.Send(selBundleURL)
			if url == 0 {
				continue
			}
			path := url.Send(selPath)
			if path == 0 {
				continue
			}
			pid := int(objc.Send[int32](app, selProcessID))
			// AppKit takes an app off its list as the main run loop turns, which may be after the app went.
			if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
				continue
			}
			out = append(out, OpenApp{PID: pid, Path: objc.Send[string](path, selUTF8String)})
		}
	})
	return out, err
}

func (workspace) Quit(pid int) bool {
	if loadAppKit() != nil {
		return false
	}
	var sent bool
	pooled(func() {
		if app := objc.ID(objc.GetClass("NSRunningApplication")).Send(selRunningAppByPID, int32(pid)); app != 0 {
			sent = objc.Send[bool](app, selTerminate)
		}
	})
	return sent
}
