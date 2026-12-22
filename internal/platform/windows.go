package platform

import (
	"context"
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	"github.com/jetzed/ipoke/internal/catalog"
	"github.com/jetzed/ipoke/internal/runner"
)

const (
	// WindowsRuleName is the outbound WFP firewall rule display name managed by IPoke.
	WindowsRuleName = "IPoke-Google-IPv4-Block"
	// WindowsRuleDescription is the firewall rule description shown in Windows Defender Firewall.
	WindowsRuleDescription = "IPoke: force Google services over IPv6 by blocking IPv4"

	powershellBinary = "powershell.exe"
)

// WindowsBackend manages persistent outbound Windows Filtering Platform firewall rules.
type WindowsBackend struct {
	runner runner.CommandRunner
	priv   runner.PrivilegeChecker
}

// NewWindowsBackend constructs a Windows firewall backend.
func NewWindowsBackend(cmdRunner runner.CommandRunner, priv runner.PrivilegeChecker) *WindowsBackend {
	return &WindowsBackend{
		runner: cmdRunner,
		priv:   priv,
	}
}

// Name returns the platform identifier.
func (*WindowsBackend) Name() string { return "windows" }

// Start replaces the persistent outbound IPv4 block rule with prefixes.
func (b *WindowsBackend) Start(ctx context.Context, prefixes []netip.Prefix) error {
	if !b.priv.IsAdmin(ctx) {
		return fmt.Errorf("%w: run in an elevated PowerShell session", ErrAdminRequired)
	}

	if len(prefixes) == 0 {
		return catalog.ErrEmptyCatalog
	}

	script := buildWindowsStartScript(prefixes)
	if _, err := b.runner.RunWithStdin(ctx, script, powershellBinary, "-NoProfile", "-NonInteractive", "-Command", "-"); err != nil {
		return fmt.Errorf("apply Windows Firewall rule: %w", err)
	}

	return nil
}

// Stop removes the IPoke outbound firewall rule if present.
func (b *WindowsBackend) Stop(ctx context.Context) error {
	if !b.priv.IsAdmin(ctx) {
		return fmt.Errorf("%w: run in an elevated PowerShell session", ErrAdminRequired)
	}

	script := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
Get-NetFirewallRule -DisplayName '%s' -ErrorAction SilentlyContinue | Remove-NetFirewallRule
`, WindowsRuleName)

	if _, err := b.runner.RunWithStdin(ctx, script, powershellBinary, "-NoProfile", "-NonInteractive", "-Command", "-"); err != nil {
		return fmt.Errorf("remove Windows Firewall rule: %w", err)
	}

	return nil
}

// Enable delegates to Start because Windows Firewall rules persist across reboots natively.
func (b *WindowsBackend) Enable(ctx context.Context, prefixes []netip.Prefix, _ string) error {
	return b.Start(ctx, prefixes)
}

// Disable delegates to Stop because Windows Firewall rules persist across reboots natively.
func (b *WindowsBackend) Disable(ctx context.Context) error {
	return b.Stop(ctx)
}

// Status reports whether the IPoke outbound firewall rule is enabled and how many subnets it blocks.
func (b *WindowsBackend) Status(ctx context.Context) (Status, error) {
	script := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$rule = Get-NetFirewallRule -DisplayName '%s' -ErrorAction SilentlyContinue | Select-Object -First 1
if ($null -ne $rule -and $rule.Enabled -eq 'True') {
    $filter = Get-NetFirewallAddressFilter -AssociatedNetFirewallRule $rule -ErrorAction SilentlyContinue
    $count = 0
    if ($null -ne $filter -and $null -ne $filter.RemoteAddress) {
        $count = @($filter.RemoteAddress).Count
    }
    Write-Output ("ACTIVE:" + $count)
} else {
    Write-Output "INACTIVE"
}
`, WindowsRuleName)

	res, err := b.runner.RunWithStdin(ctx, script, powershellBinary, "-NoProfile", "-NonInteractive", "-Command", "-")
	if err != nil {
		return Status{Platform: b.Name()}, fmt.Errorf("query Windows Firewall rule: %w", err)
	}

	return parseWindowsStatus(res.Stdout), nil
}

func buildWindowsStartScript(prefixes []netip.Prefix) string {
	quoted := make([]string, 0, len(prefixes))
	for _, p := range prefixes {
		quoted = append(quoted, "'"+p.Masked().String()+"'")
	}

	return fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$addrs = @(%s)
Get-NetFirewallRule -DisplayName '%s' -ErrorAction SilentlyContinue | Remove-NetFirewallRule
New-NetFirewallRule -DisplayName '%s' -Description '%s' -Direction Outbound -Action Block -RemoteAddress $addrs | Out-Null
`, strings.Join(quoted, ", "), WindowsRuleName, WindowsRuleName, WindowsRuleDescription)
}

func parseWindowsStatus(stdout string) Status {
	status := Status{
		Platform:          "windows",
		PersistenceDetail: "Persistent across reboots (Windows Firewall)",
	}

	for rawLine := range strings.SplitSeq(stdout, "\n") {
		line := strings.TrimSpace(rawLine)
		if after, ok := strings.CutPrefix(line, "ACTIVE:"); ok {
			status.Active = true
			status.Persistent = true
			if count, err := strconv.Atoi(strings.TrimSpace(after)); err == nil && count >= 0 {
				status.ActiveCount = count
			}

			return status
		}

		if line == "INACTIVE" {
			status.Active = false
			status.Persistent = false
			status.PersistenceDetail = "INACTIVE (standard IPv4 routing active)"

			return status
		}
	}

	status.PersistenceDetail = "UNKNOWN"

	return status
}
