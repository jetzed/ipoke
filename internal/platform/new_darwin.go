//go:build darwin

package platform

import "github.com/jetzed/ipoke/internal/runner"

// NewDefaultBackend returns the macOS PF anchor and LaunchDaemon backend.
func NewDefaultBackend(cmdRunner runner.CommandRunner, priv runner.PrivilegeChecker) Backend {
	return NewDarwinBackend(cmdRunner, priv, DarwinOptions{})
}
