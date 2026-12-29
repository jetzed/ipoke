// Package runner abstracts OS command execution and privilege checks for testability.
package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Result captures the output and exit status of an executed command.
type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// CommandRunner executes external OS binaries without invoking an intermediate shell.
type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (Result, error)
	RunWithStdin(ctx context.Context, stdin, name string, args ...string) (Result, error)
	LookPath(file string) (string, error)
}

// PrivilegeChecker reports whether the current process holds administrative privileges.
type PrivilegeChecker interface {
	IsAdmin(ctx context.Context) bool
}

// ExecRunner executes commands directly through os/exec.
type ExecRunner struct{}

// Run executes name with args and captures stdout, stderr, and exit code.
func (ExecRunner) Run(ctx context.Context, name string, args ...string) (Result, error) {
	return ExecRunner{}.RunWithStdin(ctx, "", name, args...)
}

// RunWithStdin executes name with args, piping stdin when non-empty.
func (ExecRunner) RunWithStdin(ctx context.Context, stdin, name string, args ...string) (Result, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // Callers pass explicit binary paths and validated argv slices.

	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	res := Result{
		Stdout: stdout.String(),
		Stderr: stderr.String(),
	}

	if err == nil {
		return res, nil
	}

	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		res.ExitCode = exitErr.ExitCode()

		return res, fmt.Errorf("command %s exited with status %d: %w", name, res.ExitCode, err)
	}

	return res, fmt.Errorf("command %s failed to run: %w", name, err)
}

// LookPath searches for an executable named file in the system PATH.
func (ExecRunner) LookPath(file string) (string, error) {
	return exec.LookPath(file)
}
