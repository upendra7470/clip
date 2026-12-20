package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const (
	WorkerFlag    = "--clip-update-worker"
	checkInterval = 24 * time.Hour
)

type State struct {
	executable string
	directory  string
}

func LocalState() (State, error) {
	executable, err := os.Executable()
	if err != nil {
		return State{}, err
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return State{}, err
	}
	return State{executable: executable, directory: filepath.Join(config, "clip", "update")}, nil
}

func (state State) lock() (*os.File, error) {
	if err := os.MkdirAll(state.directory, 0700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(state.directory, "lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := lockFile(lock); err != nil {
		lock.Close()
		return nil, fmt.Errorf("locking Clip updater: %w", err)
	}
	return lock, nil
}

func (state State) SetEnabled(enabled bool, version string) error {
	if enabled {
		if _, err := parseVersion(version); err != nil {
			return err
		}
	}
	lock, err := state.lock()
	if err != nil {
		return err
	}
	defer lock.Close()

	path := filepath.Join(state.directory, "enabled")
	if enabled {
		if err := os.WriteFile(path, []byte(state.executable), 0600); err != nil {
			return err
		}
		return state.clearLastCheck()
	}
	err = os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (state State) clearLastCheck() error {
	err := os.Remove(state.lastCheck())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (state State) Enabled() (bool, error) {
	data, err := os.ReadFile(filepath.Join(state.directory, "enabled"))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return string(data) == state.executable, err
}

func (state State) lastCheck() string {
	return filepath.Join(state.directory, "last-check")
}

func (state State) due(version string) bool {
	if _, err := parseVersion(version); err != nil {
		return false
	}
	enabled, err := state.Enabled()
	if err != nil || !enabled {
		return false
	}
	info, err := os.Stat(state.lastCheck())
	if err != nil {
		return errors.Is(err, os.ErrNotExist)
	}
	now := time.Now()
	return info.ModTime().After(now) || now.Sub(info.ModTime()) >= checkInterval
}

func (state State) StartBackground(version string) {
	if !state.due(version) {
		return
	}
	worker := exec.Command(state.executable, WorkerFlag)
	detach(worker)
	if err := worker.Start(); err == nil {
		// Reap the worker if the foreground operation stays open.
		go func() { _ = worker.Wait() }()
	}
}

func (state State) Apply(version string, automatic bool) (string, error) {
	lock, err := state.lock()
	if err != nil {
		return "", err
	}
	defer lock.Close()
	if automatic {
		if !state.due(version) {
			return "", nil
		}
		// Count attempts, including network failures, to avoid retrying on every command.
		if err := os.WriteFile(state.lastCheck(), nil, 0600); err != nil {
			return "", err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	result := CheckResult{CheckedAt: time.Now().UTC()}
	source := githubReleases()
	source.beforeInstall = state.rememberPrevious
	tag, updateErr := source.update(ctx, state.executable, version)
	result.Installed = tag
	if updateErr != nil {
		var requestErr *url.Error
		if errors.As(updateErr, &requestErr) {
			// Redirects can contain signed asset URLs. Keep them out of persisted diagnostics.
			result.Failure = "Could not complete the GitHub release request"
		} else {
			result.Failure = updateErr.Error()
		}
	}
	if err := state.saveResult(result); err != nil && tag == "" {
		return tag, errors.Join(updateErr, fmt.Errorf("saving update status: %w", err))
	}
	return tag, updateErr
}
