package selfupdate

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type CheckResult struct {
	CheckedAt time.Time
	Installed string
	Failure   string
}

func (state State) historyPath() string {
	identity := sha256.Sum256([]byte(state.executable))
	return filepath.Join(state.directory, fmt.Sprintf("result-%x.json", identity))
}

func (state State) LastResult() (CheckResult, error) {
	var result CheckResult
	data, err := os.ReadFile(state.historyPath())
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	err = json.Unmarshal(data, &result)
	return result, err
}

func (state State) saveResult(result CheckResult) error {
	data, err := json.Marshal(result)
	if err != nil {
		return err
	}
	return saveAtomic(state.historyPath(), data)
}

func saveAtomic(path string, data []byte) error {
	staged, err := os.CreateTemp(filepath.Dir(path), ".result-*")
	if err != nil {
		return err
	}
	defer os.Remove(staged.Name())
	_, writeErr := staged.Write(data)
	if err := errors.Join(writeErr, staged.Close()); err != nil {
		return err
	}
	return os.Rename(staged.Name(), path)
}
