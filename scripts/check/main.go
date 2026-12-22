// Command check enforces cross-platform repository invariants (encoding, hooks, pins, sync, commits).
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/jetzed/ipoke/internal/catalog"
)

const (
	minArgs         = 2
	maxCommitHeader = 72
)

var (
	errPolicy          = errors.New("repository policy check failed")
	reConventional     = regexp.MustCompile(`^(feat|fix|docs|style|refactor|perf|test|build|ci|chore|revert)(\([a-z0-9._-]+\))?!?: [^\s].*$`)
	reGoVersion        = regexp.MustCompile(`(?m)^\tVersion = "(\d+\.\d+\.\d+)"$`)
	reChangelogVersion = regexp.MustCompile(`(?m)^## \[(\d+\.\d+\.\d+)\] - \d{4}-\d{2}-\d{2}$`)
	reWorkflowUses     = regexp.MustCompile(`(?m)^\s*(?:-\s*)?uses:\s*([^\s#]+)`)
	rePinnedSHA        = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)*@[0-9a-f]{40}$`)
	reEnvLookup        = regexp.MustCompile(`"(IPOKE_[A-Z0-9_]+)"`)
	reEnvExampleKey    = regexp.MustCompile(`(?m)^(IPOKE_[A-Z0-9_]+)=`)
	reMarkdownLink     = regexp.MustCompile(`\[[^\]]+\]\(([^)]+)\)`)
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "check: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("%w: usage: check <all|files|fmt|build|commit-msg> [args...]", errPolicy)
	}

	switch args[0] {
	case "all":
		return checkAll(ctx, ".")
	case "files":
		return checkFiles(".", args[1:])
	case "fmt":
		return checkFmt(ctx, ".")
	case "build":
		return checkBuild(ctx, ".")
	case "commit-msg":
		if len(args) < minArgs {
			return fmt.Errorf("%w: commit-msg requires a file path", errPolicy)
		}

		return checkCommitMsgFile(args[1])
	default:
		return fmt.Errorf("%w: unknown subcommand %q", errPolicy, args[0])
	}
}

func checkAll(ctx context.Context, root string) error {
	tracked, err := listTrackedFiles(ctx, root)
	if err != nil {
		return err
	}

	var errs []string
	errs = append(errs, validateFiles(root, tracked)...)
	errs = append(errs, checkHookModes(ctx, root)...)
	errs = append(errs, checkPrefixCatalog(root)...)
	errs = append(errs, checkVersionSync(root)...)
	errs = append(errs, checkEnvSync(root)...)
	errs = append(errs, checkAgentsFile(root)...)
	errs = append(errs, checkWorkflowPins(root)...)
	errs = append(errs, checkMarkdownLinks(root, tracked)...)

	if len(errs) > 0 {
		return fmt.Errorf("%w:\n  - %s", errPolicy, strings.Join(errs, "\n  - "))
	}

	return nil
}

func checkFiles(root string, files []string) error {
	var errs []string
	errs = append(errs, validateFiles(root, files)...)

	for _, f := range files {
		clean := filepath.ToSlash(f)
		if clean == "data/google-prefixes.txt" {
			errs = append(errs, checkPrefixCatalog(root)...)
		}

		if strings.HasPrefix(clean, ".github/workflows/") && strings.HasSuffix(clean, ".yml") {
			errs = append(errs, checkWorkflowFilePins(filepath.Join(root, f), clean)...)
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("%w:\n  - %s", errPolicy, strings.Join(errs, "\n  - "))
	}

	return nil
}

func validateFiles(root string, files []string) []string {
	var errs []string

	for _, rel := range files {
		slash := filepath.ToSlash(rel)
		if isBinaryExt(slash) {
			continue
		}

		full := filepath.Join(root, rel)
		data, err := os.ReadFile(full) //nolint:gosec // Paths come from git ls-files or staged file args within the repository.
		if err != nil {
			continue
		}

		if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
			errs = append(errs, slash+": UTF-8 BOM is forbidden")
		}

		if !utf8.Valid(data) {
			errs = append(errs, slash+": file is not valid UTF-8")
		}

		if bytes.Contains(data, []byte("\r")) {
			errs = append(errs, slash+": CRLF/CR line endings are forbidden (use LF)")
		}

		if len(data) > 0 && data[len(data)-1] != '\n' {
			errs = append(errs, slash+": missing final trailing newline")
		}
	}

	return errs
}

func checkHookModes(ctx context.Context, root string) []string {
	cmd := exec.CommandContext(ctx, "git", "ls-files", "-s", ".githooks")
	cmd.Dir = root

	out, err := cmd.Output()
	if err != nil {
		return []string{fmt.Sprintf("git ls-files .githooks failed: %v", err)}
	}

	var errs []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) >= 4 && fields[0] != "100755" {
			errs = append(errs, fmt.Sprintf("%s: git mode is %s, want 100755", fields[3], fields[0]))
		}
	}

	return errs
}

func checkPrefixCatalog(root string) []string {
	const relPath = "data/google-prefixes.txt"
	path := filepath.Join(root, relPath)
	raw, err := os.ReadFile(path) //nolint:gosec // Reads fixed repository catalog path under root.
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}

		return []string{fmt.Sprintf("read prefix catalog: %v", err)}
	}

	prefixes, err := catalog.ParseText(string(raw))
	if err != nil {
		return []string{relPath + " invalid: " + err.Error()}
	}

	dnsPrimary := netip.AddrFrom4([4]byte{8, 8, 8, 8})
	dnsSecondary := netip.AddrFrom4([4]byte{8, 8, 4, 4})
	for _, p := range prefixes {
		if p.Contains(dnsPrimary) || p.Contains(dnsSecondary) {
			return []string{relPath + ": prefix covers excluded Google Public DNS address: " + p.String()}
		}
	}

	canonical := catalog.FormatText(prefixes)
	if string(raw) != canonical {
		return []string{relPath + " is not canonically sorted/deduplicated"}
	}

	return nil
}

func checkVersionSync(root string) []string {
	var errs []string

	verBytes, err := os.ReadFile(filepath.Join(root, "VERSION")) //nolint:gosec // Reads fixed VERSION file under repo root.
	if err != nil {
		return []string{fmt.Sprintf("read VERSION: %v", err)}
	}

	ver := strings.TrimSpace(string(verBytes))

	goVerBytes, err := readRepoFile(root, "internal/version/version.go")
	if err != nil {
		return []string{fmt.Sprintf("read internal/version/version.go: %v", err)}
	}

	goMatch := reGoVersion.FindStringSubmatch(string(goVerBytes))
	if len(goMatch) < 2 || goMatch[1] != ver {
		errs = append(errs, fmt.Sprintf("version mismatch: VERSION=%q vs internal/version/version.go", ver))
	}

	clBytes, err := readRepoFile(root, "CHANGELOG.md")
	if err != nil {
		return []string{fmt.Sprintf("read CHANGELOG.md: %v", err)}
	}

	clMatch := reChangelogVersion.FindStringSubmatch(string(clBytes))
	if len(clMatch) < 2 || clMatch[1] != ver {
		errs = append(errs, fmt.Sprintf("version mismatch: VERSION=%q vs top CHANGELOG.md release", ver))
	}

	return errs
}

func checkEnvSync(root string) []string {
	cfgBytes, err := readRepoFile(root, "internal/config/config.go")
	if err != nil {
		return []string{fmt.Sprintf("read internal/config/config.go: %v", err)}
	}

	envBytes, err := readRepoFile(root, ".env.example")
	if err != nil {
		return []string{fmt.Sprintf("read .env.example: %v", err)}
	}

	cfgKeys := make(map[string]struct{})
	for _, m := range reEnvLookup.FindAllStringSubmatch(string(cfgBytes), -1) {
		cfgKeys[m[1]] = struct{}{}
	}

	exampleKeys := make(map[string]struct{})
	for _, m := range reEnvExampleKey.FindAllStringSubmatch(string(envBytes), -1) {
		exampleKeys[m[1]] = struct{}{}
	}

	var errs []string
	for k := range cfgKeys {
		if _, ok := exampleKeys[k]; !ok {
			errs = append(errs, fmt.Sprintf(".env.example missing key %s used in internal/config/config.go", k))
		}
	}

	for k := range exampleKeys {
		if _, ok := cfgKeys[k]; !ok {
			errs = append(errs, ".env.example documents unused key "+k)
		}
	}

	return errs
}

func checkMarkdownLinks(root string, tracked []string) []string {
	var errs []string

	for _, rel := range tracked {
		slash := filepath.ToSlash(rel)
		if !strings.HasSuffix(strings.ToLower(slash), ".md") {
			continue
		}

		data, err := readRepoFile(root, slash)
		if err != nil {
			errs = append(errs, slash+": read failed: "+err.Error())

			continue
		}

		dir := filepath.Dir(filepath.FromSlash(slash))
		for _, m := range reMarkdownLink.FindAllStringSubmatch(string(data), -1) {
			target := strings.TrimSpace(m[1])
			if target == "" || strings.HasPrefix(target, "#") ||
				strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") ||
				strings.HasPrefix(target, "mailto:") {
				continue
			}

			pathPart, _, _ := strings.Cut(target, "#")
			if pathPart == "" {
				continue
			}

			resolved := filepath.Join(root, dir, filepath.FromSlash(pathPart))
			if _, statErr := os.Stat(resolved); statErr != nil {
				errs = append(errs, slash+": broken relative link "+target)
			}
		}
	}

	return errs
}

func checkAgentsFile(root string) []string {
	data, err := readRepoFile(root, "AGENTS.md")
	if err != nil {
		return []string{fmt.Sprintf("read AGENTS.md: %v", err)}
	}

	text := string(data)
	var errs []string

	if !strings.Contains(text, "Standards last reviewed:") {
		errs = append(errs, "AGENTS.md missing 'Standards last reviewed:' line")
	}

	if !strings.Contains(text, "Review interval:") {
		errs = append(errs, "AGENTS.md missing 'Review interval:' line")
	}

	return errs
}

func checkWorkflowPins(root string) []string {
	entries, err := os.ReadDir(filepath.Join(root, ".github/workflows"))
	if err != nil {
		return []string{fmt.Sprintf("read .github/workflows: %v", err)}
	}

	var errs []string
	for _, e := range entries {
		if e.IsDir() || (!strings.HasSuffix(e.Name(), ".yml") && !strings.HasSuffix(e.Name(), ".yaml")) {
			continue
		}

		rel := ".github/workflows/" + e.Name()
		errs = append(errs, checkWorkflowFilePins(filepath.Join(root, rel), rel)...)
	}

	return errs
}

func checkWorkflowFilePins(fullPath, displayPath string) []string {
	data, err := os.ReadFile(fullPath) //nolint:gosec // Reads workflow YAML files enumerated under .github/workflows or caller test dir.
	if err != nil {
		return []string{fmt.Sprintf("read %s: %v", displayPath, err)}
	}

	text := string(data)
	var errs []string

	if strings.Contains(text, "TODO(pin-sha)") || strings.Contains(text, "TODO(pin-digest)") {
		errs = append(errs, displayPath+" contains unresolved pin TODO")
	}

	for _, match := range reWorkflowUses.FindAllStringSubmatch(text, -1) {
		ref := strings.Trim(match[1], `"'`)
		if strings.HasPrefix(ref, "./") {
			continue
		}

		if !rePinnedSHA.MatchString(ref) {
			errs = append(errs, fmt.Sprintf("%s: unpinned action reference %q (must use 40-char commit SHA)", displayPath, ref))
		}
	}

	return errs
}

