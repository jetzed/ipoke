//go:build windows

package runner

import "context"

// OSPrivilegeChecker checks Administrator group membership on Windows.
type OSPrivilegeChecker struct {
	Runner CommandRunner
}

// IsAdmin returns true when the current PowerShell identity holds the Administrator role.
func (p OSPrivilegeChecker) IsAdmin(ctx context.Context) bool {
	cmdRunner := p.Runner
	if cmdRunner == nil {
		cmdRunner = ExecRunner{}
	}

	const script = "([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)"

	res, err := cmdRunner.Run(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	if err != nil {
		return false
	}

	return res.Stdout == "True\r\n" || res.Stdout == "True\n" || res.Stdout == "True"
}
