package app

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/jetzed/ipoke/internal/config"
	"github.com/jetzed/ipoke/internal/runner"
)

const (
	unixPathMarker = "# ipoke-path"
	binMode        = 0o755
)

var (
	// ErrRuleDecisionRequired is returned when uninstall is run while rules are active without an explicit choice.
	ErrRuleDecisionRequired = errors.New("active or persistent rules detected: choose --remove-rules or --keep-rules")
	// ErrUninstallCanceled is returned when the user cancels interactive uninstall.
	ErrUninstallCanceled = errors.New("uninstall canceled")
)

type uninstallOptions struct {
	removeRules bool
	keepRules   bool
}

func runInstall(ctx context.Context, deps Deps) error {
	pal := newPalette(deps.IsTTY, deps.Getenv)

	src, err := deps.ExePath()
	if err != nil {
		return fmt.Errorf("locate executable: %w", err)
	}

	if resolved, err := filepath.EvalSymlinks(src); err == nil {
		src = resolved
	}

	dir, err := installDir(runtime.GOOS, deps.Getenv)
	if err != nil {
		return err
	}

	dst := filepath.Join(dir, binaryName(runtime.GOOS))

	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create install dir %s: %w", dir, err)
	}

	if !samePath(src, dst) {
		if err := copyFileAtomic(src, dst, binMode); err != nil {
			return fmt.Errorf("install binary to %s: %w", dst, err)
		}
	}

	changed, err := updateUserPATH(ctx, runtime.GOOS, dir, true, deps.Getenv, deps.CmdRunner)
	if err != nil {
		return fmt.Errorf("update user PATH: %w", err)
	}

	_, _ = fmt.Fprintf(deps.Stdout, "%s Installed %s.\n", pal.green("[+]"), pal.cyan(dst))
	if changed {
		_, _ = fmt.Fprintf(deps.Stdout, "%s Added %s to user PATH. Open a new terminal to use `ipoke`.\n",
			pal.green("[+]"), pal.cyan(dir))
	} else {
		_, _ = fmt.Fprintf(deps.Stdout, "%s %s is already in user PATH.\n", pal.dim("[=]"), pal.cyan(dir))
	}

	return nil
}

func runUninstall(ctx context.Context, opts uninstallOptions, scanner *bufio.Scanner, deps Deps) error {
	pal := newPalette(deps.IsTTY, deps.Getenv)

	if opts.removeRules && opts.keepRules {
		return fmt.Errorf("%w: --remove-rules and --keep-rules are mutually exclusive", ErrUsage)
	}

	removeRules, err := resolveRuleAction(ctx, scanner, opts, deps)
	if err != nil {
		return err
	}

	if removeRules {
		if err := deps.Backend.Disable(ctx); err != nil {
			return fmt.Errorf("disable active rules: %w", err)
		}

		_, _ = fmt.Fprintf(deps.Stdout, "%s Disabled active rules and persistence.\n", pal.green("[+]"))
	}

	dir, err := installDir(runtime.GOOS, deps.Getenv)
	if err != nil {
		return err
	}

	dst := filepath.Join(dir, binaryName(runtime.GOOS))
	removedBinary, scheduledDelete, err := removeInstalledBinary(dst, runtime.GOOS)
	if err != nil {
		return err
	}

	changed, err := updateUserPATH(ctx, runtime.GOOS, dir, false, deps.Getenv, deps.CmdRunner)
	if err != nil {
		return fmt.Errorf("remove from user PATH: %w", err)
	}

	switch {
	case scheduledDelete:
		_, _ = fmt.Fprintf(deps.Stdout, "%s Scheduled removal of %s (currently running).\n", pal.yellow("[!]"), pal.cyan(dst))
	case removedBinary:
		_, _ = fmt.Fprintf(deps.Stdout, "%s Removed %s.\n", pal.green("[+]"), pal.cyan(dst))
	default:
		_, _ = fmt.Fprintf(deps.Stdout, "%s No installed binary found at %s.\n", pal.dim("[=]"), pal.cyan(dst))
	}

	if changed {
		_, _ = fmt.Fprintf(deps.Stdout, "%s Removed %s from user PATH.\n", pal.green("[+]"), pal.cyan(dir))
	}

	return nil
}

