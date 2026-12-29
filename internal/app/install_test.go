package app_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jetzed/ipoke/internal/app"
	"github.com/jetzed/ipoke/internal/platform"
	"github.com/jetzed/ipoke/internal/runner"
)

type fakeRunner struct {
	stdout string
	err    error
}

func (f *fakeRunner) Run(_ context.Context, _ string, _ ...string) (runner.Result, error) {
	return runner.Result{Stdout: f.stdout}, f.err
}

func (f *fakeRunner) RunWithStdin(_ context.Context, _, _ string, _ ...string) (runner.Result, error) {
	return runner.Result{Stdout: f.stdout}, f.err
}

func (f *fakeRunner) LookPath(file string) (string, error) {
	return file, nil
}

func TestUninstallRequiresDecisionWhenActive(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	backend := &fakeBackend{
		name:   "stub",
		status: platform.Status{Platform: "stub", Active: true, Persistent: true},
	}

	env := func(k string) (string, bool) {
		if k == "LOCALAPPDATA" || k == "HOME" {
			return tmp, true
		}

		return "", false
	}

	var stdout, stderr bytes.Buffer
	err := app.Run(context.Background(), []string{"uninstall"}, app.Deps{
		Stdout:    &stdout,
		Stderr:    &stderr,
		IsTTY:     false,
		Getenv:    env,
		Backend:   backend,
		CmdRunner: &fakeRunner{stdout: "UNCHANGED"},
	})
	if !errors.Is(err, app.ErrRuleDecisionRequired) {
		t.Fatalf("expected ErrRuleDecisionRequired, got %v", err)
	}

	if backend.disabl {
		t.Fatal("must not disable rules without explicit decision")
	}
}

func TestUninstallWithKeepAndRemoveFlags(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		flag        string
		wantDisable bool
	}{
		{name: "keep-rules", flag: "--keep-rules", wantDisable: false},
		{name: "remove-rules", flag: "--remove-rules", wantDisable: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tmp := t.TempDir()
			env := func(k string) (string, bool) {
				if k == "LOCALAPPDATA" || k == "HOME" {
					return tmp, true
				}

				return "", false
			}

			var dst string
			if runtime.GOOS == "windows" {
				dst = filepath.Join(tmp, "Programs", "ipoke", "ipoke.exe")
			} else {
				dst = filepath.Join(tmp, ".local", "bin", "ipoke")
			}

			if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
				t.Fatalf("mkdir: %v", err)
			}

			if err := os.WriteFile(dst, []byte("bin"), 0o755); err != nil {
				t.Fatalf("write dummy bin: %v", err)
			}

			backend := &fakeBackend{
				name:   "stub",
				status: platform.Status{Platform: "stub", Active: true, Persistent: true},
			}

			var stdout, stderr bytes.Buffer
			err := app.Run(context.Background(), []string{"uninstall", tc.flag}, app.Deps{
				Stdout:    &stdout,
				Stderr:    &stderr,
				IsTTY:     false,
				Getenv:    env,
				Backend:   backend,
				CmdRunner: &fakeRunner{stdout: "CHANGED"},
			})
			if err != nil {
				t.Fatalf("uninstall failed: %v", err)
			}

			if backend.disabl != tc.wantDisable {
				t.Fatalf("disabled=%v want %v", backend.disabl, tc.wantDisable)
			}

			if _, statErr := os.Stat(dst); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("expected binary to be removed, stat err=%v", statErr)
			}
		})
	}
}

func TestInstallCopiesBinaryAndUpdatesPATH(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	src := filepath.Join(tmp, "src-ipoke")
	if err := os.WriteFile(src, []byte("binary-data"), 0o755); err != nil {
		t.Fatalf("write src: %v", err)
	}

	env := func(k string) (string, bool) {
		if k == "LOCALAPPDATA" || k == "HOME" {
			return tmp, true
		}

		return "", false
	}

	var stdout, stderr bytes.Buffer
	err := app.Run(context.Background(), []string{"install"}, app.Deps{
		Stdout:    &stdout,
		Stderr:    &stderr,
		IsTTY:     false,
		Getenv:    env,
		Backend:   &fakeBackend{name: "stub"},
		CmdRunner: &fakeRunner{stdout: "CHANGED"},
		ExePath:   func() (string, error) { return src, nil },
	})
	if err != nil {
		t.Fatalf("install failed: %v", err)
	}

	if !strings.Contains(stdout.String(), "Installed") {
		t.Fatalf("expected install confirmation, got %q", stdout.String())
	}
}
