package execx

import (
	"os/exec"
	"syscall"
)

// configure applies platform settings to cmd before it starts; macOS needs none.
func configure(*exec.Cmd) {}

// endTree puts cmd in a process group of its own and has its context end the whole group.
func endTree(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}

// endRest ends what is left of the group of cmd, which has exited. With nothing left there is no such group.
func endRest(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