func checkFmt(ctx context.Context, root string) error {
	tracked, err := listTrackedFiles(ctx, root)
	if err != nil {
		return err
	}

	var goFiles []string
	for _, f := range tracked {
		if strings.HasSuffix(f, ".go") {
			goFiles = append(goFiles, f)
		}
	}

	if len(goFiles) == 0 {
		return nil
	}

	args := append([]string{"-l"}, goFiles...)
	cmd := exec.CommandContext(ctx, "gofmt", args...) //nolint:gosec // Invokes gofmt on tracked *.go file paths.
	cmd.Dir = root

	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("%w: gofmt failed: %w", errPolicy, err)
	}

	if trimmed := strings.TrimSpace(string(out)); trimmed != "" {
		return fmt.Errorf("%w: unformatted Go files:\n%s", errPolicy, trimmed)
	}

	return nil
}

func checkBuild(ctx context.Context, root string) error {
	verBytes, err := os.ReadFile(filepath.Join(root, "VERSION")) //nolint:gosec // Reads fixed VERSION file under repo root.
	if err != nil {
		return fmt.Errorf("%w: read VERSION: %w", errPolicy, err)
	}

	ver := strings.TrimSpace(string(verBytes))
	ldflags := "-s -w -X github.com/jetzed/ipoke/internal/version.Version=" + ver

	outName := "ipoke"
	if runtime.GOOS == "windows" {
		outName = "ipoke.exe"
	}

	outPath := filepath.Join(root, "bin", outName)
	if err := os.MkdirAll(filepath.Dir(outPath), 0o750); err != nil {
		return fmt.Errorf("%w: create bin dir: %w", errPolicy, err)
	}

	cmd := exec.CommandContext(ctx, "go", "build", "-trimpath", "-ldflags", ldflags, "-o", outPath, "./cmd/ipoke") //nolint:gosec // Invokes go build with VERSION-derived ldflags into bin/.
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w: build failed: %w", errPolicy, err)
	}

	return nil
}

