//go:build unix

package procx

import (
	"os/exec"
	"syscall"
)

// killGroup puts the program in its own process group and, on cancel, stops
// the whole group, so helpers the program started do not outlive it.
func killGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
