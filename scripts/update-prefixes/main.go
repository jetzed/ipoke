// Command update-prefixes checks Google IPv4 ranges and prepares an immutable PATCH release update.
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
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jetzed/ipoke/internal/catalog"
	"github.com/jetzed/ipoke/internal/config"
)

const (
	defaultPrefixRelPath  = "internal/catalog/google-prefixes.txt"
	defaultVersionRelPath = "VERSION"
	defaultGoVerRelPath   = "internal/version/version.go"
	defaultChangelogPath  = "CHANGELOG.md"
	filePerm              = 0o644
	semverParts           = 3
)

var (
	errInvalidVersion = errors.New("invalid semantic version")
	errVersionReplace = errors.New("could not update version literal")
	reGoVersion       = regexp.MustCompile(`(?m)^(\tVersion = ")\d+\.\d+\.\d+(")$`)
)

type options struct {
	repoRoot     string
	googURL      string
	cloudURL     string
	githubOutput string
	today        string
}

type outcome struct {
	changed bool
	version string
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
	fs.StringVar(&opts.today, "date", time.Now().UTC().Format("2006-01-02"), "ISO date for changelog entry")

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
		_, _ = fmt.Fprintln(stdout, "No changes in Google Core IPv4 prefixes.")

		return nil
	}

	_, _ = fmt.Fprintf(stdout, "Updated to v%s (+%d/-%d, total=%d)\n", res.version, res.added, res.removed, res.total)

	return nil
}

func execute(ctx context.Context, opts options, client *http.Client) (outcome, error) {
	fetched, err := fetchGoogleCorePrefixes(ctx, client, opts.googURL, opts.cloudURL)
	if err != nil {
		return outcome{}, err
	}

	prefixPath := filepath.Join(opts.repoRoot, defaultPrefixRelPath)
	oldBytes, err := os.ReadFile(prefixPath) //nolint:gosec // Reads repository prefix catalog under --repo-root.
	if err != nil {
		return outcome{}, fmt.Errorf("read %s: %w", prefixPath, err)
	}

	oldPrefixes, err := catalog.ParseText(string(oldBytes))
	if err != nil {
		return outcome{}, fmt.Errorf("parse %s: %w", prefixPath, err)
	}

	added, removed := catalog.Diff(oldPrefixes, fetched)
	if len(added) == 0 && len(removed) == 0 {
		return outcome{changed: false, total: len(fetched)}, nil
	}

	versionPath := filepath.Join(opts.repoRoot, defaultVersionRelPath)
	curVerBytes, err := os.ReadFile(versionPath) //nolint:gosec // Reads VERSION under --repo-root.
	if err != nil {
		return outcome{}, fmt.Errorf("read %s: %w", versionPath, err)
	}

	nextVer, err := bumpPatch(strings.TrimSpace(string(curVerBytes)))
	if err != nil {
		return outcome{}, err
	}

	if err := applyUpdates(opts.repoRoot, nextVer, opts.today, fetched, len(added), len(removed)); err != nil {
		return outcome{}, err
	}

	return outcome{
		changed: true,
		version: nextVer,
		added:   len(added),
		removed: len(removed),
		total:   len(fetched),
	}, nil
}

func applyUpdates(repoRoot, nextVer, today string, prefixes []netip.Prefix, added, removed int) error {
	prefixPath := filepath.Join(repoRoot, defaultPrefixRelPath)
	if err := catalog.WriteFileAtomic(prefixPath, []byte(catalog.FormatText(prefixes)), filePerm); err != nil {
		return err
	}

	versionPath := filepath.Join(repoRoot, defaultVersionRelPath)
	if err := catalog.WriteFileAtomic(versionPath, []byte(nextVer+"\n"), filePerm); err != nil {
		return err
	}

	goVerPath := filepath.Join(repoRoot, defaultGoVerRelPath)
	goVerBytes, err := os.ReadFile(goVerPath) //nolint:gosec // Reads internal/version/version.go under --repo-root.
	if err != nil {
		return fmt.Errorf("read %s: %w", goVerPath, err)
	}

	if !reGoVersion.Match(goVerBytes) {
		return fmt.Errorf("%w: %s", errVersionReplace, goVerPath)
	}

	updatedGoVer := reGoVersion.ReplaceAllString(string(goVerBytes), "${1}"+nextVer+"${2}")
	if err := catalog.WriteFileAtomic(goVerPath, []byte(updatedGoVer), filePerm); err != nil {
		return err
	}

	changelogPath := filepath.Join(repoRoot, defaultChangelogPath)
	changelogBytes, err := os.ReadFile(changelogPath) //nolint:gosec // Reads CHANGELOG.md under --repo-root.
	if err != nil {
		return fmt.Errorf("read %s: %w", changelogPath, err)
	}

	updatedChangelog := insertChangelogEntry(string(changelogBytes), nextVer, today, added, removed, len(prefixes))

	return catalog.WriteFileAtomic(changelogPath, []byte(updatedChangelog), filePerm)
}

func bumpPatch(current string) (string, error) {
	parts := strings.Split(current, ".")
	if len(parts) != semverParts {
		return "", fmt.Errorf("%w: %q", errInvalidVersion, current)
	}

	major, err := strconv.Atoi(parts[0])
	if err != nil || major < 0 {
		return "", fmt.Errorf("%w: %q", errInvalidVersion, current)
	}

	minor, err := strconv.Atoi(parts[1])
	if err != nil || minor < 0 {
		return "", fmt.Errorf("%w: %q", errInvalidVersion, current)
	}

	patch, err := strconv.Atoi(parts[2])
	if err != nil || patch < 0 {
		return "", fmt.Errorf("%w: %q", errInvalidVersion, current)
	}

	return fmt.Sprintf("%d.%d.%d", major, minor, patch+1), nil
}

func insertChangelogEntry(changelog, ver, today string, added, removed, total int) string {
	entry := fmt.Sprintf(
		"## [%s] - %s\n\n### Changed\n\n- Automated update of `internal/catalog/google-prefixes.txt` from Google IP\n  catalogs (+%d/-%d subnets, %d total).\n\n",
		ver, today, added, removed, total,
	)

	const unreleasedMarker = "## [Unreleased]"
	if idx := strings.Index(changelog, unreleasedMarker); idx != -1 {
		after := changelog[idx+len(unreleasedMarker):]
		if nextHeading := strings.Index(after, "\n## ["); nextHeading != -1 {
			splitAt := idx + len(unreleasedMarker) + nextHeading + 1

			return changelog[:splitAt] + entry + changelog[splitAt:]
		}

		return strings.TrimRight(changelog, "\n") + "\n\n" + entry
	}

	if firstVer := strings.Index(changelog, "## ["); firstVer != -1 {
		return changelog[:firstVer] + entry + changelog[firstVer:]
	}

	return strings.TrimRight(changelog, "\n") + "\n\n" + entry
}

func appendGitHubOutput(path string, res outcome) error {
	lines := []string{
		fmt.Sprintf("changed=%t\n", res.changed),
		fmt.Sprintf("total=%d\n", res.total),
	}
	if res.changed {
		lines = append(lines,
			fmt.Sprintf("version=%s\n", res.version),
			fmt.Sprintf("added=%d\n", res.added),
			fmt.Sprintf("removed=%d\n", res.removed),
		)
	}

	const appendPerm = 0o600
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
