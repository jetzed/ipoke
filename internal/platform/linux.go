package platform

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"strings"

	"github.com/jetzed/ipoke/internal/catalog"
	"github.com/jetzed/ipoke/internal/runner"
)

const (
	// LinuxProtoID is the dedicated iproute2 protocol tag isolating IPoke routes.
	LinuxProtoID = "166"
	// LinuxServiceName is the systemd unit name created by enable.
	LinuxServiceName = "ipoke.service"
	// LinuxServicePath is the systemd unit file path on Linux.
	LinuxServicePath = "/etc/systemd/system/ipoke.service"
	// LinuxBinTarget is the installed binary path executed by systemd.
	LinuxBinTarget = "/usr/local/bin/ipoke"

	execFilePerm = 0o755
	dataFilePerm = 0o644
	minRouteCols = 2
)

// LinuxOptions overrides filesystem paths for deterministic unit testing.
type LinuxOptions struct {
	ServicePath string
	BinTarget   string
}

// LinuxBackend manages kernel unreachable routes (proto 166) and systemd persistence.
type LinuxBackend struct {
	runner      runner.CommandRunner
	priv        runner.PrivilegeChecker
	servicePath string
	binTarget   string
}

// NewLinuxBackend constructs a Linux backend with default FHS paths unless overridden.
func NewLinuxBackend(cmdRunner runner.CommandRunner, priv runner.PrivilegeChecker, opts LinuxOptions) *LinuxBackend {
	servicePath := opts.ServicePath
	if servicePath == "" {
		servicePath = LinuxServicePath
	}

	binTarget := opts.BinTarget
	if binTarget == "" {
		binTarget = LinuxBinTarget
	}

	return &LinuxBackend{
		runner:      cmdRunner,
		priv:        priv,
		servicePath: servicePath,
		binTarget:   binTarget,
	}
}

// Name returns the platform identifier.
func (*LinuxBackend) Name() string { return "linux" }

// Start installs kernel unreachable routes tagged with LinuxProtoID for each prefix.
func (b *LinuxBackend) Start(ctx context.Context, prefixes []netip.Prefix) error {
	if !b.priv.IsAdmin(ctx) {
		return fmt.Errorf("%w: run with sudo", ErrAdminRequired)
	}

	if len(prefixes) == 0 {
		return catalog.ErrEmptyCatalog
	}

	for _, p := range prefixes {
		if _, err := b.runner.Run(ctx, "ip", "route", "replace", "unreachable", p.Masked().String(), "proto", LinuxProtoID); err != nil {
			return fmt.Errorf("install route for %s: %w", p, err)
		}
	}

	return nil
}

// Stop removes only IPoke-tagged unreachable routes (proto 166).
func (b *LinuxBackend) Stop(ctx context.Context) error {
	if !b.priv.IsAdmin(ctx) {
		return fmt.Errorf("%w: run with sudo", ErrAdminRequired)
	}

	routes, err := b.listTaggedRoutes(ctx)
	if err != nil {
		return err
	}

	for _, prefix := range routes {
		if _, delErr := b.runner.Run(ctx, "ip", "route", "del", "unreachable", prefix, "proto", LinuxProtoID); delErr != nil {
			return fmt.Errorf("remove route for %s: %w", prefix, delErr)
		}
	}

	return nil
}

// Enable installs the binary and systemd unit, then enables and starts it.
func (b *LinuxBackend) Enable(ctx context.Context, prefixes []netip.Prefix, exePath string) error {
	if !b.priv.IsAdmin(ctx) {
		return fmt.Errorf("%w: run with sudo", ErrAdminRequired)
	}

	if len(prefixes) == 0 {
		return catalog.ErrEmptyCatalog
	}

	if exePath != "" && filepath.Clean(exePath) != filepath.Clean(b.binTarget) {
		if err := copyFileAtomic(exePath, b.binTarget, execFilePerm); err != nil {
			return fmt.Errorf("install binary to %s: %w", b.binTarget, err)
		}
	}

	unit := renderSystemdUnit(b.binTarget)
	if err := catalog.WriteFileAtomic(b.servicePath, []byte(unit), dataFilePerm); err != nil {
		return fmt.Errorf("write systemd unit %s: %w", b.servicePath, err)
	}

	if _, err := b.runner.Run(ctx, "systemctl", "daemon-reload"); err != nil {
		return fmt.Errorf("systemctl daemon-reload: %w", err)
	}

	if _, err := b.runner.Run(ctx, "systemctl", "enable", "--now", LinuxServiceName); err != nil {
		return fmt.Errorf("systemctl enable %s: %w", LinuxServiceName, err)
	}

	return nil
}

