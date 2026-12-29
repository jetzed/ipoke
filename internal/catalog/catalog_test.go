package catalog_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jetzed/ipoke/internal/catalog"
	"github.com/jetzed/ipoke/internal/config"
)

func TestParseTextHandlesCommentsCRLFAndValidatesSyntaxOnly(t *testing.T) {
	t.Parallel()

	prefixes, err := catalog.ParseText("# comment\r\n142.250.0.0/15\r\n\n74.125.0.0/16\n74.125.0.0/16\n8.8.8.0/24\n")
	if err != nil {
		t.Fatalf("ParseText() unexpected error: %v", err)
	}

	if len(prefixes) != 3 {
		t.Fatalf("len(prefixes) = %d, want 3", len(prefixes))
	}

	if prefixes[0].String() != "8.8.8.0/24" || prefixes[1].String() != "74.125.0.0/16" || prefixes[2].String() != "142.250.0.0/15" {
		t.Errorf("prefixes = %v, want sorted deduplicated", prefixes)
	}

	_, err = catalog.ParseText("2001:4860:4860::/48\n")
	if !errors.Is(err, catalog.ErrInvalidPrefix) {
		t.Errorf("expected ErrInvalidPrefix for IPv6 prefix, got %v", err)
	}

	_, err = catalog.ParseText("# only comments\n\n")
	if !errors.Is(err, catalog.ErrEmptyCatalog) {
		t.Errorf("expected ErrEmptyCatalog, got %v", err)
	}
}

func TestLoadEffectiveAndDownloadTo(t *testing.T) {
	t.Parallel()

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/google-prefixes.txt" {
			_, _ = w.Write([]byte("142.250.0.0/15\n"))

			return
		}

		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	cfg := config.Config{
		PrefixesURL: srv.URL + "/google-prefixes.txt",
		HTTPTimeout: config.DefaultHTTPTimeout,
		DiagTimeout: config.DefaultDiagTimeout,
	}

	res, err := catalog.LoadEffective(context.Background(), cfg, srv.Client())
	if err != nil {
		t.Fatalf("LoadEffective(online) error: %v", err)
	}

	if res.Source != cfg.PrefixesURL || len(res.Prefixes) != 1 || res.Prefixes[0].String() != "142.250.0.0/15" {
		t.Fatalf("unexpected online result: %+v", res)
	}

	// Online failure without --prefixes-file fails explicitly.
	cfg.PrefixesURL = srv.URL + "/missing.txt"
	_, err = catalog.LoadEffective(context.Background(), cfg, srv.Client())
	if !errors.Is(err, catalog.ErrNoPrefixSource) {
		t.Fatalf("expected ErrNoPrefixSource, got %v", err)
	}

	// --no-fetch without --prefixes-file fails explicitly.
	cfg.NoFetch = true
	_, err = catalog.LoadEffective(context.Background(), cfg, srv.Client())
	if !errors.Is(err, catalog.ErrNoPrefixSource) {
		t.Fatalf("expected ErrNoPrefixSource when no-fetch without file, got %v", err)
	}

	// DownloadTo writes atomically and LoadEffective reads it offline.
	outPath := filepath.Join(t.TempDir(), "google-prefixes.txt")
	downloaded, err := catalog.DownloadTo(context.Background(), srv.Client(), srv.URL+"/google-prefixes.txt", outPath)
	if err != nil {
		t.Fatalf("DownloadTo() error: %v", err)
	}

	if len(downloaded) != 1 {
		t.Fatalf("len(downloaded) = %d, want 1", len(downloaded))
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read downloaded file: %v", err)
	}

	if strings.TrimSpace(string(data)) != "142.250.0.0/15" {
		t.Errorf("downloaded file = %q", string(data))
	}

	cfg.PrefixesFile = outPath
	fileRes, err := catalog.LoadEffective(context.Background(), cfg, srv.Client())
	if err != nil {
		t.Fatalf("LoadEffective(local file) error: %v", err)
	}

	if fileRes.Source != outPath || len(fileRes.Prefixes) != 1 || fileRes.Prefixes[0].String() != "142.250.0.0/15" {
		t.Errorf("unexpected local file result: %+v", fileRes)
	}
}

func TestDiff(t *testing.T) {
	t.Parallel()

	prev := []netip.Prefix{netip.MustParsePrefix("74.125.0.0/16"), netip.MustParsePrefix("142.250.0.0/15")}
	next := []netip.Prefix{netip.MustParsePrefix("142.250.0.0/15"), netip.MustParsePrefix("172.217.0.0/16")}

	added, removed := catalog.Diff(prev, next)
	if len(added) != 1 || added[0].String() != "172.217.0.0/16" {
		t.Errorf("added = %v, want [172.217.0.0/16]", added)
	}

	if len(removed) != 1 || removed[0].String() != "74.125.0.0/16" {
		t.Errorf("removed = %v, want [74.125.0.0/16]", removed)
	}
}
