package selfupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

type transition struct {
	From string
	To   string
}

// Keep this record separate from periodic checks, which may run after an upgrade.
func (s State) rememberPrevious(from, to string) error {
	change := transition{strings.TrimPrefix(from, "v"), strings.TrimPrefix(to, "v")}
	data, err := json.Marshal(change)
	if err != nil {
		return err
	}
	return saveAtomic(s.historyPath()+".rollback", data)
}

func (s State) previous(current string) (string, error) {
	data, err := os.ReadFile(s.historyPath() + ".rollback")
	if err != nil {
		return "", fmt.Errorf("no previous release recorded for this executable: %w", err)
	}
	var change transition
	if json.Unmarshal(data, &change) != nil || change.To != strings.TrimPrefix(current, "v") {
		return "", errors.New("rollback record does not match this version")
	}
	before, err := parseVersion(change.From)
	after, currentErr := parseVersion(current)
	if err != nil || currentErr != nil || !newer(after, before) {
		return "", errors.New("invalid previous release")
	}
	return "v" + change.From, nil
}

// Rollback reuses release verification. Never execute a loose backup binary.
func (s State) Rollback(current string) (string, error) {
	return s.rollback(current, githubReleases())
}

func (s State) rollback(current string, source releaseSource) (string, error) {
	lock, err := s.lock()
	if err != nil {
		return "", err
	}
	defer lock.Close()
	tag, err := s.previous(current)
	if err != nil {
		return "", err
	}
	if enabled, err := s.Enabled(); err != nil || enabled {
		return "", errors.New("run clip update --disable before rollback to prevent automatic reinstallation")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	installed, err := source.install(ctx, s.executable, current, tag)
	if err != nil {
		return "", err
	}
	return installed, s.saveResult(CheckResult{CheckedAt: time.Now().UTC(), Installed: installed})
}
