//go:build windows

package platform

import "github.com/jetzed/ipoke/internal/runner"

// NewDefaultBackend returns the Windows Filtering Platform firewall backend.
func NewDefaultBackend(cmdRunner runner.CommandRunner, priv runner.PrivilegeChecker) Backend {
	return NewWindowsBackend(cmdRunner, priv)
}
