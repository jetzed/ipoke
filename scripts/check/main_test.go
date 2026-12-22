package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateCommitMsg(t *testing.T) {
	t.Parallel()

	valid := []string{
		"feat(cli): add interactive menu",
		"fix(darwin): remove marked anchor block on disable",
		"chore(prefixes): update Google Core IPv4 prefixes (v0.1.1)",
		"feat!: require https catalog URLs",
		"Merge pull request #12 from jetzed/feat-x",
	}
	for _, msg := range valid {
		if err := validateCommitMsg(msg); err != nil {
			t.Errorf("validateCommitMsg(%q) unexpected error: %v", msg, err)
		}
	}

	invalid := []string{
		"",
		"updated stuff",
		"feat: ends with period.",
		"unknown(scope): bad type",
		"feat: " + strings.Repeat("a", 80),
	}
	for _, msg := range invalid {
		if err := validateCommitMsg(msg); err == nil {
			t.Errorf("validateCommitMsg(%q) expected error, got nil", msg)
		}
	}
}

func TestValidateFilesRejectsBOMAndCRLF(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	bomFile := filepath.Join(dir, "bom.txt")
	if err := os.WriteFile(bomFile, []byte{0xEF, 0xBB, 0xBF, 'o', 'k', '\n'}, 0o644); err != nil {
		t.Fatal(err)
	}

	crlfFile := filepath.Join(dir, "crlf.txt")
	if err := os.WriteFile(crlfFile, []byte("hello\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	errs := validateFiles(dir, []string{"bom.txt", "crlf.txt"})
	if len(errs) != 2 {
		t.Fatalf("expected 2 errors, got %v", errs)
	}
}

func TestCheckWorkflowFilePinsRejectsFloatingTags(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.yml")
	if err := os.WriteFile(bad, []byte("steps:\n  - uses: actions/checkout@v7\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if errs := checkWorkflowFilePins(bad, "bad.yml"); len(errs) != 1 {
		t.Errorf("expected 1 pin error, got %v", errs)
	}

	good := filepath.Join(dir, "good.yml")
	content := "steps:\n  - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n  - uses: ./.github/workflows/reusable.yml\n"
	if err := os.WriteFile(good, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	if errs := checkWorkflowFilePins(good, "good.yml"); len(errs) != 0 {
		t.Errorf("expected 0 errors for pinned workflow, got %v", errs)
	}
}

func TestCheckMarkdownLinksDetectsBrokenRelativeLink(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ok.md"), []byte("# OK\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	doc := "[good](ok.md) [ext](https://example.com) [anchor](#sec) [bad](missing.md)\n"
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}

	errs := checkMarkdownLinks(dir, []string{"README.md", "ok.md"})
	if len(errs) != 1 || !strings.Contains(errs[0], "missing.md") {
		t.Fatalf("expected 1 broken link error for missing.md, got %v", errs)
	}
}