func resolveRuleAction(ctx context.Context, scanner *bufio.Scanner, opts uninstallOptions, deps Deps) (bool, error) {
	st, err := deps.Backend.Status(ctx)
	if err != nil {
		return false, fmt.Errorf("check rule status: %w", err)
	}

	if !st.Active && !st.Persistent {
		return false, nil
	}

	if opts.removeRules {
		return true, nil
	}

	if opts.keepRules {
		return false, nil
	}

	if !deps.IsTTY {
		return false, ErrRuleDecisionRequired
	}

	return promptRuleDecision(scanner, deps)
}

func promptRuleDecision(scanner *bufio.Scanner, deps Deps) (bool, error) {
	pal := newPalette(deps.IsTTY, deps.Getenv)
	if scanner == nil {
		scanner = bufio.NewScanner(deps.Stdin)
	}

	_, _ = fmt.Fprintf(deps.Stdout, "\n%s Active or persistent IPoke rules were detected.\n", pal.yellow("[!]"))
	_, _ = fmt.Fprintf(deps.Stdout, "  %s Remove rules & persistence, then uninstall\n", pal.cyan("1)"))
	_, _ = fmt.Fprintf(deps.Stdout, "  %s Keep rules as-is, then uninstall\n", pal.cyan("2)"))
	_, _ = fmt.Fprintf(deps.Stdout, "  %s Cancel uninstall\n", pal.dim("c)"))
	_, _ = fmt.Fprint(deps.Stdout, pal.bold("Choose [1/2/c]: "))

	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return false, fmt.Errorf("read uninstall decision: %w", err)
		}

		return false, ErrUninstallCanceled
	}

	switch strings.ToLower(strings.TrimSpace(scanner.Text())) {
	case "1", "r", "remove":
		return true, nil
	case "2", "k", "keep":
		return false, nil
	default:
		return false, ErrUninstallCanceled
	}
}

func binaryName(goos string) string {
	if goos == "windows" {
		return "ipoke.exe"
	}

	return "ipoke"
}

func installDir(goos string, getenv config.LookupFunc) (string, error) {
	if goos == "windows" {
		if local, ok := getenv("LOCALAPPDATA"); ok && strings.TrimSpace(local) != "" {
			return filepath.Join(strings.TrimSpace(local), "Programs", "ipoke"), nil
		}

		return "", errors.New("LOCALAPPDATA is not set")
	}

	if xdg, ok := getenv("XDG_BIN_HOME"); ok && strings.TrimSpace(xdg) != "" {
		return strings.TrimSpace(xdg), nil
	}

	home, ok := getenv("HOME")
	if !ok || strings.TrimSpace(home) == "" {
		return "", errors.New("HOME is not set")
	}

	return filepath.Join(strings.TrimSpace(home), ".local", "bin"), nil
}

func samePath(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return a == b
	}

	if runtime.GOOS == "windows" {
		return strings.EqualFold(absA, absB)
	}

	return absA == absB
}

func copyFileAtomic(src, dst string, mode os.FileMode) error {
	in, err := os.Open(filepath.Clean(src))
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	tmp, err := os.CreateTemp(filepath.Dir(dst), ".ipoke-install-*")
	if err != nil {
		return err
	}

	tmpPath := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpPath) }

	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		cleanup()

		return err
	}

	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		cleanup()

		return err
	}

	if err := tmp.Close(); err != nil {
		cleanup()

		return err
	}

	if err := os.Rename(tmpPath, dst); err != nil {
		cleanup()

		return err
	}

	return nil
}

