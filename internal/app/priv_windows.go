//go:build windows

package app

import "github.com/jetzed/ipoke/internal/runner"

func defaultPrivilegeChecker(cmdRunner runner.CommandRunner) runner.PrivilegeChecker {
	return runner.OSPrivilegeChecker{Runner: cmdRunner}
}
