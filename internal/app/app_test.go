package app_test

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jetzed/ipoke/internal/app"
	"github.com/jetzed/ipoke/internal/catalog"
	"github.com/jetzed/ipoke/internal/platform"
	"github.com/jetzed/ipoke/internal/version"
)

type fakeBackend struct {
	name    string
	status  platform.Status
	started []netip.Prefix
	stopped bool
	enabled bool
	disabl  bool
	err     error
}

func (f *fakeBackend) Name() string { return f.name }

func (f *fakeBackend) Start(_ context.Context, prefixes []netip.Prefix) error {
	if f.err != nil {
		return f.err
	}

	f.started = prefixes
	f.status.Active = true
	f.status.ActiveCount = len(prefixes)

	return nil
}

func (f *fakeBackend) Stop(_ context.Context) error {
	if f.err != nil {
		return f.err
	}

	f.stopped = true
	f.status.Active = false

	return nil
}

func (f *fakeBackend) Enable(_ context.Context, prefixes []netip.Prefix, _ string) error {
	if f.err != nil {
		return f.err
	}

	f.enabled = true
	f.started = prefixes

	return nil
}

func (f *fakeBackend) Disable(_ context.Context) error {
	if f.err != nil {
		return f.err
	}

	f.disabl = true

	return nil
}

func (f *fakeBackend) Status(_ context.Context) (platform.Status, error) {
	if f.err != nil {
		return platform.Status{}, f.err
	}

	return f.status, nil
}

func TestRunVersionAndHelp(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	err := app.Run(context.Background(), []string{"version"}, app.Deps{
		Stdout:  &stdout,
		Stderr:  &stderr,
		Backend: &fakeBackend{name: "test"},
	})
	if err != nil {
		t.Fatalf("version error: %v", err)
	}

	if !strings.Contains(stdout.String(), version.Version) {
		t.Errorf("version output %q missing %s", stdout.String(), version.Version)
	}

	stdout.Reset()
	err = app.Run(context.Background(), nil, app.Deps{
		Stdout:  &stdout,
		Stderr:  &stderr,
		IsTTY:   false,
		Backend: &fakeBackend{name: "test"},
	})
	if err != nil {
		t.Fatalf("non-tty default error: %v", err)
	}

	if !strings.Contains(stdout.String(), "Usage:") || !strings.Contains(stdout.String(), "download") {
		t.Errorf("expected usage output with download command, got %q", stdout.String())
	}
}

func TestRunStartOfflineRequiresFileAndWorksWithFile(t *testing.T) {
	t.Parallel()

	fb := &fakeBackend{
		name:   "mock",
		status: platform.Status{Platform: "mock", PersistenceDetail: "NOT INSTALLED"},
	}

	var stdout, stderr bytes.Buffer
	deps := app.Deps{
		Stdout:  &stdout,
		Stderr:  &stderr,
		Backend: fb,
		Getenv: func(_ string) (string, bool) {
			return "", false
		},
		Dial: func(_ context.Context, network, _ string) (net.Conn, error) {
			if network == "tcp6" {
				c1, c2 := net.Pipe()
				_ = c2.Close()

				return c1, nil
			}

			return nil, errors.New("unreachable")
		},
	}

	err := app.Run(context.Background(), []string{"start", "--no-fetch"}, deps)
	if !errors.Is(err, catalog.ErrNoPrefixSource) {
		t.Fatalf("expected ErrNoPrefixSource when --no-fetch without file, got %v", err)
	}

	localFile := filepath.Join(t.TempDir(), "prefixes.txt")
	if err := os.WriteFile(localFile, []byte("142.250.0.0/15\n74.125.0.0/16\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := app.Run(context.Background(), []string{"start", "--no-fetch", "--prefixes-file", localFile}, deps); err != nil {
		t.Fatalf("start with local file error: %v", err)
	}

	if len(fb.started) != 2 {
		t.Fatalf("expected 2 prefixes applied, got %d", len(fb.started))
	}

	stdout.Reset()
	if err := app.Run(context.Background(), []string{"test"}, deps); err != nil {
		t.Fatalf("test error: %v", err)
	}

	if !strings.Contains(stdout.String(), "OK - IPv6 functional") || !strings.Contains(stdout.String(), "BLOCKED") {
		t.Errorf("unexpected test output: %s", stdout.String())
	}

	if err := app.Run(context.Background(), []string{"stop"}, deps); err != nil {
		t.Fatalf("stop error: %v", err)
	}

	if !fb.stopped {
		t.Error("expected backend Stop called")
	}
}

func TestRunDownloadOnlineFetchMenuAndUnknownCommand(t *testing.T) {
	t.Parallel()

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/google-prefixes.txt" {
			_, _ = w.Write([]byte("142.250.0.0/15\n"))

			return
		}

		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	fb := &fakeBackend{name: "mock", status: platform.Status{Platform: "mock", PersistenceDetail: "NOT INSTALLED"}}
	var stdout, stderr bytes.Buffer

	env := map[string]string{
		"IPOKE_PREFIXES_URL": srv.URL + "/google-prefixes.txt",
	}

	deps := app.Deps{
		Stdin:      strings.NewReader("5\nq\n"),
		Stdout:     &stdout,
		Stderr:     &stderr,
		IsTTY:      true,
		Backend:    fb,
		HTTPClient: srv.Client(),
		Getenv: func(k string) (string, bool) {
			v, ok := env[k]

			return v, ok
		},
	}

	outPath := filepath.Join(t.TempDir(), "saved.txt")
	if err := app.Run(context.Background(), []string{"download", "--out", outPath}, deps); err != nil {
		t.Fatalf("download error: %v", err)
	}

	saved, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}

	if strings.TrimSpace(string(saved)) != "142.250.0.0/15" {
		t.Errorf("saved content = %q", string(saved))
	}

	if err := app.Run(context.Background(), []string{"start"}, deps); err != nil {
		t.Fatalf("start online error: %v", err)
	}

	if len(fb.started) != 1 || fb.started[0].String() != "142.250.0.0/15" {
		t.Errorf("unexpected started prefixes: %v", fb.started)
	}

	stdout.Reset()
	if err := app.Run(context.Background(), nil, deps); err != nil {
		t.Fatalf("menu error: %v", err)
	}

	if !strings.Contains(stdout.String(), "Exiting.") {
		t.Errorf("expected menu to exit cleanly, got: %s", stdout.String())
	}

	err = app.Run(context.Background(), []string{"bogus"}, deps)
	if !errors.Is(err, app.ErrUsage) {
		t.Fatalf("expected ErrUsage, got %v", err)
	}
}