func removeInstalledBinary(dst, goos string) (removed bool, scheduled bool, err error) {
	if _, statErr := os.Stat(dst); errors.Is(statErr, os.ErrNotExist) {
		return false, false, nil
	}

	if err := os.Remove(dst); err != nil {
		if goos != "windows" {
			return false, false, fmt.Errorf("remove %s: %w", dst, err)
		}

		// On Windows a running executable cannot be unlinked directly; rename it aside.
		aside := dst + ".old"
		_ = os.Remove(aside)
		if renameErr := os.Rename(dst, aside); renameErr != nil {
			return false, false, fmt.Errorf("remove %s: %w", dst, err)
		}

		return false, true, nil
	}

	if goos == "windows" {
		_ = os.Remove(filepath.Dir(dst))
	}

	return true, false, nil
}

func updateUserPATH(ctx context.Context, goos, dir string, add bool, getenv config.LookupFunc, r runner.CommandRunner) (bool, error) {
	if goos == "windows" {
		return updateWindowsUserPATH(ctx, dir, add, r)
	}

	return updateUnixUserPATH(dir, add, getenv)
}

func updateWindowsUserPATH(ctx context.Context, dir string, add bool, r runner.CommandRunner) (bool, error) {
	escaped := strings.ReplaceAll(dir, "'", "''")
	action := "add"
	if !add {
		action = "remove"
	}

	script := fmt.Sprintf(
		"$d='%s'.TrimEnd('\\'); $cur=[Environment]::GetEnvironmentVariable('Path','User'); if (-not $cur) { $cur='' }; "+
			"$parts=$cur.Split(';') | Where-Object { $_ -ne '' }; "+
			"$exists=$parts | Where-Object { $_.TrimEnd('\\') -ieq $d }; "+
			"if ('%s' -eq 'add') { if (-not $exists) { $new=($parts + $d) -join ';'; [Environment]::SetEnvironmentVariable('Path',$new,'User'); 'CHANGED' } else { 'UNCHANGED' } } "+
			"else { if ($exists) { $new=($parts | Where-Object { $_.TrimEnd('\\') -ine $d }) -join ';'; [Environment]::SetEnvironmentVariable('Path',$new,'User'); 'CHANGED' } else { 'UNCHANGED' } }\n",
		escaped, action,
	)

	res, err := r.RunWithStdin(ctx, script, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "-")
	if err != nil {
		return false, err
	}

	return strings.TrimSpace(res.Stdout) == "CHANGED", nil
}

func updateUnixUserPATH(dir string, add bool, getenv config.LookupFunc) (bool, error) {
	profile, err := unixProfilePath(getenv)
	if err != nil {
		return false, err
	}

	data, err := os.ReadFile(profile) //nolint:gosec // profile is HOME plus a fixed dotfile name.
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}

	line := fmt.Sprintf("export PATH=%q %s", dir+":$PATH", unixPathMarker)
	updated, changed := rewriteProfileLines(string(data), line, add)
	if !changed {
		return false, nil
	}

	if err := os.WriteFile(profile, []byte(updated), 0o600); err != nil { //nolint:gosec // profile is HOME plus a fixed dotfile name.
		return false, err
	}

	return true, nil
}

func unixProfilePath(getenv config.LookupFunc) (string, error) {
	home, ok := getenv("HOME")
	if !ok || strings.TrimSpace(home) == "" {
		return "", errors.New("HOME is not set")
	}

	shell, _ := getenv("SHELL")
	base := filepath.Base(shell)
	switch base {
	case "zsh":
		return filepath.Join(home, ".zshrc"), nil
	case "bash":
		return filepath.Join(home, ".bashrc"), nil
	default:
		return filepath.Join(home, ".profile"), nil
	}
}

func rewriteProfileLines(content, exportLine string, add bool) (string, bool) {
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines)+1)
	found := false

	for _, l := range lines {
		if strings.Contains(l, unixPathMarker) {
			found = true
			if !add {
				continue
			}
		}

		out = append(out, l)
	}

	if add && !found {
		if len(out) > 0 && out[len(out)-1] == "" {
			out[len(out)-1] = exportLine
		} else {
			out = append(out, exportLine)
		}

		out = append(out, "")

		return strings.Join(out, "\n"), true
	}

	if !add && found {
		return strings.Join(out, "\n"), true
	}

	return content, false
}
