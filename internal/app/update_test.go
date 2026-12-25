package app

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	t.Parallel()

	cases := []struct {
		a, b string
		want int
	}{
		{"0.3.2", "v0.4.0", -1},
		{"v0.4.0", "0.4.0", 0},
		{"0.5.0", "v0.4.9", 1},
		{"1.0.0", "v1.0.0-rc1", 0},
	}

	for _, tc := range cases {
		got, err := compareSemver(tc.a, tc.b)
		if err != nil {
			t.Fatalf("compareSemver(%q, %q) err: %v", tc.a, tc.b, err)
		}

		if got != tc.want {
			t.Fatalf("compareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestUpdateWhenNotInstalled(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	env := func(k string) (string, bool) {
		if k == "LOCALAPPDATA" || k == "HOME" {
			return tmp, true
		}

		return "", false
	}

	var stdout bytes.Buffer
	err := runUpdateWithConfig(context.Background(), http.DefaultClient, Deps{
		Stdout: &stdout,
		Getenv: env,
	}, updateConfig{
		releaseURL:      "http://127.0.0.1:0/never-called",
		downloadBaseURL: "http://127.0.0.1:0",
		currentVersion:  "0.4.0",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(stdout.String(), "not installed") {
		t.Fatalf("expected not installed message, got %q", stdout.String())
	}
}

func TestUpdateSameAsReleaseSelfCopiesFromDifferentPath(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	env := func(k string) (string, bool) {
		if k == "LOCALAPPDATA" || k == "HOME" {
			return tmp, true
		}

		return "", false
	}

	dir, err := installDir(env)
	if err != nil {
		t.Fatalf("installDir: %v", err)
	}

	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	dst := filepath.Join(dir, binaryName())
	if err := os.WriteFile(dst, []byte("old-binary"), 0o755); err != nil {
		t.Fatalf("write old dst: %v", err)
	}

	src := filepath.Join(tmp, "downloaded-ipoke")
	if err := os.WriteFile(src, []byte("new-binary"), 0o755); err != nil {
		t.Fatalf("write src: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://github.com/jetzed/ipoke/releases/tag/v0.4.0", http.StatusFound)
	}))
	defer srv.Close()

	var stdout bytes.Buffer
	err = runUpdateWithConfig(context.Background(), srv.Client(), Deps{
		Stdout:  &stdout,
		Getenv:  env,
		ExePath: func() (string, error) { return src, nil },
	}, updateConfig{
		releaseURL:      srv.URL,
		downloadBaseURL: srv.URL,
		currentVersion:  "0.4.0",
	})
	if err != nil {
		t.Fatalf("update failed: %v", err)
	}

	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("read dst: %v", err)
	}

	if string(got) != "new-binary" {
		t.Fatalf("expected dst to be updated with new-binary, got %q", string(got))
	}
}

func TestUpdateDownloadsVerifiesAndReplaces(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	env := func(k string) (string, bool) {
		if k == "LOCALAPPDATA" || k == "HOME" {
			return tmp, true
		}

		return "", false
	}

	dir, err := installDir(env)
	if err != nil {
		t.Fatalf("installDir: %v", err)
	}

	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	binName := binaryName()
	dst := filepath.Join(dir, binName)
	if err := os.WriteFile(dst, []byte("v0.3.0-bin"), 0o755); err != nil {
		t.Fatalf("write old dst: %v", err)
	}

	ext := "tar.gz"
	if runtime.GOOS == "windows" {
		ext = "zip"
	}

	archiveName := fmt.Sprintf("ipoke_0.5.0_%s_%s.%s", runtime.GOOS, runtime.GOARCH, ext)
	archiveBytes := buildTestArchive(t, archiveName, binName, []byte("v0.5.0-bin"))
	sum := sha256.Sum256(archiveBytes)
	checksumLine := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), archiveName)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			http.Redirect(w, r, "https://github.com/jetzed/ipoke/releases/tag/v0.5.0", http.StatusFound)
		case "/download/v0.5.0/" + archiveName:
			_, _ = w.Write(archiveBytes)
		case "/download/v0.5.0/checksums.txt":
			_, _ = w.Write([]byte(checksumLine))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	var stdout bytes.Buffer
	err = runUpdateWithConfig(context.Background(), srv.Client(), Deps{
		Stdout:  &stdout,
		Getenv:  env,
		ExePath: func() (string, error) { return dst, nil },
	}, updateConfig{
		releaseURL:      srv.URL + "/latest",
		downloadBaseURL: srv.URL + "/download",
		currentVersion:  "0.3.0",
	})
	if err != nil {
		t.Fatalf("update failed: %v", err)
	}

	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("read dst: %v", err)
	}

	if string(got) != "v0.5.0-bin" {
		t.Fatalf("expected v0.5.0-bin, got %q", string(got))
	}
}

func buildTestArchive(t *testing.T, archiveName, binName string, content []byte) []byte {
	t.Helper()

	var buf bytes.Buffer
	if strings.HasSuffix(archiveName, ".zip") {
		zw := zip.NewWriter(&buf)
		fw, err := zw.Create(binName)
		if err != nil {
			t.Fatalf("zip create: %v", err)
		}

		if _, err := fw.Write(content); err != nil {
			t.Fatalf("zip write: %v", err)
		}

		if err := zw.Close(); err != nil {
			t.Fatalf("zip close: %v", err)
		}

		return buf.Bytes()
	}

	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	hdr := &tar.Header{
		Name: binName,
		Mode: 0o755,
		Size: int64(len(content)),
	}

	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatalf("tar header: %v", err)
	}

	if _, err := tw.Write(content); err != nil {
		t.Fatalf("tar write: %v", err)
	}

	if err := tw.Close(); err != nil {
		t.Fatalf("tar close: %v", err)
	}

	if err := gz.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}

	return buf.Bytes()
}