// Disable removes the systemd unit and removes active routes.
func (b *LinuxBackend) Disable(ctx context.Context) error {
	if !b.priv.IsAdmin(ctx) {
		return fmt.Errorf("%w: run with sudo", ErrAdminRequired)
	}

	if _, err := os.Stat(b.servicePath); err == nil {
		_, _ = b.runner.Run(ctx, "systemctl", "stop", LinuxServiceName)
		_, _ = b.runner.Run(ctx, "systemctl", "disable", LinuxServiceName)

		if rmErr := os.Remove(b.servicePath); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			return fmt.Errorf("remove systemd unit %s: %w", b.servicePath, rmErr)
		}

		if _, err := b.runner.Run(ctx, "systemctl", "daemon-reload"); err != nil {
			return fmt.Errorf("systemctl daemon-reload: %w", err)
		}
	}

	return b.Stop(ctx)
}

// Status reports active IPoke unreachable routes and systemd unit state.
func (b *LinuxBackend) Status(ctx context.Context) (Status, error) {
	routes, err := b.listTaggedRoutes(ctx)
	if err != nil {
		return Status{Platform: b.Name()}, err
	}

	status := Status{
		Platform:          b.Name(),
		Active:            len(routes) > 0,
		ActiveCount:       len(routes),
		PersistenceDetail: "NOT INSTALLED",
	}

	if _, statErr := os.Stat(b.servicePath); statErr == nil {
		if _, enableErr := b.runner.Run(ctx, "systemctl", "is-enabled", LinuxServiceName); enableErr == nil {
			status.Persistent = true
			status.PersistenceDetail = "ENABLED (systemd unit active)"
		} else {
			status.PersistenceDetail = "INSTALLED BUT DISABLED"
		}
	}

	return status, nil
}

func (b *LinuxBackend) listTaggedRoutes(ctx context.Context) ([]string, error) {
	res, err := b.runner.Run(ctx, "ip", "route", "show", "type", "unreachable", "proto", LinuxProtoID)
	if err != nil {
		return nil, fmt.Errorf("list unreachable routes: %w", err)
	}

	return parseUnreachableRoutes(res.Stdout), nil
}

func parseUnreachableRoutes(stdout string) []string {
	lines := strings.Split(stdout, "\n")
	routes := make([]string, 0, len(lines))

	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}

		candidate := fields[0]
		if candidate == "unreachable" && len(fields) >= minRouteCols {
			candidate = fields[1]
		}

		if p, err := netip.ParsePrefix(candidate); err == nil && p.Addr().Is4() {
			routes = append(routes, p.Masked().String())
		}
	}

	return routes
}

func renderSystemdUnit(binTarget string) string {
	return fmt.Sprintf(`[Unit]
Description=IPoke - Force Google services over IPv6 (unreachable IPv4 routes)
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=%s start
ExecStop=%s stop

[Install]
WantedBy=multi-user.target
`, binTarget, binTarget)
}

func copyFileAtomic(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src) //nolint:gosec // Copies the current IPoke executable path from os.Executable during enable.
	if err != nil {
		return fmt.Errorf("open source %s: %w", src, err)
	}
	defer func() {
		_ = in.Close()
	}()

	data, err := io.ReadAll(in)
	if err != nil {
		return fmt.Errorf("read source %s: %w", src, err)
	}

	return catalog.WriteFileAtomic(dst, data, perm)
}
