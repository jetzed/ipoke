// Package config parses and validates typed IPoke runtime configuration.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultPrefixesURL is the raw GitHub URL for the maintained Google Core IPv4 prefix list.
	DefaultPrefixesURL = "https://raw.githubusercontent.com/jetzed/ipoke/main/internal/catalog/google-prefixes.txt"
	// DefaultHTTPTimeout is the default timeout for downloading the prefix list.
	DefaultHTTPTimeout = 10 * time.Second
	// DefaultDiagTimeout is the default timeout for connectivity probe dials.
	DefaultDiagTimeout = 4 * time.Second
	// MaxTimeout bounds configured HTTP and diagnostic timeouts.
	MaxTimeout = 60 * time.Second
)

// Sentinel errors returned when runtime configuration is invalid.
var (
	ErrInvalidURL     = errors.New("invalid prefixes URL")
	ErrInvalidTimeout = errors.New("invalid timeout")
	ErrInvalidBool    = errors.New("invalid boolean value")
)

// Config holds validated runtime settings for IPoke.
type Config struct {
	PrefixesURL  string
	PrefixesFile string
	NoFetch      bool
	HTTPTimeout  time.Duration
	DiagTimeout  time.Duration
}

// LookupFunc matches os.LookupEnv for deterministic testing.
type LookupFunc func(key string) (string, bool)

// Load reads environment variables, applies defaults, and validates all fields.
func Load(lookup LookupFunc) (Config, error) {
	if lookup == nil {
		lookup = os.LookupEnv
	}

	prefixesURL := DefaultPrefixesURL
	if v, ok := lookup("IPOKE_PREFIXES_URL"); ok && strings.TrimSpace(v) != "" {
		prefixesURL = strings.TrimSpace(v)
	}

	prefixesFile := ""
	if v, ok := lookup("IPOKE_PREFIXES_FILE"); ok && strings.TrimSpace(v) != "" {
		prefixesFile = strings.TrimSpace(v)
	}

	noFetch, err := parseOptionalBool(lookup, "IPOKE_NO_FETCH")
	if err != nil {
		return Config{}, err
	}

	httpTimeout, err := parseOptionalDuration(lookup, "IPOKE_HTTP_TIMEOUT", DefaultHTTPTimeout)
	if err != nil {
		return Config{}, err
	}

	diagTimeout, err := parseOptionalDuration(lookup, "IPOKE_DIAG_TIMEOUT", DefaultDiagTimeout)
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		PrefixesURL:  prefixesURL,
		PrefixesFile: prefixesFile,
		NoFetch:      noFetch,
		HTTPTimeout:  httpTimeout,
		DiagTimeout:  diagTimeout,
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// Validate checks URL schemes, hosts, and timeout bounds.
func (c Config) Validate() error {
	if err := validateHTTPSURL("IPOKE_PREFIXES_URL", c.PrefixesURL); err != nil {
		return err
	}

	if err := validateTimeout("IPOKE_HTTP_TIMEOUT", c.HTTPTimeout); err != nil {
		return err
	}

	return validateTimeout("IPOKE_DIAG_TIMEOUT", c.DiagTimeout)
}

func parseOptionalBool(lookup LookupFunc, key string) (bool, error) {
	raw, ok := lookup(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return false, nil
	}

	parsed, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return false, fmt.Errorf("%w: %s=%q", ErrInvalidBool, key, raw)
	}

	return parsed, nil
}

func parseOptionalDuration(lookup LookupFunc, key string, fallback time.Duration) (time.Duration, error) {
	raw, ok := lookup(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback, nil
	}

	parsed, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil {
		return 0, fmt.Errorf("%w: %s=%q: %w", ErrInvalidTimeout, key, raw, err)
	}

	return parsed, nil
}

func validateHTTPSURL(key, raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%w: %s: %w", ErrInvalidURL, key, err)
	}

	if parsed.Scheme != "https" || parsed.Host == "" {
		return fmt.Errorf("%w: %s must be an https URL with a non-empty host", ErrInvalidURL, key)
	}

	return nil
}

func validateTimeout(key string, d time.Duration) error {
	if d <= 0 || d > MaxTimeout {
		return fmt.Errorf("%w: %s must be between 1ns and %s, got %s", ErrInvalidTimeout, key, MaxTimeout, d)
	}

	return nil
}
