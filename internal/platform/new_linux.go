//go:build linux

package platform

import "github.com/jetzed/ipoke/internal/runner"

// NewDefaultBackend returns the Linux routing/systemd backend.
func NewDefaultBackend(cmdRunner runner.CommandRunner, priv runner.PrivilegeChecker) Backend {
	return NewLinuxBackend(cmdRunner, priv, LinuxOptions{})
}
