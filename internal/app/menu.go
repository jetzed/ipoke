package app

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/jetzed/ipoke/internal/config"
	"github.com/jetzed/ipoke/internal/version"
)

func runMenu(ctx context.Context, cfg config.Config, outPath string, client *http.Client, deps Deps) error {
	pal := newPalette(deps.IsTTY, deps.Getenv)
	scanner := bufio.NewScanner(deps.Stdin)

	isWindows := deps.Backend.Name() == "windows"
	maxChoice := "9"
	if isWindows {
		maxChoice = "7"
	}

	updateCh := startUpdateCheck(ctx, client)
	latestUpdate := ""
	promptedUpdate := false

	for {
		latestUpdate, updateCh = pollUpdateTag(latestUpdate, updateCh)
		if latestUpdate != "" && !promptedUpdate {
			promptedUpdate = true
			maybePromptUpdate(ctx, scanner, latestUpdate, client, deps, pal)
		}

		_, _ = fmt.Fprintf(deps.Stdout, "\n%s\n", pal.bold(pal.cyan(fmt.Sprintf("=== IPoke v%s (%s) ===", version.Version, deps.Backend.Name()))))
		if err := runStatus(ctx, deps); err != nil {
			_, _ = fmt.Fprintf(deps.Stderr, "%s Could not read status: %v\n", pal.red("[!]"), err)
		}

		printMenuItems(deps.Stdout, isWindows, maxChoice, pal)

		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return fmt.Errorf("read menu input: %w", err)
			}

			return nil
		}

		choice := strings.ToLower(strings.TrimSpace(scanner.Text()))
		if choice == "q" {
			_, _ = fmt.Fprintln(deps.Stdout, "Exiting.")

			return nil
		}

		if err := handleMenuChoice(ctx, choice, isWindows, maxChoice, cfg, outPath, client, scanner, deps); err != nil {
			_, _ = fmt.Fprintf(deps.Stderr, "%s %v\n", pal.red("[!]"), err)
		}
	}
}

func maybePromptUpdate(ctx context.Context, scanner *bufio.Scanner, latestTag string, client *http.Client, deps Deps, pal palette) {
	_, _ = fmt.Fprintf(deps.Stdout, "\n%s New release available: %s (current: v%s)\n",
		pal.yellow("[!]"), pal.cyan(latestTag), version.Version)
	_, _ = fmt.Fprint(deps.Stdout, pal.bold("Update now? [y/N]: "))

	if !scanner.Scan() {
		return
	}

	ans := strings.ToLower(strings.TrimSpace(scanner.Text()))
	if ans != "y" && ans != "yes" {
		return
	}

	if err := runUpdate(ctx, client, deps); err != nil {
		_, _ = fmt.Fprintf(deps.Stderr, "%s %v\n", pal.red("[!]"), err)
	}
}

func pollUpdateTag(current string, ch <-chan string) (string, <-chan string) {
	if current != "" || ch == nil {
		return current, ch
	}

	select {
	case tag, ok := <-ch:
		if !ok {
			return "", nil
		}

		if tag != "" {
			return tag, ch
		}
	default:
	}

	return current, ch
}

func printMenuItems(w io.Writer, isWindows bool, maxChoice string, pal palette) {
	_, _ = fmt.Fprintln(w, pal.dim("  --- Control ---"))
	if isWindows {
		_, _ = fmt.Fprintf(w, "  %s Start / Enable - Block Google IPv4 (persistent)\n", pal.cyan("1)"))
		_, _ = fmt.Fprintf(w, "  %s Stop / Disable - Restore Google IPv4\n", pal.cyan("2)"))
		_, _ = fmt.Fprintln(w, pal.dim("  --- Info & Data ---"))
		_, _ = fmt.Fprintf(w, "  %s Status         - Refresh status\n", pal.cyan("3)"))
		_, _ = fmt.Fprintf(w, "  %s Test           - Run connectivity checks\n", pal.cyan("4)"))
		_, _ = fmt.Fprintf(w, "  %s Download       - Save prefix list locally\n", pal.cyan("5)"))
		_, _ = fmt.Fprintln(w, pal.dim("  --- Setup ---"))
		_, _ = fmt.Fprintf(w, "  %s Install / Update - Copy to user bin & add to PATH\n", pal.cyan("6)"))
		_, _ = fmt.Fprintf(w, "  %s Uninstall      - Remove binary & PATH entry\n", pal.cyan("7)"))
	} else {
		_, _ = fmt.Fprintf(w, "  %s Start     - Block Google IPv4 now\n", pal.cyan("1)"))
		_, _ = fmt.Fprintf(w, "  %s Stop      - Restore Google IPv4 now\n", pal.cyan("2)"))
		_, _ = fmt.Fprintf(w, "  %s Enable    - Persist across reboots\n", pal.cyan("3)"))
		_, _ = fmt.Fprintf(w, "  %s Disable   - Remove persistence & unblock\n", pal.cyan("4)"))
		_, _ = fmt.Fprintln(w, pal.dim("  --- Info & Data ---"))
		_, _ = fmt.Fprintf(w, "  %s Status    - Refresh status\n", pal.cyan("5)"))
		_, _ = fmt.Fprintf(w, "  %s Test      - Run connectivity checks\n", pal.cyan("6)"))
		_, _ = fmt.Fprintf(w, "  %s Download  - Save prefix list locally\n", pal.cyan("7)"))
		_, _ = fmt.Fprintln(w, pal.dim("  --- Setup ---"))
		_, _ = fmt.Fprintf(w, "  %s Install / Update - Copy to user bin & add to PATH\n", pal.cyan("8)"))
		_, _ = fmt.Fprintf(w, "  %s Uninstall - Remove binary & PATH entry\n", pal.cyan("9)"))
	}

	_, _ = fmt.Fprintf(w, "  %s Exit\n", pal.dim("q)"))
	_, _ = fmt.Fprint(w, pal.bold(fmt.Sprintf("Select [1-%s/q]: ", maxChoice)))
}

func runInstallOrUpdate(ctx context.Context, client *http.Client, deps Deps) error {
	if dir, err := installDir(deps.Getenv); err == nil {
		if _, statErr := os.Stat(filepath.Join(dir, binaryName())); statErr == nil {
			return runUpdate(ctx, client, deps)
		}
	}

	return runInstall(ctx, deps)
}

func handleMenuChoice(ctx context.Context, choice string, isWindows bool, maxChoice string, cfg config.Config, outPath string, client *http.Client, scanner *bufio.Scanner, deps Deps) error {
	if isWindows {
		switch choice {
		case "3", "4", "5", "6", "7":
			choice = string(choice[0] + 2)
		case "8", "9":
			_, _ = fmt.Fprintf(deps.Stdout, "Invalid selection. Choose 1-%s or q.\n", maxChoice)

			return nil
		}
	}

	switch choice {
	case "1":
		return runStart(ctx, cfg, client, deps)
	case "2":
		return runStop(ctx, deps)
	case "3":
		return runEnable(ctx, cfg, client, deps)
	case "4":
		return runDisable(ctx, deps)
	case "5":
		return runStatus(ctx, deps)
	case "6":
		return runTest(ctx, cfg, client, deps)
	case "7":
		return runDownload(ctx, cfg, outPath, client, deps)
	case "8":
		return runInstallOrUpdate(ctx, client, deps)
	case "9":
		return runUninstall(ctx, uninstallOptions{}, scanner, deps)
	default:
		_, _ = fmt.Fprintf(deps.Stdout, "Invalid selection. Choose 1-%s or q.\n", maxChoice)

		return nil
	}
}
