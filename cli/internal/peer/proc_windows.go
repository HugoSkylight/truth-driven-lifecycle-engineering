//go:build windows

package peer

import (
	"os/exec"
	"strconv"
)

func prepareProcessGroup(cmd *exec.Cmd) {
	// Windows process trees are terminated via taskkill /T /F in killProcessTree.
}

func killProcessTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	pid := cmd.Process.Pid
	if pid > 0 {
		_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid)).Run()
	}
	_ = cmd.Process.Kill()
}
