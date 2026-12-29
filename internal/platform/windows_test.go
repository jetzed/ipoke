package platform_test

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"

	"github.com/jetzed/ipoke/internal/platform"
	"github.com/jetzed/ipoke/internal/runner"
)

func TestWindowsBackendRequiresAdmin(t *testing.T) {
	t.Parallel()

	fr := &fakeRunner{}
	b := platform.NewWindowsBackend(fr, fakePriv{admin: false})

	err := b.Start(context.Background(), []netip.Prefix{netip.MustParsePrefix("142.250.0.0/15")})
	if !errors.Is(err, platform.ErrAdminRequired) {
		t.Fatalf("Start() error = %v, want ErrAdminRequired", err)
	}

	if len(fr.calls) != 0 {
		t.Errorf("expected no calls without admin, got %d", len(fr.calls))
	}
}

func TestWindowsBackendStartStopStatus(t *testing.T) {
	t.Parallel()

	fr := &fakeRunner{
		responder: func(call recordedCall) (runner.Result, error) {
			if strings.Contains(call.stdin, "Write-Output") {
				return runner.Result{Stdout: "ACTIVE:77\r\n"}, nil
			}

			return runner.Result{}, nil
		},
	}

	b := platform.NewWindowsBackend(fr, fakePriv{admin: true})
	prefixes := []netip.Prefix{
		netip.MustParsePrefix("142.250.0.0/15"),
		netip.MustParsePrefix("74.125.0.0/16"),
	}

	if err := b.Start(context.Background(), prefixes); err != nil {
		t.Fatalf("Start() error: %v", err)
	}

	if len(fr.calls) != 1 || !strings.Contains(fr.calls[0].stdin, "142.250.0.0/15") || !strings.Contains(fr.calls[0].stdin, platform.WindowsRuleName) {
		t.Fatalf("unexpected PowerShell start script: %+v", fr.calls)
	}

	st, err := b.Status(context.Background())
	if err != nil {
		t.Fatalf("Status() error: %v", err)
	}

	if !st.Active || st.ActiveCount != 77 || !st.Persistent {
		t.Errorf("unexpected status: %+v", st)
	}

	if err := b.Disable(context.Background()); err != nil {
		t.Fatalf("Disable() error: %v", err)
	}

	if len(fr.calls) != 3 || !strings.Contains(fr.calls[2].stdin, "Remove-NetFirewallRule") {
		t.Errorf("expected Remove-NetFirewallRule call, got %+v", fr.calls[2])
	}
}

func TestWindowsBackendStatusInactive(t *testing.T) {
	t.Parallel()

	fr := &fakeRunner{
		responder: func(_ recordedCall) (runner.Result, error) {
			return runner.Result{Stdout: "INACTIVE\n"}, nil
		},
	}

	b := platform.NewWindowsBackend(fr, fakePriv{admin: false})
	st, err := b.Status(context.Background())
	if err != nil {
		t.Fatalf("Status() error: %v", err)
	}

	if st.Active || st.Persistent || st.ActiveCount != 0 {
		t.Errorf("unexpected inactive status: %+v", st)
	}
}
