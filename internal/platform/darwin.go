package platform

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"

	"github.com/jetzed/ipoke/internal/catalog"
	"github.com/jetzed/ipoke/internal/runner"
)

const (
	// DarwinAnchorName is the PF anchor namespace managed by IPoke on macOS.
	DarwinAnchorName = "com.jetzed.ipoke"
	// DarwinTableName is the PF address table name holding blocked Google IPv4 subnets.
	DarwinTableName = "ipoke_google_v4"
	// DarwinAnchorPath is the PF anchor rules file path on macOS.
	DarwinAnchorPath = "/etc/pf.anchors/com.jetzed.ipoke"
	// DarwinPFConfPath is the system PF configuration file on macOS.
	DarwinPFConfPath = "/etc/pf.conf"
	// DarwinPlistPath is the LaunchDaemon property list path for boot persistence on macOS.
	DarwinPlistPath = "/Library/LaunchDaemons/com.jetzed.ipoke.plist"
	// DarwinBinTarget is the installed binary path executed by launchd.
	DarwinBinTarget = "/usr/local/bin/ipoke"

	darwinBlockStart = "# BEGIN ipoke"
	darwinBlockEnd   = "# END ipoke"
	pfctlBinary      = "/sbin/pfctl"
	launchctlBinary  = "/bin/launchctl"
)

// DarwinOptions overrides filesystem paths for deterministic unit testing.
type DarwinOptions struct {
	AnchorPath string
	PFConfPath string
	PlistPath  string
	BinTarget  string
}

// DarwinBackend manages a macOS PF anchor/table and LaunchDaemon persistence.
type DarwinBackend struct {
	runner     runner.CommandRunner
	priv       runner.PrivilegeChecker
	anchorPath string
	pfConfPath string
	plistPath  string
	binTarget  string
}

// NewDarwinBackend constructs a macOS PF backend with standard system paths unless overridden.
func NewDarwinBackend(cmdRunner runner.CommandRunner, priv runner.PrivilegeChecker, opts DarwinOptions) *DarwinBackend {
	anchorPath := opts.AnchorPath
	if anchorPath == "" {
		anchorPath = DarwinAnchorPath
	}

	pfConfPath := opts.PFConfPath
	if pfConfPath == "" {
		pfConfPath = DarwinPFConfPath
	}

	plistPath := opts.PlistPath
	if plistPath == "" {
		plistPath = DarwinPlistPath
	}

	binTarget := opts.BinTarget
	if binTarget == "" {
		binTarget = DarwinBinTarget
	}

	return &DarwinBackend{
		runner:     cmdRunner,
		priv:       priv,
		anchorPath: anchorPath,
		pfConfPath: pfConfPath,
		plistPath:  plistPath,
		binTarget:  binTarget,
	}
}

// Name returns the platform identifier.
func (*DarwinBackend) Name() string { return "darwin" }

// Start writes the PF anchor file, ensures pf.conf includes the anchor, validates, and loads it.
func (b *DarwinBackend) Start(ctx context.Context, prefixes []netip.Prefix) error {
	if !b.priv.IsAdmin(ctx) {
		return fmt.Errorf("%w: run with sudo", ErrAdminRequired)
	}

	if len(prefixes) == 0 {
		return catalog.ErrEmptyCatalog
	}

	anchorRules := renderDarwinAnchor(prefixes)
	if err := catalog.WriteFileAtomic(b.anchorPath, []byte(anchorRules), dataFilePerm); err != nil {
		return fmt.Errorf("write PF anchor %s: %w", b.anchorPath, err)
	}

	if err := b.ensurePFConfAnchor(ctx); err != nil {
		return err
	}

	if _, err := b.runner.Run(ctx, pfctlBinary, "-a", DarwinAnchorName, "-f", b.anchorPath); err != nil {
		return fmt.Errorf("load PF anchor %s: %w", DarwinAnchorName, err)
	}

	if _, err := b.runner.Run(ctx, pfctlBinary, "-f", b.pfConfPath); err != nil {
		return fmt.Errorf("reload PF ruleset %s: %w", b.pfConfPath, err)
	}

	if res, err := b.runner.Run(ctx, pfctlBinary, "-e"); err != nil {
		if !strings.Contains(strings.ToLower(res.Stderr), "already enabled") {
			return fmt.Errorf("enable PF: %w", err)
		}
	}

	return nil
}

// Stop flushes the IPoke PF anchor rules and table without disabling PF globally.
func (b *DarwinBackend) Stop(ctx context.Context) error {
	if !b.priv.IsAdmin(ctx) {
		return fmt.Errorf("%w: run with sudo", ErrAdminRequired)
	}

	if _, err := b.runner.Run(ctx, pfctlBinary, "-a", DarwinAnchorName, "-F", "all"); err != nil {
		return fmt.Errorf("flush PF anchor %s: %w", DarwinAnchorName, err)
	}

	if _, err := b.runner.Run(ctx, pfctlBinary, "-a", DarwinAnchorName, "-t", DarwinTableName, "-T", "kill"); err != nil {
		// Table may not exist if never loaded or already flushed.
		_ = err
	}

	return nil
}

// Enable installs the binary, LaunchDaemon plist, and loads PF rules.
func (b *DarwinBackend) Enable(ctx context.Context, prefixes []netip.Prefix, exePath string) error {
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

	if err := b.Start(ctx, prefixes); err != nil {
		return err
	}

	plist := renderLaunchDaemonPlist(b.binTarget)
	if err := catalog.WriteFileAtomic(b.plistPath, []byte(plist), dataFilePerm); err != nil {
		return fmt.Errorf("write LaunchDaemon plist %s: %w", b.plistPath, err)
	}

	_, _ = b.runner.Run(ctx, launchctlBinary, "bootout", "system", b.plistPath)
	if _, err := b.runner.Run(ctx, launchctlBinary, "bootstrap", "system", b.plistPath); err != nil {
		return fmt.Errorf("launchctl bootstrap %s: %w", b.plistPath, err)
	}

	return nil
}

