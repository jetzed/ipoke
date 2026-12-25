package app

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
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

	for {
		_, _ = fmt.Fprintf(deps.Stdout, "\n%s\n", pal.bold(pal.cyan(fmt.Sprintf("=== IPoke v%s (%s) ===", version.Version, deps.Backend.Name()))))
		if err := runStatus(ctx, deps); err != nil {
			_, _ = fmt.Fprintf(deps.Stderr, "%s Could not read status: %v\n", pal.red("[!]"), err)
		}

		_, _ = fmt.Fprintln(deps.Stdout, pal.dim("  --- Control ---"))
		if isWindows {
			_, _ = fmt.Fprintf(deps.Stdout, "  %s Start / Enable - Block Google IPv4 (persistent)\n", pal.cyan("1)"))
			_, _ = fmt.Fprintf(deps.Stdout, "  %s Stop / Disable - Restore Google IPv4\n", pal.cyan("2)"))
			_, _ = fmt.Fprintln(deps.Stdout, pal.dim("  --- Info & Data ---"))
			_, _ = fmt.Fprintf(deps.Stdout, "  %s Status         - Refresh status\n", pal.cyan("3)"))
			_, _ = fmt.Fprintf(deps.Stdout, "  %s Test           - Run connectivity checks\n", pal.cyan("4)"))
			_, _ = fmt.Fprintf(deps.Stdout, "  %s Download       - Save prefix list locally\n", pal.cyan("5)"))
			_, _ = fmt.Fprintln(deps.Stdout, pal.dim("  --- Setup ---"))
			_, _ = fmt.Fprintf(deps.Stdout, "  %s Install / Update - Copy to user bin & add to PATH\n", pal.cyan("6)"))
			_, _ = fmt.Fprintf(deps.Stdout, "  %s Uninstall      - Remove binary & PATH entry\n", pal.cyan("7)"))
		} else {
			_, _ = fmt.Fprintf(deps.Stdout, "  %s Start     - Block Google IPv4 now\n", pal.cyan("1)"))
			_, _ = fmt.Fprintf(deps.Stdout, "  %s Stop      - Restore Google IPv4 now\n", pal.cyan("2)"))
			_, _ = fmt.Fprintf(deps.Stdout, "  %s Enable    - Persist across reboots\n", pal.cyan("3)"))
			_, _ = fmt.Fprintf(deps.Stdout, "  %s Disable   - Remove persistence & unblock\n", pal.cyan("4)"))
			_, _ = fmt.Fprintln(deps.Stdout, pal.dim("  --- Info & Data ---"))
			_, _ = fmt.Fprintf(deps.Stdout, "  %s Status    - Refresh status\n", pal.cyan("5)"))
			_, _ = fmt.Fprintf(deps.Stdout, "  %s Test      - Run connectivity checks\n", pal.cyan("6)"))
			_, _ = fmt.Fprintf(deps.Stdout, "  %s Download  - Save prefix list locally\n", pal.cyan("7)"))
			_, _ = fmt.Fprintln(deps.Stdout, pal.dim("  --- Setup ---"))
			_, _ = fmt.Fprintf(deps.Stdout, "  %s Install / Update - Copy to user bin & add to PATH\n", pal.cyan("8)"))
			_, _ = fmt.Fprintf(deps.Stdout, "  %s Uninstall - Remove binary & PATH entry\n", pal.cyan("9)"))
		}
		_, _ = fmt.Fprintf(deps.Stdout, "  %s Exit\n", pal.dim("q)"))
		_, _ = fmt.Fprint(deps.Stdout, pal.bold(fmt.Sprintf("Select [1-%s/q]: ", maxChoice)))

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
		return runTest(ctx, cfg, deps)
	case "7":
		return runDownload(ctx, cfg, outPath, client, deps)
	case "8":
		return runInstall(ctx, deps)
	case "9":
		return runUninstall(ctx, uninstallOptions{}, scanner, deps)
	default:
		_, _ = fmt.Fprintf(deps.Stdout, "Invalid selection. Choose 1-%s or q.\n", maxChoice)

		return nil
	}
}
