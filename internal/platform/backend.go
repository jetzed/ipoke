// Package platform provides OS-specific IPv4 blocking and boot-persistence backends.
package platform

import (
	"context"
	"errors"
	"net/netip"
)

// ErrAdminRequired is returned when a privileged operation is invoked without admin/root rights.
var ErrAdminRequired = errors.New("administrative/root privileges required")

// ErrUnsupportedOS is returned when IPoke is built for an unsupported operating system.
var ErrUnsupportedOS = errors.New("unsupported operating system")

// Status describes the current firewall/routing enforcement and boot-persistence state.
type Status struct {
	Platform          string
	Active            bool
	ActiveCount       int
	Persistent        bool
	PersistenceDetail string
}

// Backend defines the contract implemented by Windows, Linux, and macOS backends.
type Backend interface {
	Name() string
	Start(ctx context.Context, prefixes []netip.Prefix) error
	Stop(ctx context.Context) error
	Enable(ctx context.Context, prefixes []netip.Prefix, exePath string) error
	Disable(ctx context.Context) error
	Status(ctx context.Context) (Status, error)
}
