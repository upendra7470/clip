package selfupdate

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type releaseTransport func(*http.Request) (*http.Response, error)

func (transport releaseTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestUpdateVerifiesAndInstallsOnlyNewerReleases(t *testing.T) {
	const candidate = "new executable"
	asset := assetName()
	checksums := fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(candidate)), asset)
	for _, row := range []struct {
		name, latest, binary, checksums, wantError string
		wantDownload, wantInstall                  bool
	}{
		{name: "verified", latest: "v4.10.0", binary: candidate, checksums: checksums, wantDownload: true, wantInstall: true},
		{name: "unsigned", latest: "v4.10.0", checksums: checksums, wantError: "untrusted signature"},
		{name: "bad checksum", latest: "v4.10.0", binary: "wrong", checksums: checksums, wantDownload: true, wantError: "failed SHA-256"},
		{name: "missing checksum", latest: "v4.10.0", checksums: "", wantError: "does not provide a checksum"},
		{name: "duplicate checksum", latest: "v4.10.0", checksums: checksums + checksums, wantError: "duplicate release checksum"},
		{name: "missing binary", latest: "v4.10.0", checksums: checksums, wantDownload: true, wantError: "HTTP 404"},
		{name: "prerelease", latest: "v5.0.0-rc.1", wantError: "does not have a stable version"},
		{name: "current", latest: "v4.9.0"},
		{name: "older", latest: "v4.8.0"},
	} {
		t.Run(row.name, func(t *testing.T) {
			binaryFetched := false
			const before = "existing executable"
			executable := filepath.Join(t.TempDir(), "clip")
			if err := os.WriteFile(executable, []byte(before), 0755); err != nil {
				t.Fatal(err)
			}
			source := releaseSource{
				verifyChecksums: func(_ context.Context, tag string, data []byte) error {
					if tag != row.latest || string(data) != row.checksums {
						t.Fatalf("verification did not receive the selected tag and checksum bytes")
					}
					if row.name == "unsigned" {
						return errors.New("untrusted signature")
					}
					return nil
				},
				latestURL:   "https://releases.test/latest",
				downloadURL: "https://releases.test/download",
				client: &http.Client{Transport: releaseTransport(func(request *http.Request) (*http.Response, error) {
					response := &http.Response{StatusCode: http.StatusOK}
					var body string
					switch request.URL.Path {
					case "/latest":
						body = fmt.Sprintf(`{"tag_name":%q}`, row.latest)
					case "/download/" + row.latest + "/checksums.txt":
						body = row.checksums
					case "/download/" + row.latest + "/" + asset:
						binaryFetched = true
						body = row.binary
						if body == "" {
							response.StatusCode = http.StatusNotFound
						}
					default:
						t.Fatalf("unexpected request %s", request.URL)
					}
					response.Body = io.NopCloser(strings.NewReader(body))
					return response, nil
				})},
			}
			state := State{directory: t.TempDir(), executable: executable}
			source.beforeInstall = state.rememberPrevious
			tag, err := source.update(context.Background(), executable, "4.9.0")
			if row.wantError == "" && err != nil || row.wantError != "" && (err == nil || !strings.Contains(err.Error(), row.wantError)) {
				t.Fatalf("error = %v, want %q", err, row.wantError)
			}
			if binaryFetched != row.wantDownload {
				t.Fatalf("binary downloaded = %t, want %t", binaryFetched, row.wantDownload)
			}
			wantContent, wantTag := before, ""
			if row.wantInstall {
				wantContent, wantTag = candidate, row.latest
			}
			content, err := os.ReadFile(executable)
			if err != nil || string(content) != wantContent || tag != wantTag {
				t.Fatalf("binary = %q, tag = %q, read error = %v", content, tag, err)
			}
			files, err := os.ReadDir(filepath.Dir(executable))
			if err != nil || len(files) != 1 {
				t.Fatalf("update left files behind: %v, read error = %v", files, err)
			}
			if !row.wantInstall {
				return
			}
			restore := releaseSource{
				downloadURL: source.downloadURL,
				verifyChecksums: func(_ context.Context, tag string, data []byte) error {
					if tag != "v4.9.0" || string(data) != fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(before)), asset) {
						t.Fatalf("unexpected rollback tag or checksum: %s %s", tag, data)
					}
					return nil
				},
				client: &http.Client{Transport: releaseTransport(func(request *http.Request) (*http.Response, error) {
					body := before
					switch request.URL.Path {
					case "/download/v4.9.0/checksums.txt":
						body = fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(before)), asset)
					case "/download/v4.9.0/" + asset:
					default:
						t.Fatalf("unexpected rollback request: %s", request.URL)
					}
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
				})},
			}
			tag, err = state.rollback("4.10.0", restore)
			if err != nil || tag != "v4.9.0" {
				t.Fatalf("rollback = %s, %v", tag, err)
			}
			if restored, err := os.ReadFile(executable); err != nil || string(restored) != before {
				t.Fatalf("restored = %q, %v", restored, err)
			}
		})
	}
}

