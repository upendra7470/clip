//go:build linux || darwin

package security

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestReadFileBoundedSpecialFilesAndSymlinks(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{fifo, "/dev/zero"} {
		link := filepath.Join(dir, filepath.Base(path)+".link")
		if err := os.Symlink(path, link); err != nil {
			t.Fatal(err)
		}
		for _, candidate := range []string{path, link} {
			if _, err := ReadFileBounded(candidate); err == nil {
				t.Fatalf("accepted special file %s", candidate)
			}
		}
	}
	file, link := filepath.Join(dir, "regular"), filepath.Join(dir, "regular.link")
	if err := os.WriteFile(file, []byte("text"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	data, err := ReadFileBounded(link)
	if err != nil || string(data) != "text" {
		t.Fatalf("regular file link: %q, %v", data, err)
	}
}
