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

	root := t.TempDir()
	prefixPath := filepath.Join(root, defaultPrefixRelPath)
	if err := os.MkdirAll(filepath.Dir(prefixPath), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(prefixPath, []byte("142.250.0.0/15\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	ghOut := filepath.Join(root, "gh.out")

	var buf bytes.Buffer
	err := run(context.Background(), []string{
		"--repo-root", root,
		"--goog-url", srv.URL + "/goog.json",
		"--cloud-url", srv.URL + "/cloud.json",
		"--github-output", ghOut,
	}, &buf, srv.Client())
	if err != nil {
		t.Fatalf("run() error: %v", err)
	}

	if !strings.Contains(buf.String(), "No changes") {
		t.Errorf("expected no-op output, got %q", buf.String())
	}

	outBytes, _ := os.ReadFile(ghOut)
	if !strings.Contains(string(outBytes), "changed=false") {
		t.Errorf("expected changed=false in github-output, got %q", string(outBytes))
	}
}

func TestRunCreatesCatalogFromScratchAndUpdates(t *testing.T) {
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

	root := t.TempDir()
	ghOut := filepath.Join(root, "gh.out")

	var buf bytes.Buffer
	err := run(context.Background(), []string{
		"--repo-root", root,
		"--goog-url", srv.URL + "/goog.json",
		"--cloud-url", srv.URL + "/cloud.json",
		"--github-output", ghOut,
	}, &buf, srv.Client())
	if err != nil {
		t.Fatalf("run() error: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(root, defaultPrefixRelPath))
	if err != nil {
		t.Fatalf("expected catalog created: %v", err)
	}

	want := "142.250.0.0/15\n172.217.0.0/16\n"
	if string(data) != want {
		t.Errorf("catalog = %q, want %q", string(data), want)
	}

	outBytes, _ := os.ReadFile(ghOut)
	if !strings.Contains(string(outBytes), "changed=true") || !strings.Contains(string(outBytes), "added=2") {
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