// Disable unloads the LaunchDaemon, removes IPoke marker lines from pf.conf, deletes artifacts, and flushes the anchor.
func (b *DarwinBackend) Disable(ctx context.Context) error {
	if !b.priv.IsAdmin(ctx) {
		return fmt.Errorf("%w: run with sudo", ErrAdminRequired)
	}

	if _, err := os.Stat(b.plistPath); err == nil {
		_, _ = b.runner.Run(ctx, launchctlBinary, "bootout", "system", b.plistPath)
		if rmErr := os.Remove(b.plistPath); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			return fmt.Errorf("remove LaunchDaemon plist %s: %w", b.plistPath, rmErr)
		}
	}

	if err := b.removePFConfAnchor(ctx); err != nil {
		return err
	}

	if err := os.Remove(b.anchorPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove PF anchor %s: %w", b.anchorPath, err)
	}

	return b.Stop(ctx)
}

// Status reports active IPoke PF table entries and LaunchDaemon persistence state.
func (b *DarwinBackend) Status(ctx context.Context) (Status, error) {
	res, err := b.runner.Run(ctx, pfctlBinary, "-a", DarwinAnchorName, "-t", DarwinTableName, "-T", "show")
	if err != nil {
		return Status{Platform: b.Name()}, fmt.Errorf("query PF table %s: %w", DarwinTableName, err)
	}

	count := countTablePrefixes(res.Stdout)
	status := Status{
		Platform:          b.Name(),
		Active:            count > 0,
		ActiveCount:       count,
		PersistenceDetail: "NOT INSTALLED",
	}

	if _, statErr := os.Stat(b.plistPath); statErr == nil {
		status.Persistent = true
		status.PersistenceDetail = "ENABLED (LaunchDaemon installed)"
	}

	return status, nil
}

func (b *DarwinBackend) ensurePFConfAnchor(ctx context.Context) error {
	existing, err := os.ReadFile(b.pfConfPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", b.pfConfPath, err)
	}

	updated := upsertPFAnchorBlock(string(existing), b.anchorPath)
	if updated == string(existing) {
		return nil
	}

	tmpPath := b.pfConfPath + ".ipoke-check"
	if err := catalog.WriteFileAtomic(tmpPath, []byte(updated), dataFilePerm); err != nil {
		return fmt.Errorf("write candidate PF config: %w", err)
	}
	defer func() {
		_ = os.Remove(tmpPath)
	}()

	if _, err := b.runner.Run(ctx, pfctlBinary, "-nf", tmpPath); err != nil {
		return fmt.Errorf("validate candidate PF config: %w", err)
	}

	return catalog.WriteFileAtomic(b.pfConfPath, []byte(updated), dataFilePerm)
}

func (b *DarwinBackend) removePFConfAnchor(ctx context.Context) error {
	existing, err := os.ReadFile(b.pfConfPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}

		return fmt.Errorf("read %s: %w", b.pfConfPath, err)
	}

	updated := stripPFAnchorBlock(string(existing))
	if updated == string(existing) {
		return nil
	}

	if err := catalog.WriteFileAtomic(b.pfConfPath, []byte(updated), dataFilePerm); err != nil {
		return fmt.Errorf("update %s: %w", b.pfConfPath, err)
	}

	_, _ = b.runner.Run(ctx, pfctlBinary, "-f", b.pfConfPath)

	return nil
}

func renderDarwinAnchor(prefixes []netip.Prefix) string {
	entries := make([]string, 0, len(prefixes))
	for _, p := range prefixes {
		entries = append(entries, p.Masked().String())
	}

	return fmt.Sprintf("table <%s> persist { %s }\nblock return out quick inet proto { tcp udp } to <%s>\n",
		DarwinTableName,
		strings.Join(entries, ", "),
		DarwinTableName,
	)
}

func upsertPFAnchorBlock(content, anchorPath string) string {
	block := fmt.Sprintf("%s\nanchor \"%s\"\nload anchor \"%s\" from \"%s\"\n%s\n",
		darwinBlockStart,
		DarwinAnchorName,
		DarwinAnchorName,
		anchorPath,
		darwinBlockEnd,
	)

	stripped := stripPFAnchorBlock(content)
	if stripped != "" && !strings.HasSuffix(stripped, "\n") {
		stripped += "\n"
	}

	return stripped + block
}

func stripPFAnchorBlock(content string) string {
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))
	inside := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == darwinBlockStart {
			inside = true

			continue
		}

		if trimmed == darwinBlockEnd {
			inside = false

			continue
		}

		if !inside {
			out = append(out, line)
		}
	}

	return strings.Join(out, "\n")
}

func countTablePrefixes(stdout string) int {
	count := 0
	for rawLine := range strings.SplitSeq(stdout, "\n") {
		field := strings.TrimSpace(rawLine)
		if field == "" {
			continue
		}

		if _, err := netip.ParsePrefix(field); err == nil {
			count++
		} else if _, err := netip.ParseAddr(field); err == nil {
			count++
		}
	}

	return count
}

func renderLaunchDaemonPlist(binTarget string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>start</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
</dict>
</plist>
`, DarwinAnchorName, binTarget)
}
