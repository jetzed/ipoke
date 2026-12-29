package platform_test

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jetzed/ipoke/internal/platform"
	"github.com/jetzed/ipoke/internal/runner"
)

func TestDarwinBackendRequiresAdmin(t *testing.T) {
	t.Parallel()

	fr := &fakeRunner{}
	b := platform.NewDarwinBackend(fr, fakePriv{admin: false}, platform.DarwinOptions{})

	err := b.Start(context.Background(), []netip.Prefix{netip.MustParsePrefix("142.250.0.0/15")})
	if !errors.Is(err, platform.ErrAdminRequired) {
		t.Fatalf("Start() error = %v, want ErrAdminRequired", err)
	}
}

func TestDarwinBackendEnableStatusDisable(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	binSrc := filepath.Join(tmp, "ipoke-src")
	if err := os.WriteFile(binSrc, []byte("binary"), 0o755); err != nil {
		t.Fatalf("write fake binary: %v", err)
	}

	pfConf := filepath.Join(tmp, "pf.conf")
	initialPF := "anchor \"com.apple/*\"\n"
	if err := os.WriteFile(pfConf, []byte(initialPF), 0o644); err != nil {
		t.Fatalf("write fake pf.conf: %v", err)
	}

	opts := platform.DarwinOptions{
		AnchorPath: filepath.Join(tmp, "com.jetzed.ipoke"),
		PFConfPath: pfConf,
		PlistPath:  filepath.Join(tmp, "com.jetzed.ipoke.plist"),
		BinTarget:  filepath.Join(tmp, "bin", "ipoke"),
	}

	fr := &fakeRunner{
		responder: func(call recordedCall) (runner.Result, error) {
			if call.name == "/sbin/pfctl" && len(call.args) >= 6 && call.args[5] == "show" {
				return runner.Result{Stdout: "   142.250.0.0/15\n   74.125.0.0/16\n"}, nil
			}

			if call.name == "/sbin/pfctl" && len(call.args) == 1 && call.args[0] == "-e" {
				return runner.Result{Stderr: "pfctl: pf already enabled\n"}, errors.New("exit 1")
			}

			return runner.Result{}, nil
		},
	}

	b := platform.NewDarwinBackend(fr, fakePriv{admin: true}, opts)
	prefixes := []netip.Prefix{
		netip.MustParsePrefix("142.250.0.0/15"),
		netip.MustParsePrefix("74.125.0.0/16"),
	}

	if err := b.Enable(context.Background(), prefixes, binSrc); err != nil {
		t.Fatalf("Enable() error: %v", err)
	}

	anchorBytes, err := os.ReadFile(opts.AnchorPath)
	if err != nil {
		t.Fatalf("expected anchor file: %v", err)
	}

	if !strings.Contains(string(anchorBytes), "block return out quick inet proto { tcp udp } to <"+platform.DarwinTableName+">") {
		t.Errorf("unexpected anchor rules: %s", string(anchorBytes))
	}

	pfBytes, err := os.ReadFile(pfConf)
	if err != nil {
		t.Fatalf("read pf.conf: %v", err)
	}

	if !strings.Contains(string(pfBytes), "# BEGIN ipoke") || !strings.Contains(string(pfBytes), platform.DarwinAnchorName) {
		t.Errorf("pf.conf missing IPoke anchor block: %s", string(pfBytes))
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

	pfAfter, err := os.ReadFile(pfConf)
	if err != nil {
		t.Fatalf("read pf.conf after disable: %v", err)
	}

	if strings.Contains(string(pfAfter), "# BEGIN ipoke") {
		t.Errorf("pf.conf still contains IPoke marker block: %s", string(pfAfter))
	}

	if !strings.Contains(string(pfAfter), "anchor \"com.apple/*\"") {
		t.Errorf("pf.conf lost original Apple anchor: %s", string(pfAfter))
	}
}
