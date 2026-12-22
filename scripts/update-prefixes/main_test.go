package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jetzed/ipoke/internal/catalog"
)

func setupFakeRepo(t *testing.T, prefixes, ver, changelog string) string {
	t.Helper()

	root := t.TempDir()
	mustWrite := func(rel, content string) {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", full, err)
		}

		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}

	mustWrite(defaultPrefixRelPath, prefixes)
	mustWrite(defaultVersionRelPath, ver+"\n")
	mustWrite(defaultGoVerRelPath, "package version\n\nvar (\n\tVersion = \""+ver+"\"\n)\n")
	mustWrite(defaultChangelogPath, changelog)

	return root
}

func TestRunNoOpWhenUnchanged(t *testing.T) {
	t.Parallel()

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/goog.json":
			_, _ = w.Write([]byte(`{"prefixes":[{"ipv4Prefix":"142.250.0.0/15"}]}`))
		case "/cloud.json":
			_, _ = w.Write([]byte(`{"prefixes":[]}`))
		}
	}))
	defer srv.Close()

	root := setupFakeRepo(t, "142.250.0.0/15\n", "0.1.0", "# Changelog\n\n## [Unreleased]\n\n## [0.1.0] - 2026-12-22\n")
	ghOut := filepath.Join(root, "gh.out")

	var buf bytes.Buffer
	err := run(context.Background(), []string{
		"--repo-root", root,
		"--goog-url", srv.URL + "/goog.json",
		"--cloud-url", srv.URL + "/cloud.json",
		"--github-output", ghOut,
		"--date", "2026-12-23",
	}, &buf, srv.Client())
	if err != nil {
		t.Fatalf("run() error: %v", err)
	}

	if !strings.Contains(buf.String(), "No changes") {
		t.Errorf("expected no-op output, got %q", buf.String())
	}

	verBytes, _ := os.ReadFile(filepath.Join(root, defaultVersionRelPath))
	if strings.TrimSpace(string(verBytes)) != "0.1.0" {
		t.Errorf("VERSION changed unexpectedly: %q", string(verBytes))
	}

	outBytes, _ := os.ReadFile(ghOut)
	if !strings.Contains(string(outBytes), "changed=false") {
		t.Errorf("expected changed=false in github-output, got %q", string(outBytes))
	}
}

func TestRunBumpsPatchAndUpdatesChangelog(t *testing.T) {
	t.Parallel()

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/goog.json":
			_, _ = w.Write([]byte(`{"prefixes":[{"ipv4Prefix":"142.250.0.0/15"},{"ipv4Prefix":"172.217.0.0/16"}]}`))
		case "/cloud.json":
			_, _ = w.Write([]byte(`{"prefixes":[]}`))
		}
	}))
	defer srv.Close()

	root := setupFakeRepo(t, "142.250.0.0/15\n", "0.1.0", "# Changelog\n\n## [Unreleased]\n\n## [0.1.0] - 2026-12-22\n")
	ghOut := filepath.Join(root, "gh.out")

	var buf bytes.Buffer
	err := run(context.Background(), []string{
		"--repo-root", root,
		"--goog-url", srv.URL + "/goog.json",
		"--cloud-url", srv.URL + "/cloud.json",
		"--github-output", ghOut,
		"--date", "2026-12-23",
	}, &buf, srv.Client())
	if err != nil {
		t.Fatalf("run() error: %v", err)
	}

	verBytes, _ := os.ReadFile(filepath.Join(root, defaultVersionRelPath))
	if strings.TrimSpace(string(verBytes)) != "0.1.1" {
		t.Errorf("VERSION = %q, want 0.1.1", string(verBytes))
	}

	goVerBytes, _ := os.ReadFile(filepath.Join(root, defaultGoVerRelPath))
	if !strings.Contains(string(goVerBytes), `Version = "0.1.1"`) {
		t.Errorf("version.go not updated: %s", string(goVerBytes))
	}

	clBytes, _ := os.ReadFile(filepath.Join(root, defaultChangelogPath))
	if !strings.Contains(string(clBytes), "## [0.1.1] - 2026-12-23") || !strings.Contains(string(clBytes), "+1/-0 subnets, 2 total") {
		t.Errorf("CHANGELOG.md unexpected:\n%s", string(clBytes))
	}

	outBytes, _ := os.ReadFile(ghOut)
	if !strings.Contains(string(outBytes), "changed=true") || !strings.Contains(string(outBytes), "version=0.1.1") {
		t.Errorf("github-output unexpected: %q", string(outBytes))
	}
}

func TestSubtractCloudRemovesDNSAndOverlaps(t *testing.T) {
	t.Parallel()

	googJSON := []byte(`{"prefixes":[
		{"ipv4Prefix":"8.8.8.0/24"},
		{"ipv4Prefix":"8.8.4.0/24"},
		{"ipv4Prefix":"34.0.0.0/8"},
		{"ipv4Prefix":"34.3.0.0/23"},
		{"ipv4Prefix":"142.250.0.0/15"},
		{"ipv6Prefix":"2001:4860:4860::/48"}
	]}`)
	cloudJSON := []byte(`{"prefixes":[
		{"ipv4Prefix":"34.1.208.0/20"},
		{"ipv4Prefix":"34.3.0.0/23"}
	]}`)

	got, err := subtractCloud(googJSON, cloudJSON)
	if err != nil {
		t.Fatalf("subtractCloud() error: %v", err)
	}

	if len(got) != 1 || got[0].String() != "142.250.0.0/15" {
		t.Fatalf("subtractCloud() = %v, want [142.250.0.0/15]", got)
	}

	_, err = subtractCloud([]byte(`{invalid`), []byte(`{"prefixes":[]}`))
	if err == nil {
		t.Fatal("expected error for malformed JSON")
	}

	_, err = subtractCloud([]byte(`{"prefixes":[{"ipv4Prefix":"8.8.8.0/24"}]}`), []byte(`{"prefixes":[]}`))
	if !errors.Is(err, catalog.ErrEmptyCatalog) {
		t.Fatalf("expected ErrEmptyCatalog, got %v", err)
	}
}
