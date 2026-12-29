package platform_test

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jetzed/ipoke/internal/platform"
	"github.com/jetzed/ipoke/internal/runner"
)

type recordedCall struct {
	name  string
	args  []string
	stdin string
}

type fakeRunner struct {
	calls     []recordedCall
	responder func(call recordedCall) (runner.Result, error)
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (runner.Result, error) {
	call := recordedCall{name: name, args: slices.Clone(args)}
	f.calls = append(f.calls, call)

	if f.responder != nil {
		return f.responder(call)
	}

	return runner.Result{}, nil
}

func (f *fakeRunner) RunWithStdin(_ context.Context, stdin, name string, args ...string) (runner.Result, error) {
	call := recordedCall{name: name, args: slices.Clone(args), stdin: stdin}
	f.calls = append(f.calls, call)

	if f.responder != nil {
		return f.responder(call)
	}

	return runner.Result{}, nil
}

func (*fakeRunner) LookPath(file string) (string, error) {
	return file, nil
}

type fakePriv struct {
	admin bool
}

func (p fakePriv) IsAdmin(_ context.Context) bool {
	return p.admin
}

func TestLinuxBackendRequiresAdmin(t *testing.T) {
	t.Parallel()

	fr := &fakeRunner{}
	b := platform.NewLinuxBackend(fr, fakePriv{admin: false}, platform.LinuxOptions{})

	err := b.Start(context.Background(), []netip.Prefix{netip.MustParsePrefix("142.250.0.0/15")})
	if !errors.Is(err, platform.ErrAdminRequired) {
		t.Fatalf("Start() error = %v, want ErrAdminRequired", err)
	}

	if len(fr.calls) != 0 {
		t.Errorf("expected zero commands when non-admin, got %v", fr.calls)
	}
}

func TestLinuxBackendStartStopStatusAndEnableDisable(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	binSrc := filepath.Join(tmp, "ipoke-src")
	if err := os.WriteFile(binSrc, []byte("binary"), 0o755); err != nil {
		t.Fatalf("write fake binary: %v", err)
	}

	opts := platform.LinuxOptions{
		ServicePath: filepath.Join(tmp, "ipoke.service"),
		BinTarget:   filepath.Join(tmp, "bin", "ipoke"),
	}

	fr := &fakeRunner{
		responder: func(call recordedCall) (runner.Result, error) {
			if call.name == "ip" && slices.Contains(call.args, "show") {
				return runner.Result{Stdout: "unreachable 142.250.0.0/15 proto 166\nunreachable 74.125.0.0/16 proto 166\n"}, nil
			}

			return runner.Result{}, nil
		},
	}

	b := platform.NewLinuxBackend(fr, fakePriv{admin: true}, opts)
	prefixes := []netip.Prefix{
		netip.MustParsePrefix("142.250.0.0/15"),
		netip.MustParsePrefix("74.125.0.0/16"),
	}

	if err := b.Start(context.Background(), prefixes); err != nil {
		t.Fatalf("Start() error: %v", err)
	}

	if err := b.Enable(context.Background(), prefixes, binSrc); err != nil {
		t.Fatalf("Enable() error: %v", err)
	}

	unitBytes, err := os.ReadFile(opts.ServicePath)
	if err != nil {
		t.Fatalf("expected systemd unit file: %v", err)
	}

	if !strings.Contains(string(unitBytes), "ExecStart="+opts.BinTarget+" start") {
		t.Errorf("systemd unit missing ExecStart: %s", string(unitBytes))
	}

	st, err := b.Status(context.Background())
	if err != nil {
		t.Fatalf("Status() error: %v", err)
	}

	if !st.Active || st.ActiveCount != 2 || !st.Persistent {
		t.Errorf("unexpected status: %+v", st)
	}

	if err := b.Disable(context.Background()); err != nil {
		t.Fatalf("Disable() error: %v", err)
	}

	if _, err := os.Stat(opts.ServicePath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected systemd unit removed, got err=%v", err)
	}

	delCalls := 0
	for _, c := range fr.calls {
		if c.name == "ip" && slices.Contains(c.args, "del") && slices.Contains(c.args, platform.LinuxProtoID) {
			delCalls++
		}
	}

	if delCalls != 2 {
		t.Errorf("expected 2 proto-tagged route deletions, got %d", delCalls)
	}
}