func checkCommitMsgFile(path string) error {
	raw, err := os.ReadFile(path) //nolint:gosec // Reads fixed repository catalog path under root.
	if err != nil {
		return fmt.Errorf("%w: read commit message: %w", errPolicy, err)
	}

	return validateCommitMsg(string(raw))
}

func validateCommitMsg(msg string) error {
	var header string
	for rawLine := range strings.SplitSeq(strings.ReplaceAll(msg, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		header = line

		break
	}

	if header == "" {
		return fmt.Errorf("%w: empty commit message", errPolicy)
	}

	if strings.HasPrefix(header, "Merge ") || strings.HasPrefix(header, "Revert ") {
		return nil
	}

	if len(header) > maxCommitHeader {
		return fmt.Errorf("%w: commit header exceeds %d chars (%d)", errPolicy, maxCommitHeader, len(header))
	}

	if strings.HasSuffix(header, ".") {
		return fmt.Errorf("%w: commit header must not end with a period", errPolicy)
	}

	if !reConventional.MatchString(header) {
		return fmt.Errorf("%w: commit header %q does not follow Conventional Commits 1.0.0", errPolicy, header)
	}

	return nil
}

func readRepoFile(root, rel string) ([]byte, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("open root %s: %w", root, err)
	}
	defer func() {
		_ = r.Close()
	}()

	return r.ReadFile(filepath.ToSlash(rel))
}

func listTrackedFiles(ctx context.Context, root string) ([]string, error) {
	cmd := exec.CommandContext(ctx, "git", "ls-files")
	cmd.Dir = root

	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}

	var files []string
	for line := range strings.SplitSeq(string(out), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			files = append(files, trimmed)
		}
	}

	return files, nil
}

func isBinaryExt(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".ico", ".exe", ".zip", ".gz", ".tar":
		return true
	default:
		return false
	}
}
