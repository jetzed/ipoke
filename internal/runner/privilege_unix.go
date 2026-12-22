//go:build !windows

package runner

import (
	"context"
	"os"
)

// OSPrivilegeChecker checks root privileges on Unix-like operating systems.
type OSPrivilegeChecker struct{}

// IsAdmin returns true when the effective user ID is 0 (root).
func (OSPrivilegeChecker) IsAdmin(_ context.Context) bool {
	return os.Geteuid() == 0
}
