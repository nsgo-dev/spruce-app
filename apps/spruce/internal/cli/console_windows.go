//go:build windows

package cli

import (
	"os"
	"sync/atomic"

	"golang.org/x/sys/windows"
)

// attachParentProcess is ATTACH_PARENT_PROCESS, (DWORD)-1.
const attachParentProcess = ^uint32(0)

var (
	kernel32                  = windows.NewLazySystemDLL("kernel32.dll")
	procAttachConsole         = kernel32.NewProc("AttachConsole")
	procSetConsoleCtrlHandler = kernel32.NewProc("SetConsoleCtrlHandler")
)

// interrupts receives the first event of the console AttachConsole joined that asks the program to stop.
var interrupts = make(chan struct{}, 1)

var interrupted atomic.Bool

// Interrupted receives once when the console asks the program to stop: Ctrl+C, Ctrl+Break, its window closed, the user logging off. Joining a console drops the handler the Go runtime sets as the program starts, so os/signal never hears these.
func Interrupted() <-chan struct{} { return interrupts }

// consoleEvent is the handler of the console's events. The first Ctrl+C or Ctrl+Break only reports itself, and the next ends the program as Windows does without a handler. After any other event Windows ends the program once the handler returns, so it does not, which leaves the program the seconds Windows gives it to finish.
func consoleEvent(event uint32) uintptr {
	first := interrupted.CompareAndSwap(false, true)
	if first {
		interrupts <- struct{}{}
	}
	if event != windows.CTRL_C_EVENT && event != windows.CTRL_BREAK_EVENT {
		select {}
	}
	if first {
		return 1
	}
	return 0
}

// AttachConsole gives the command line the console of the shell that started it. Spruce.exe is linked as a GUI program (-H=windowsgui), which Windows starts without a console, so its standard output and error go nowhere unless they were redirected. It attaches to the parent's console, which also makes the console's Ctrl+C reach it (Interrupted), and reopens on CONOUT$ those that need it (see stdStream); output forwarded to a pipe, a file or a working console, as Spruce.com forwards it, is kept. Nothing happens when the parent has no console. main calls it before writing anything.
func AttachConsole() {
	out, errOut := streamOf(os.Stdout), streamOf(os.Stderr)
	if ok, _, _ := procAttachConsole.Call(uintptr(attachParentProcess)); ok == 0 {
		return
	}
	// Without the handler Ctrl+C ends the program at once, as it does before attaching.
	_, _, _ = procSetConsoleCtrlHandler.Call(windows.NewCallback(consoleEvent), 1)
	if out.reopens(streamOf(os.Stdout)) {
		if f, err := os.OpenFile("CONOUT$", conoutFlags, 0); err == nil {
			os.Stdout = f
		}
	}
	if errOut.reopens(streamOf(os.Stderr)) {
		if f, err := os.OpenFile("CONOUT$", conoutFlags, 0); err == nil {
			os.Stderr = f
		}
	}
}

// streamOf tells what f, a standard file, goes to.
func streamOf(f *os.File) stdStream {
	if f == nil {
		return stdStream{}
	}
	h := f.Fd()
	t, err := windows.GetFileType(windows.Handle(h))
	var mode uint32
	return stdStream{
		redirected: redirected(h, t, err),
		console:    windows.GetConsoleMode(windows.Handle(h), &mode) == nil,
	}
}
