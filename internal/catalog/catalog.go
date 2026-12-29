// Package catalog parses, validates, fetches, and saves IPv4 CIDR prefix lists.
package catalog

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jetzed/ipoke/internal/config"
	"github.com/jetzed/ipoke/internal/version"
)

const (
	maxPrefixListBytes = 1024 * 1024
	dirPerm            = 0o750
	filePerm           = 0o644
)

// Sentinel errors returned when parsing, loading, or fetching prefixes fails.
var (
	ErrEmptyCatalog    = errors.New("prefix list is empty")
	ErrInvalidPrefix   = errors.New("invalid IPv4 CIDR prefix")
	ErrCatalogTooLarge = errors.New("prefix list response exceeded maximum size")
	ErrHTTPStatus      = errors.New("unexpected HTTP status")
	ErrNoPrefixSource  = errors.New("no prefix list available; check connectivity or pass --prefixes-file")
)

// LoadResult describes the effective prefixes loaded and where they originated.
type LoadResult struct {
	Prefixes []netip.Prefix
	Source   string
	Warning  string
}

// ParseText parses newline-delimited IPv4 CIDR prefixes, skipping blank lines and comments.
// It performs syntax validation only and enforces no hardcoded IP exclusions.
func ParseText(text string) ([]netip.Prefix, error) {
	lines := strings.Split(text, "\n")
	prefixes := make([]netip.Prefix, 0, len(lines))

	for i, rawLine := range lines {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		p, err := netip.ParsePrefix(line)
		if err != nil || !p.Addr().Is4() {
			return nil, fmt.Errorf("%w on line %d: %q", ErrInvalidPrefix, i+1, line)
		}

		prefixes = append(prefixes, p.Masked())
	}

	prefixes = SortAndDedupe(prefixes)
	if len(prefixes) == 0 {
		return nil, ErrEmptyCatalog
	}

	return prefixes, nil
}

// FormatText serializes prefixes as canonical sorted LF-delimited text.
func FormatText(prefixes []netip.Prefix) string {
	sorted := SortAndDedupe(slices.Clone(prefixes))
	var b strings.Builder

	for _, p := range sorted {
		b.WriteString(p.String())
		b.WriteByte('\n')
	}

	return b.String()
}

// FetchText downloads and syntax-validates the plain-text prefix list in memory.
func FetchText(ctx context.Context, client *http.Client, rawURL string) ([]netip.Prefix, error) {
	if client == nil {
		client = http.DefaultClient
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	req.Header.Set("User-Agent", "ipoke/"+version.Version)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("execute request: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: %d for %s", ErrHTTPStatus, resp.StatusCode, rawURL)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPrefixListBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if len(body) > maxPrefixListBytes {
		return nil, fmt.Errorf("%w: %s", ErrCatalogTooLarge, rawURL)
	}

	return ParseText(string(body))
}

// DownloadTo fetches the remote prefix list and writes it atomically to outPath.
func DownloadTo(ctx context.Context, client *http.Client, rawURL, outPath string) ([]netip.Prefix, error) {
	prefixes, err := FetchText(ctx, client, rawURL)
	if err != nil {
		return nil, err
	}

	if err := WriteFileAtomic(outPath, []byte(FormatText(prefixes)), filePerm); err != nil {
		return nil, err
	}

	return prefixes, nil
}

// LoadEffective loads prefixes from the remote URL or an explicitly provided local file.
// It never writes files to disk and carries no embedded fallback list.
func LoadEffective(ctx context.Context, cfg config.Config, client *http.Client) (LoadResult, error) {
	var warnings []string

	if !cfg.NoFetch {
		prefixes, err := FetchText(ctx, client, cfg.PrefixesURL)
		if err == nil {
			return LoadResult{
				Prefixes: prefixes,
				Source:   cfg.PrefixesURL,
			}, nil
		}

		warnings = append(warnings, fmt.Sprintf("online fetch failed: %v", err))
	}

	if cfg.PrefixesFile != "" {
		raw, err := os.ReadFile(cfg.PrefixesFile)
		if err != nil {
			return LoadResult{}, fmt.Errorf("read local prefix file %s: %w", cfg.PrefixesFile, err)
		}

		prefixes, parseErr := ParseText(string(raw))
		if parseErr != nil {
			return LoadResult{}, fmt.Errorf("parse local prefix file %s: %w", cfg.PrefixesFile, parseErr)
		}

		return LoadResult{
			Prefixes: prefixes,
			Source:   cfg.PrefixesFile,
			Warning:  strings.Join(warnings, "; "),
		}, nil
	}

	if len(warnings) > 0 {
		return LoadResult{}, fmt.Errorf("%w (%s)", ErrNoPrefixSource, strings.Join(warnings, "; "))
	}

	return LoadResult{}, ErrNoPrefixSource
}

// Diff returns added and removed prefixes comparing next against prev.
func Diff(prev, next []netip.Prefix) (added, removed []netip.Prefix) {
	prevSet := make(map[netip.Prefix]struct{}, len(prev))
	for _, p := range prev {
		prevSet[p.Masked()] = struct{}{}
	}

	nextSet := make(map[netip.Prefix]struct{}, len(next))
	for _, p := range next {
		nextSet[p.Masked()] = struct{}{}
	}

	for p := range nextSet {
		if _, ok := prevSet[p]; !ok {
			added = append(added, p)
		}
	}

	for p := range prevSet {
		if _, ok := nextSet[p]; !ok {
			removed = append(removed, p)
		}
	}

	return SortAndDedupe(added), SortAndDedupe(removed)
}

// SortAndDedupe sorts IPv4 prefixes canonically and removes duplicates.
func SortAndDedupe(prefixes []netip.Prefix) []netip.Prefix {
	if len(prefixes) == 0 {
		return nil
	}

	slices.SortFunc(prefixes, func(a, b netip.Prefix) int {
		if addrCmp := a.Addr().Compare(b.Addr()); addrCmp != 0 {
			return addrCmp
		}

		return cmp.Compare(a.Bits(), b.Bits())
	})

	return slices.Compact(prefixes)
}

// WriteFileAtomic writes data to path via a temp file in the same directory and renames it.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}

	tmpFile, err := os.CreateTemp(dir, ".ipoke-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}

	tmpName := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()

		return fmt.Errorf("write temp file %s: %w", tmpName, err)
	}

	if err := tmpFile.Chmod(perm); err != nil {
		_ = tmpFile.Close()

		return fmt.Errorf("chmod temp file %s: %w", tmpName, err)
	}

	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()

		return fmt.Errorf("sync temp file %s: %w", tmpName, err)
	}

	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close temp file %s: %w", tmpName, err)
	}

	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}

	cleanup = false

	return nil
}
