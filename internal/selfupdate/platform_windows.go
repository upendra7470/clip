package selfupdate

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func lockFile(file *os.File) error {
	return windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
}

func detach(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS}
}

func replaceExecutable(stage, destination string) error {
	// Windows permits renaming the running image, but blocks replacing it in place.
	previous := destination + ".clip-previous"
	if err := os.Remove(previous); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("removing previous Clip executable: %w", err)
	}
	if err := os.Rename(destination, previous); err != nil {
		return err
	}
	if err := os.Rename(stage, destination); err != nil {
		if restoreErr := os.Rename(previous, destination); restoreErr != nil {
			return errors.Join(err, fmt.Errorf("restoring previous executable at %s: %w", previous, restoreErr))
		}
		return err
	}
	// If the old process is still running, the backup is removed on the next update.
	_ = os.Remove(previous)
	return nil
}
