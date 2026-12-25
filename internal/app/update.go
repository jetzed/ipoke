package app

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/jetzed/ipoke/internal/version"
)

const (
	defaultLatestReleaseURL = "https://github.com/jetzed/ipoke/releases/latest"
	releaseDownloadBaseURL  = "https://github.com/jetzed/ipoke/releases/download"
	maxArchiveBytes         = 100 * 1024 * 1024
	updateCheckTimeout      = 3 * time.Second
)

func cleanupOldBinary(exePath func() (string, error)) {
	if runtime.GOOS != "windows" || exePath == nil {
		return
	}

	exe, err := exePath()
	if err != nil {
		return
	}

	_ = os.Remove(exe + ".old")
}

func startUpdateCheck(ctx context.Context, client *http.Client) <-chan string {
	ch := make(chan string, 1)

	go func() {
		defer close(ch)

		checkCtx, cancel := context.WithTimeout(ctx, updateCheckTimeout)
		defer cancel()

		tag, err := fetchLatestTag(checkCtx, client, defaultLatestReleaseURL)
		if err != nil {
			return
		}

		if cmp, err := compareSemver(version.Version, tag); err == nil && cmp < 0 {
			ch <- tag
		}
	}()

	return ch
}

type updateConfig struct {
	releaseURL      string
	downloadBaseURL string
	currentVersion  string
}

func runUpdate(ctx context.Context, client *http.Client, deps Deps) error {
	return runUpdateWithConfig(ctx, client, deps, updateConfig{
		releaseURL:      defaultLatestReleaseURL,
		downloadBaseURL: releaseDownloadBaseURL,
		currentVersion:  version.Version,
	})
}

func runUpdateWithConfig(ctx context.Context, client *http.Client, deps Deps, ucfg updateConfig) error {
	pal := newPalette(deps.IsTTY, deps.Getenv)

	dir, err := installDir(deps.Getenv)
	if err != nil {
		return err
	}

	binName := binaryName()
	dst := filepath.Join(dir, binName)

	if _, err := os.Stat(dst); errors.Is(err, os.ErrNotExist) {
		_, _ = fmt.Fprintf(deps.Stdout, "%s IPoke is not installed at %s. Run `ipoke install` first.\n",
			pal.yellow("[!]"), pal.cyan(dst))

		return nil
	} else if err != nil {
		return fmt.Errorf("check installed binary %s: %w", dst, err)
	}

	src, err := deps.ExePath()
	if err != nil {
		return fmt.Errorf("locate executable: %w", err)
	}

	if resolved, resolveErr := filepath.EvalSymlinks(src); resolveErr == nil {
		src = resolved
	}

	latestTag, err := fetchLatestTag(ctx, client, ucfg.releaseURL)
	if err != nil {
		return err
	}

	cmp, err := compareSemver(ucfg.currentVersion, latestTag)
	if err != nil {
		return fmt.Errorf("compare versions (%s vs %s): %w", ucfg.currentVersion, latestTag, err)
	}

	switch {
	case cmp > 0:
		if err := replaceBinary(src, dst, runtime.GOOS); err != nil {
			return fmt.Errorf("copy running binary to %s: %w", dst, err)
		}

		_, _ = fmt.Fprintf(deps.Stdout, "%s Updated %s from running binary (%s, newer than release %s).\n",
			pal.green("[+]"), pal.cyan(dst), ucfg.currentVersion, latestTag)

		return nil
	case cmp == 0:
		if samePath(src, dst) {
			_, _ = fmt.Fprintf(deps.Stdout, "%s IPoke is already up to date (%s).\n",
				pal.green("[+]"), ucfg.currentVersion)

			return nil
		}

		if err := replaceBinary(src, dst, runtime.GOOS); err != nil {
			return fmt.Errorf("copy running binary to %s: %w", dst, err)
		}

		_, _ = fmt.Fprintf(deps.Stdout, "%s Updated %s from running binary (%s).\n",
			pal.green("[+]"), pal.cyan(dst), ucfg.currentVersion)

		return nil
	default:
		return downloadAndReplace(ctx, client, ucfg.downloadBaseURL, latestTag, binName, dst, pal, deps.Stdout)
	}
}

func downloadAndReplace(ctx context.Context, client *http.Client, downloadBaseURL, latestTag, binName, dst string, pal palette, stdout io.Writer) error {
	verNoV := strings.TrimPrefix(latestTag, "v")
	ext := "tar.gz"
	if runtime.GOOS == "windows" {
		ext = "zip"
	}

	archiveName := fmt.Sprintf("ipoke_%s_%s_%s.%s", verNoV, runtime.GOOS, runtime.GOARCH, ext)
	base := strings.TrimRight(downloadBaseURL, "/") + "/" + latestTag
	archiveURL := base + "/" + archiveName
	checksumsURL := base + "/checksums.txt"

	tmpDir, err := os.MkdirTemp("", "ipoke-update-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	archivePath := filepath.Join(tmpDir, archiveName)
	if err := downloadToFile(ctx, client, archiveURL, archivePath); err != nil {
		return fmt.Errorf("download %s: %w", archiveName, err)
	}

	if err := verifyArchiveChecksum(ctx, client, checksumsURL, archiveName, archivePath); err != nil {
		return err
	}

	extractedPath := filepath.Join(tmpDir, binName)
	if err := extractBinary(archivePath, binName, extractedPath); err != nil {
		return err
	}

	if err := replaceBinary(extractedPath, dst, runtime.GOOS); err != nil {
		return fmt.Errorf("replace installed binary %s: %w", dst, err)
	}

	_, _ = fmt.Fprintf(stdout, "%s Updated %s to %s.\n", pal.green("[+]"), pal.cyan(dst), latestTag)

	return nil
}

func fetchLatestTag(ctx context.Context, client *http.Client, releaseURL string) (string, error) {
	noRedirect := *client
	noRedirect.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseURL, nil)
	if err != nil {
		return "", err
	}

	resp, err := noRedirect.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch latest release: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusFound && resp.StatusCode != http.StatusMovedPermanently && resp.StatusCode != http.StatusTemporaryRedirect {
		return "", fmt.Errorf("fetch latest release: unexpected status %s", resp.Status)
	}

	loc := resp.Header.Get("Location")
	_, tag, ok := strings.Cut(loc, "/releases/tag/")
	if !ok || strings.TrimSpace(tag) == "" {
		return "", fmt.Errorf("fetch latest release: unexpected redirect %q", loc)
	}

	return strings.TrimSpace(tag), nil
}

