package update

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	// checksumsAsset lists the SHA-256 of every binary of a release, one
	// "<hash>  <file name>" per line.
	checksumsAsset = "checksums.txt"
	// checksumsLimit is the most of it that is read, in bytes.
	checksumsLimit = 1 << 20
)

// publishedChecksum returns the SHA-256 the release states for an asset. A
// release that states none is not installed.
func publishedChecksum(assets []releaseAsset, name string) (string, error) {
	for _, asset := range assets {
		if asset.Name != checksumsAsset {
			continue
		}
		list, err := fetchChecksums(asset.BrowserDownloadURL)
		if err != nil {
			return "", err
		}
		for _, line := range strings.Split(list, "\n") {
			fields := strings.Fields(line)
			if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
				return strings.ToLower(fields[0]), nil
			}
		}
		return "", fmt.Errorf("%s does not list %s", checksumsAsset, name)
	}
	return "", errors.New("the release has no " + checksumsAsset)
}

func fetchChecksums(url string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "TwitchChannelPointsMiner-Updater")
	resp, err := newHTTPClient(15 * time.Second).Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch %s: %w", checksumsAsset, err)
	}
	defer resp.Body.Close()
	if !isSuccess(resp.StatusCode) {
		return "", fmt.Errorf("fetch %s: unexpected status %s", checksumsAsset, resp.Status)
	}
	list, err := io.ReadAll(io.LimitReader(resp.Body, checksumsLimit))
	if err != nil {
		return "", fmt.Errorf("fetch %s: %w", checksumsAsset, err)
	}
	return string(list), nil
}

// verifyChecksum fails unless the file has the wanted SHA-256.
func verifyChecksum(path, want string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return err
	}
	if got := hex.EncodeToString(hash.Sum(nil)); got != want {
		return fmt.Errorf("the download has SHA-256 %s, but the release states %s", got, want)
	}
	return nil
}
