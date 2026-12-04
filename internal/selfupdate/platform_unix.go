//go:build !windows

package selfupdate

import (
	"os"
	"os/exec"
	"syscall"
)

func lockFile(file *os.File) error {
	return syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}

func detach(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func replaceExecutable(stage, destination string) error {
	return os.Rename(stage, destination)
}
