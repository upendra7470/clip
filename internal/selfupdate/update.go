package selfupdate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	maxMetadata = 1 << 20
	maxBinary   = 512 << 20
)

var stableVersion = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func parseVersion(version string) ([3]uint64, error) {
	var result [3]uint64
	match := stableVersion.FindStringSubmatch(version)
	if match == nil {
		return result, fmt.Errorf("%q is not a stable release version", version)
	}
	for index, part := range match[1:] {
		number, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return result, err
		}
		result[index] = number
	}
	return result, nil
}

func newer(candidate, current [3]uint64) bool {
	for index := range candidate {
		if candidate[index] != current[index] {
			return candidate[index] > current[index]
		}
	}
	return false
}

type releaseSource struct {
	verifyChecksums func(context.Context, string, []byte) error
	beforeInstall   func(string, string) error
	client          *http.Client
	latestURL       string
	downloadURL     string
}

func githubReleases() releaseSource {
	source := releaseSource{
		client: &http.Client{
			Timeout: 7 * time.Minute,
			CheckRedirect: func(req *http.Request, previous []*http.Request) error {
				hostname := req.URL.Hostname()
				if req.URL.Scheme != "https" || (hostname != "api.github.com" && hostname != "github.com" && hostname != "release-assets.githubusercontent.com" && hostname != "objects.githubusercontent.com") {
					return errors.New("unexpected release download redirect")
				}
				if len(previous) >= 10 {
					return errors.New("too many release download redirects")
				}
				return nil
			},
		},
		latestURL:   "https://api.github.com/repos/upendra7470/clip/releases/latest",
		downloadURL: "https://github.com/upendra7470/clip/releases/download",
	}
	source.verifyChecksums = source.verifyReleaseChecksums
	return source
}

func (source releaseSource) open(ctx context.Context, url string) (io.ReadCloser, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "Clip-Self-Update")
	response, err := source.client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("GitHub release request returned HTTP %d", response.StatusCode)
	}
	return response.Body, nil
}

func (source releaseSource) metadata(ctx context.Context, url string) ([]byte, error) {
	body, err := source.open(ctx, url)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxMetadata+1))
	if err == nil && len(data) > maxMetadata {
		return nil, errors.New("release metadata exceeds size limit")
	}
	return data, err
}

func assetName() string {
	name := "clip_" + runtime.GOOS + "_" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

func assetChecksum(data []byte, asset string) ([]byte, error) {
	var checksum []byte
	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || strings.TrimPrefix(fields[1], "*") != asset {
			continue
		}
		match, err := hex.DecodeString(fields[0])
		if err != nil || len(match) != sha256.Size || checksum != nil {
			return nil, fmt.Errorf("invalid or duplicate release checksum for %s", asset)
		}
		checksum = match
	}
	if checksum == nil {
		return nil, fmt.Errorf("release does not provide a checksum for %s", asset)
	}
	return checksum, nil
}

// update returns the installed release tag, or an empty string if already current.
func (source releaseSource) update(ctx context.Context, executable, currentVersion string) (string, error) {
	current, err := parseVersion(currentVersion)
	if err != nil {
		return "", err
	}
	data, err := source.metadata(ctx, source.latestURL)
	if err != nil {
		return "", fmt.Errorf("checking latest release: %w", err)
	}
	var release struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if err := json.Unmarshal(data, &release); err != nil {
		return "", fmt.Errorf("reading release metadata: %w", err)
	}
	candidate, err := parseVersion(release.Tag)
	if err != nil || release.Draft || release.Prerelease {
		return "", errors.New("latest GitHub release does not have a stable version")
	}
	if !newer(candidate, current) {
		return "", nil
	}

	return source.install(ctx, executable, currentVersion, release.Tag)
}

func (source releaseSource) install(ctx context.Context, executable, currentVersion, tag string) (string, error) {
	if _, err := parseVersion(tag); err != nil {
		return "", err
	}
	original, err := os.Lstat(executable)
	if err != nil {
		return "", err
	}
	if !original.Mode().IsRegular() {
		return "", errors.New("installed Clip executable must be a regular file")
	}
	asset := assetName()
	releaseURL := source.downloadURL + "/" + tag + "/"
	checksums, err := source.metadata(ctx, releaseURL+"checksums.txt")
	if err != nil {
		return "", fmt.Errorf("downloading checksums: %w", err)
	}
	if source.verifyChecksums == nil {
		return "", errors.New("release checksum verification is unavailable")
	}
	if err := source.verifyChecksums(ctx, tag, checksums); err != nil {
		return "", fmt.Errorf("verifying signed release checksums: %w", err)
	}
	expected, err := assetChecksum(checksums, asset)
	if err != nil {
		return "", err
	}
	stage, err := os.CreateTemp(filepath.Dir(executable), ".clip-update-*")
	if err != nil {
		return "", fmt.Errorf("staging update beside Clip: %w", err)
	}
	defer os.Remove(stage.Name())
	err = source.download(ctx, releaseURL+asset, stage, expected, original.Mode().Perm())
	closeErr := stage.Close()
	if err := errors.Join(err, closeErr); err != nil {
		return "", err
	}
	destination, err := os.Lstat(executable)
	if err != nil || !os.SameFile(original, destination) {
		return "", errors.New("installed Clip changed during the update")
	}
	if source.beforeInstall != nil {
		if err := source.beforeInstall(currentVersion, tag); err != nil {
			return "", fmt.Errorf("saving rollback information: %w", err)
		}
	}
	if err := replaceExecutable(stage.Name(), executable); err != nil {
		return "", fmt.Errorf("replacing installed Clip: %w", err)
	}
	return tag, nil
}

func (source releaseSource) download(ctx context.Context, url string, stage *os.File, expected []byte, mode os.FileMode) error {
	body, err := source.open(ctx, url)
	if err != nil {
		return err
	}
	defer body.Close()
	hash := sha256.New()
	written, err := io.Copy(io.MultiWriter(stage, hash), io.LimitReader(body, maxBinary+1))
	if err != nil {
		return err
	}
	if written == 0 || written > maxBinary {
		return errors.New("release binary size is outside the allowed range")
	}
	if !bytes.Equal(hash.Sum(nil), expected) {
		return errors.New("release binary failed SHA-256 verification")
	}
	if err := stage.Chmod(mode); err != nil {
		return err
	}
	return stage.Sync()
}
