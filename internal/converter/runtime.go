// Package converter installs the release's private conversion engine on first use.
package converter

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func Bundled() bool { return len(payload) != 0 }

func Engine() (string, error) {
	root, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return install(filepath.Join(root, "clip", "engines"), payload)
}

// Content addressing lets old and new processes finish independently during an update.
func install(root, data string) (string, error) {
	if data == "" {
		return "", fmt.Errorf("this build has no conversion engine")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	hash := sha256.New()
	if _, err := io.CopyBuffer(hash, io.LimitReader(strings.NewReader(data), int64(len(data))), make([]byte, 64*1024)); err != nil {
		return "", err
	}
	name := fmt.Sprintf("convert-%x", hash.Sum(nil))
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(root, name)
	valid := func() bool {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(data)) {
			return false
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0700 {
			return false
		}
		file, err := os.Open(path)
		if err != nil {
			return false
		}
		defer file.Close()
		digest := sha256.New()
		_, err = io.Copy(digest, io.LimitReader(file, info.Size()+1))
		return err == nil && bytes.Equal(digest.Sum(nil), hash.Sum(nil))
	}
	if valid() {
		return path, nil
	}
	stage, err := os.CreateTemp(root, ".engine-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(stage.Name())
	_, err = io.Copy(stage, strings.NewReader(data))
	if err == nil {
		err = stage.Chmod(0700)
	}
	if closeErr := stage.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	if err := os.Rename(stage.Name(), path); err != nil && !valid() {
		return "", err
	}
	return path, nil
}
