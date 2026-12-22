package catalog_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/jetzed/ipoke/internal/catalog"
	"github.com/jetzed/ipoke/internal/config"
)

func TestEmbeddedBaselineValidAndExcludesDNS(t *testing.T) {
	t.Parallel()

	prefixes, err := catalog.EmbeddedBaseline()
	if err != nil {
		t.Fatalf("EmbeddedBaseline() error: %v", err)
	}

	if len(prefixes) < 50 {
		t.Fatalf("EmbeddedBaseline() returned only %d prefixes", len(prefixes))
	}

	dns1 := netip.MustParseAddr("8.8.8.8")
	dns2 := netip.MustParseAddr("8.8.4.4")

	for _, p := range prefixes {
		if !p.Addr().Is4() {
			t.Errorf("non-IPv4 prefix in baseline: %s", p)
		}

		if p.Contains(dns1) || p.Contains(dns2) {
			t.Errorf("baseline covers Google Public DNS: %s", p)
		}
	}
}

func TestParseTextHandlesCommentsCRLFAndRejectsBadInput(t *testing.T) {
	t.Parallel()

	prefixes, err := catalog.ParseText("# comment\r\n142.250.0.0/15\r\n\n74.125.0.0/16\n74.125.0.0/16\n")
	if err != nil {
		t.Fatalf("ParseText() unexpected error: %v", err)
	}

	if len(prefixes) != 2 {
		t.Fatalf("len(prefixes) = %d, want 2", len(prefixes))
	}

	if prefixes[0].String() != "74.125.0.0/16" || prefixes[1].String() != "142.250.0.0/15" {
		t.Errorf("prefixes = %v, want sorted deduplicated", prefixes)
	}

	_, err = catalog.ParseText("8.8.8.0/24\n")
	if !errors.Is(err, catalog.ErrForbiddenPrefix) {
		t.Errorf("expected ErrForbiddenPrefix for 8.8.8.0/24, got %v", err)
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

func TestLoadEffectiveInMemoryWithoutWritingFiles(t *testing.T) {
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

	// Online failure falls back to embedded baseline with a warning.
	cfg.PrefixesURL = srv.URL + "/missing.txt"
	embRes, err := catalog.LoadEffective(context.Background(), cfg, srv.Client())
	if err != nil {
		t.Fatalf("LoadEffective(embedded fallback) error: %v", err)
	}

	if embRes.Source != "embedded" || len(embRes.Prefixes) < 50 || embRes.Warning == "" {
		t.Errorf("unexpected embedded fallback: source=%q count=%d warning=%q",
			embRes.Source, len(embRes.Prefixes), embRes.Warning)
	}

	// Explicit local file override works when --no-fetch is set.
	localFile := filepath.Join(t.TempDir(), "local.txt")
	if err := os.WriteFile(localFile, []byte("74.125.0.0/16\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg.NoFetch = true
	cfg.PrefixesFile = localFile
	fileRes, err := catalog.LoadEffective(context.Background(), cfg, srv.Client())
	if err != nil {
		t.Fatalf("LoadEffective(local file) error: %v", err)
	}

	if fileRes.Source != localFile || len(fileRes.Prefixes) != 1 || fileRes.Prefixes[0].String() != "74.125.0.0/16" {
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
