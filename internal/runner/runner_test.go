package runner_test

import (
	"context"
	"testing"

	"github.com/jetzed/ipoke/internal/runner"
)

func TestExecRunnerLookPathAndRun(t *testing.T) {
	t.Parallel()

	r := runner.ExecRunner{}
	path, err := r.LookPath("go")
	if err != nil || path == "" {
		t.Fatalf("LookPath(go) = (%q, %v), want valid path", path, err)
	}

	res, err := r.Run(context.Background(), path, "version")
	if err != nil {
		t.Fatalf("Run(go version) error: %v", err)
	}

	if res.Stdout == "" {
		t.Error("expected non-empty stdout from go version")
	}
}
