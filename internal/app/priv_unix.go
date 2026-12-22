//go:build !windows

package app

import "github.com/jetzed/ipoke/internal/runner"

func defaultPrivilegeChecker(_ runner.CommandRunner) runner.PrivilegeChecker {
	return runner.OSPrivilegeChecker{}
}
