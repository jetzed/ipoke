package diag_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/jetzed/ipoke/internal/diag"
)

func TestRunIPv6OKAndIPv4BlockedWhenRuleActive(t *testing.T) {
	t.Parallel()

	errRefused := errors.New("network unreachable")

	dial := func(_ context.Context, network, _ string) (net.Conn, error) {
		if network == "tcp6" {
			c1, c2 := net.Pipe()
			_ = c2.Close()

			return c1, nil
		}

		return nil, errRefused
	}

	res := diag.Run(context.Background(), dial, time.Second, "", "", true)
	if !res.IPv6OK {
		t.Errorf("IPv6OK = false, want true (%s)", res.IPv6Detail)
	}

	if res.IPv4State != "BLOCKED" {
		t.Errorf("IPv4State = %q, want BLOCKED", res.IPv4State)
	}
}

func TestRunDoesNotFalsePositiveBlockedWhenRuleInactive(t *testing.T) {
	t.Parallel()

	errTimeout := errors.New("i/o timeout")

	dial := func(_ context.Context, _, _ string) (net.Conn, error) {
		return nil, errTimeout
	}

	res := diag.Run(context.Background(), dial, time.Second, "", "", false)
	if res.IPv6OK {
		t.Error("IPv6OK = true, want false")
	}

	if res.IPv4State != "UNREACHABLE" {
		t.Errorf("IPv4State = %q, want UNREACHABLE", res.IPv4State)
	}
}

func TestRunReportsUnblockedWhenIPv4Connects(t *testing.T) {
	t.Parallel()

	dial := func(_ context.Context, _, _ string) (net.Conn, error) {
		c1, c2 := net.Pipe()
		_ = c2.Close()

		return c1, nil
	}

	res := diag.Run(context.Background(), dial, time.Second, "", "", true)
	if res.IPv4State != "UNBLOCKED" {
		t.Errorf("IPv4State = %q, want UNBLOCKED", res.IPv4State)
	}
}
