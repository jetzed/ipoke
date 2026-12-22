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
	scanner := bufio.NewScanner(deps.Stdin)

	for {
		_, _ = fmt.Fprintf(deps.Stdout, "\n=== IPoke v%s (%s) ===\n", version.Version, deps.Backend.Name())
		if err := runStatus(ctx, deps); err != nil {
			_, _ = fmt.Fprintf(deps.Stderr, "[!] Could not read status: %v\n", err)
		}

		_, _ = fmt.Fprintln(deps.Stdout, "-----------------------------------------")
		_, _ = fmt.Fprintln(deps.Stdout, "1) Start   - Block Google IPv4 now")
		_, _ = fmt.Fprintln(deps.Stdout, "2) Stop    - Restore Google IPv4 now")
		_, _ = fmt.Fprintln(deps.Stdout, "3) Enable  - Persist across reboots")
		_, _ = fmt.Fprintln(deps.Stdout, "4) Disable - Remove persistence & unblock")
		_, _ = fmt.Fprintln(deps.Stdout, "5) Status  - Refresh status")
		_, _ = fmt.Fprintln(deps.Stdout, "6) Test     - Run connectivity checks")
		_, _ = fmt.Fprintln(deps.Stdout, "7) Download - Save prefix list locally")
		_, _ = fmt.Fprintln(deps.Stdout, "q) Exit")
		_, _ = fmt.Fprint(deps.Stdout, "Select [1-7/q]: ")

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

		if err := handleMenuChoice(ctx, choice, cfg, outPath, client, deps); err != nil {
			_, _ = fmt.Fprintf(deps.Stderr, "[!] %v\n", err)
		}
	}
}

func handleMenuChoice(ctx context.Context, choice string, cfg config.Config, outPath string, client *http.Client, deps Deps) error {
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
	default:
		_, _ = fmt.Fprintln(deps.Stdout, "Invalid selection. Choose 1-7 or q.")

		return nil
	}
}
