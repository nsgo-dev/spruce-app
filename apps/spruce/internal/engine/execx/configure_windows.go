package execx

import (
	"os/exec"
	"strconv"
	"syscall"

	"golang.org/x/sys/windows"
)

// configure starts cmd without a console window: the app is a GUI process, and console tools such as ipconfig would otherwise flash a window.
func configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

// endTree has cmd's context end the programs cmd started as well.
func endTree(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		configure(kill)
		if err := kill.Run(); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}

// endRest does nothing: once cmd has exited, nothing says which programs it started.
func endRest(*exec.Cmd) {}
