// Package diag performs IPv6 reachability and IPv4 block enforcement checks.
package diag

import (
	"context"
	"net"
	"time"
)

const (
	// DefaultIPv6Target is the Google endpoint used to verify IPv6 TCP reachability.
	DefaultIPv6Target = "www.google.com:443"
	// DefaultIPv4Target is a standard Google Anycast IPv4 endpoint used to verify blocking.
	DefaultIPv4Target = "142.250.185.206:443"
)

// DialFunc matches (*net.Dialer).DialContext for deterministic unit testing.
type DialFunc func(ctx context.Context, network, address string) (net.Conn, error)

// Result captures the outcome of a connectivity check.
type Result struct {
	IPv6OK     bool
	IPv6Detail string
	IPv4State  string
	IPv4Detail string
}

// Run executes IPv6 reachability and IPv4 block probes using timeout and ruleActive state.
func Run(ctx context.Context, dial DialFunc, timeout time.Duration, ipv6Target, ipv4Target string, ruleActive bool) Result {
	if dial == nil {
		d := &net.Dialer{Timeout: timeout}
		dial = d.DialContext
	}

	if ipv6Target == "" {
		ipv6Target = DefaultIPv6Target
	}

	if ipv4Target == "" {
		ipv4Target = DefaultIPv4Target
	}

	res := Result{}

	ctx6, cancel6 := context.WithTimeout(ctx, timeout)
	defer cancel6()

	conn6, err6 := dial(ctx6, "tcp6", ipv6Target)
	if err6 == nil {
		_ = conn6.Close()
		res.IPv6OK = true
		res.IPv6Detail = "OK - IPv6 functional"
	} else {
		res.IPv6OK = false
		res.IPv6Detail = "FAIL - " + err6.Error()
	}

	ctx4, cancel4 := context.WithTimeout(ctx, timeout)
	defer cancel4()

	conn4, err4 := dial(ctx4, "tcp4", ipv4Target)
	if err4 == nil {
		_ = conn4.Close()
		res.IPv4State = "UNBLOCKED"
		res.IPv4Detail = "UNBLOCKED - IPv4 connection succeeded"

		return res
	}

	if ruleActive {
		res.IPv4State = "BLOCKED"
		res.IPv4Detail = "BLOCKED - Fast failover to IPv6 active"

		return res
	}

	res.IPv4State = "UNREACHABLE"
	res.IPv4Detail = "UNREACHABLE - Network error or timeout (rule is INACTIVE): " + err4.Error()

	return res
}