func downloadToFile(ctx context.Context, client *http.Client, url, dstPath string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %s", resp.Status)
	}

	out, err := os.Create(filepath.Clean(dstPath))
	if err != nil {
		return err
	}

	if _, err := io.Copy(out, io.LimitReader(resp.Body, maxArchiveBytes)); err != nil {
		_ = out.Close()

		return err
	}

	return out.Close()
}

func verifyArchiveChecksum(ctx context.Context, client *http.Client, checksumsURL, archiveName, archivePath string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, checksumsURL, nil)
	if err != nil {
		return err
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("download checksums.txt: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download checksums.txt: unexpected status %s", resp.Status)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return fmt.Errorf("read checksums.txt: %w", err)
	}

	expected := ""
	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == archiveName {
			expected = strings.ToLower(fields[0])

			break
		}
	}

	if expected == "" {
		return fmt.Errorf("checksum for %s not found in checksums.txt", archiveName)
	}

	f, err := os.Open(filepath.Clean(archivePath))
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}

	actual := hex.EncodeToString(h.Sum(nil))
	if actual != expected {
		return fmt.Errorf("checksum mismatch for %s: got %s want %s", archiveName, actual, expected)
	}

	return nil
}

func extractBinary(archivePath, binName, dstPath string) error {
	if strings.HasSuffix(archivePath, ".zip") {
		return extractFromZip(archivePath, binName, dstPath)
	}

	return extractFromTarGz(archivePath, binName, dstPath)
}

func extractFromZip(archivePath, binName, dstPath string) error {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()

	for _, f := range r.File {
		if filepath.Base(f.Name) != binName {
			continue
		}

		rc, err := f.Open()
		if err != nil {
			return err
		}
		defer func() { _ = rc.Close() }()

		return writeStreamToFile(rc, dstPath, binMode)
	}

	return fmt.Errorf("binary %s not found in archive %s", binName, archivePath)
}

func extractFromTarGz(archivePath, binName, dstPath string) error {
	f, err := os.Open(filepath.Clean(archivePath))
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}

		if hdr.Typeflag == tar.TypeReg && filepath.Base(hdr.Name) == binName {
			return writeStreamToFile(tr, dstPath, binMode)
		}
	}

	return fmt.Errorf("binary %s not found in archive %s", binName, archivePath)
}

func writeStreamToFile(r io.Reader, dstPath string, mode os.FileMode) error {
	out, err := os.OpenFile(filepath.Clean(dstPath), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}

	if _, err := io.Copy(out, io.LimitReader(r, maxArchiveBytes)); err != nil {
		_ = out.Close()

		return err
	}

	return out.Close()
}

func replaceBinary(src, dst, goos string) error {
	err := copyFileAtomic(src, dst, binMode)
	if err == nil || goos != "windows" {
		return err
	}

	// On Windows a running executable cannot be overwritten directly; rename it aside first.
	aside := dst + ".old"
	_ = os.Remove(aside)
	if renameErr := os.Rename(dst, aside); renameErr != nil {
		return err
	}

	if copyErr := copyFileAtomic(src, dst, binMode); copyErr != nil {
		_ = os.Rename(aside, dst)

		return copyErr
	}

	return nil
}

func compareSemver(a, b string) (int, error) {
	pa, err := parseSemverParts(a)
	if err != nil {
		return 0, err
	}

	pb, err := parseSemverParts(b)
	if err != nil {
		return 0, err
	}

	for i := range pa {
		if pa[i] < pb[i] {
			return -1, nil
		}
		if pa[i] > pb[i] {
			return 1, nil
		}
	}

	return 0, nil
}

func parseSemverParts(s string) ([3]int, error) {
	var parts [3]int
	clean := strings.TrimPrefix(strings.TrimSpace(s), "v")
	if core, _, ok := strings.Cut(clean, "-"); ok {
		clean = core
	}

	segs := strings.Split(clean, ".")
	if len(segs) != 3 {
		return parts, fmt.Errorf("invalid semver %q", s)
	}

	for i, seg := range segs {
		n, err := strconv.Atoi(seg)
		if err != nil || n < 0 {
			return parts, fmt.Errorf("invalid semver %q", s)
		}

		parts[i] = n
	}

	return parts, nil
}
