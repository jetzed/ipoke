// Command update-prefixes regenerates data/google-prefixes.txt from upstream catalogs.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"

	"github.com/jetzed/ipoke/internal/catalog"
	"github.com/jetzed/ipoke/internal/config"
)

const (
	defaultPrefixRelPath = "data/google-prefixes.txt"
	filePerm             = 0o644
	appendPerm           = 0o600
)

type options struct {
	repoRoot     string
	googURL      string
	cloudURL     string
	githubOutput string
}

type outcome struct {
	changed bool
	added   int
	removed int
	total   int
}

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, nil); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout io.Writer, client *http.Client) error {
	fs := flag.NewFlagSet("update-prefixes", flag.ContinueOnError)
	opts := options{}
	fs.StringVar(&opts.repoRoot, "repo-root", ".", "path to repository root")
	fs.StringVar(&opts.googURL, "goog-url", defaultGoogURL, "Google global catalog HTTPS URL")
	fs.StringVar(&opts.cloudURL, "cloud-url", defaultCloudURL, "Google Cloud catalog HTTPS URL")
	fs.StringVar(&opts.githubOutput, "github-output", "", "optional GITHUB_OUTPUT file path")

	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}

	if client == nil {
		client = &http.Client{Timeout: config.DefaultHTTPTimeout}
	}

	res, err := execute(ctx, opts, client)
	if err != nil {
		return err
	}

	if opts.githubOutput != "" {
		if err := appendGitHubOutput(opts.githubOutput, res); err != nil {
			return err
		}
	}

	if !res.changed {
		_, _ = fmt.Fprintln(stdout, "No changes in data/google-prefixes.txt.")

		return nil
	}

	_, _ = fmt.Fprintf(stdout, "Regenerated %s (+%d/-%d, total=%d)\n", defaultPrefixRelPath, res.added, res.removed, res.total)

	return nil
}

func execute(ctx context.Context, opts options, client *http.Client) (outcome, error) {
	fetched, err := fetchGoogleCorePrefixes(ctx, client, opts.googURL, opts.cloudURL)
	if err != nil {
		return outcome{}, err
	}

	prefixPath := filepath.Join(opts.repoRoot, defaultPrefixRelPath)
	oldPrefixes, err := loadExistingPrefixes(prefixPath)
	if err != nil {
		return outcome{}, err
	}

	added, removed := catalog.Diff(oldPrefixes, fetched)
	if len(added) == 0 && len(removed) == 0 {
		return outcome{changed: false, total: len(fetched)}, nil
	}

	if err := catalog.WriteFileAtomic(prefixPath, []byte(catalog.FormatText(fetched)), filePerm); err != nil {
		return outcome{}, err
	}

	return outcome{
		changed: true,
		added:   len(added),
		removed: len(removed),
		total:   len(fetched),
	}, nil
}

func loadExistingPrefixes(path string) ([]netip.Prefix, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // Reads repository catalog path under --repo-root.
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}

		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	prefixes, err := catalog.ParseText(string(raw))
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}

	return prefixes, nil
}

func appendGitHubOutput(path string, res outcome) error {
	lines := []string{
		fmt.Sprintf("changed=%t\n", res.changed),
		fmt.Sprintf("added=%d\n", res.added),
		fmt.Sprintf("removed=%d\n", res.removed),
		fmt.Sprintf("total=%d\n", res.total),
	}

	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, appendPerm) //nolint:gosec // GITHUB_OUTPUT path is explicitly provided by caller/CI runner.
	if err != nil {
		return fmt.Errorf("open github-output %s: %w", path, err)
	}
	defer func() {
		_ = f.Close()
	}()

	for _, line := range lines {
		if _, err := f.WriteString(line); err != nil {
			return fmt.Errorf("write github-output %s: %w", path, err)
		}
	}

	return nil
}
