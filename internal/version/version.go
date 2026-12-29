// Package version exposes build-time version metadata for IPoke.
package version

import "fmt"

// Version metadata values are overridden at build time via -ldflags.
var (
	// Version is the semantic version of IPoke (without a leading "v").
	Version = "0.5.3"
	// Commit is the Git commit hash used for this build.
	Commit = "dev"
	// Date is the UTC build timestamp in RFC 3339 format.
	Date = "unknown"
)

// String returns a human-readable version line for CLI output.
func String() string {
	return fmt.Sprintf("ipoke %s (commit %s, built %s)", Version, Commit, Date)
}