func TestAutomaticUpdatePreferencesAndCadence(t *testing.T) {
	dir := t.TempDir()
	state := State{executable: filepath.Join(dir, "clip"), directory: filepath.Join(dir, "state")}
	if state.due("4.0.0") {
		t.Fatal("automatic update is due before opt-in")
	}
	if err := state.SetEnabled(true, "4.0.0"); err != nil {
		t.Fatal(err)
	}
	if !state.due("4.0.0") || state.due("dev") {
		t.Fatal("only stable opt-in installations should update")
	}
	other := state
	other.executable += "-other"
	if other.due("4.0.0") {
		t.Fatal("opt-in applied to another executable")
	}

	stamp := state.lastCheck()
	if err := os.WriteFile(stamp, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if state.due("4.0.0") {
		t.Fatal("automatic update is due again immediately")
	}
	old := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(stamp, old, old); err != nil {
		t.Fatal(err)
	}
	if !state.due("4.0.0") {
		t.Fatal("automatic update is not due after 25 hours")
	}
	if err := state.SetEnabled(false, "4.0.0"); err != nil {
		t.Fatal(err)
	}
	if state.due("4.0.0") {
		t.Fatal("automatic update is due after opt-out")
	}
}

func TestReplaceRunningExecutable(t *testing.T) {
	const child = "CLIP_TEST_REPLACE_RUNNING"
	const payload = "replacement contents"
	if os.Getenv(child) == "1" {
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		stage := filepath.Join(filepath.Dir(executable), "staged")
		if err := os.WriteFile(stage, []byte(payload), 0755); err != nil {
			t.Fatal(err)
		}
		if err := replaceExecutable(stage, executable); err != nil {
			t.Fatal(err)
		}
		return
	}

	running, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(running)
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(t.TempDir(), "clip-test")
	if runtime.GOOS == "windows" {
		executable += ".exe"
	}
	if err := os.WriteFile(executable, binary, 0755); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(executable, "-test.run=^TestReplaceRunningExecutable$")
	command.Env = append(os.Environ(), child+"=1")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("running update: %v\n%s", err, output)
	}
	content, err := os.ReadFile(executable)
	if err != nil || string(content) != payload {
		t.Fatalf("replacement was not installed, read error = %v", err)
	}
}

func TestUpdateLockExcludesAnotherProcessHandle(t *testing.T) {
	state := State{directory: t.TempDir()}
	first, err := state.lock()
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := state.lock()
	if err == nil {
		second.Close()
		t.Fatal("acquired an already-held update lock")
	}
}

func TestUpdateHistoryTracksOnlyThisInstallation(t *testing.T) {
	state := State{directory: t.TempDir(), executable: "clip"}
	other := State{directory: state.directory, executable: "other-clip"}
	now := time.Date(2026, time.December, 4, 10, 20, 0, 0, time.UTC)
	records := []CheckResult{
		{CheckedAt: now, Failure: "release binary failed SHA-256 verification"},
		{CheckedAt: now.Add(time.Minute), Installed: "v4.0.0"},
	}
	for _, want := range records {
		if err := state.saveResult(want); err != nil {
			t.Fatal(err)
		}
		got, err := state.LastResult()
		if err != nil || got != want {
			t.Fatalf("history = %#v, want %#v, error = %v", got, want, err)
		}
	}
	got, err := other.LastResult()
	if err != nil || !got.CheckedAt.IsZero() {
		t.Fatalf("another installation reported history %#v, error = %v", got, err)
	}
}

func TestRollbackRequiresAnUpgradeOfThisExecutable(t *testing.T) {
	state := State{directory: t.TempDir(), executable: "clip"}
	if err := state.rememberPrevious("5.4.0", "v5.5.0"); err != nil {
		t.Fatal(err)
	}
	if err := state.saveResult(CheckResult{}); err != nil {
		t.Fatal(err)
	}
	if tag, err := state.previous("5.5.0"); err != nil || tag != "v5.4.0" {
		t.Fatalf("previous = %q, %v", tag, err)
	}
	if _, err := state.previous("5.4.0"); err == nil {
		t.Fatal("stale rollback record accepted")
	}
	state.executable = "other"
	if _, err := state.previous("5.5.0"); err == nil {
		t.Fatal("rollback record shared by different installations")
	}
}
