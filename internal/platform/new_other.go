//go:build !linux && !windows && !darwin

package platform

import (
	"context"
	"net/netip"

	"github.com/jetzed/ipoke/internal/runner"
)

type unsupportedBackend struct{}

// NewDefaultBackend returns a backend that reports ErrUnsupportedOS.
func NewDefaultBackend(_ runner.CommandRunner, _ runner.PrivilegeChecker) Backend {
	return unsupportedBackend{}
}

func (unsupportedBackend) Name() string { return "unsupported" }

func (unsupportedBackend) Start(_ context.Context, _ []netip.Prefix) error {
	return ErrUnsupportedOS
}

func (unsupportedBackend) Stop(_ context.Context) error { return ErrUnsupportedOS }

func (unsupportedBackend) Enable(_ context.Context, _ []netip.Prefix, _ string) error {
	return ErrUnsupportedOS
}

func (unsupportedBackend) Disable(_ context.Context) error { return ErrUnsupportedOS }

func (unsupportedBackend) Status(_ context.Context) (Status, error) {
	return Status{Platform: "unsupported"}, ErrUnsupportedOS
}
