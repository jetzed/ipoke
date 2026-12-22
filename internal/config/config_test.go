package config_test

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/jetzed/ipoke/internal/config"
)

func mapLookup(values map[string]string) config.LookupFunc {
	return func(key string) (string, bool) {
		val, ok := values[key]

		return val, ok
	}
}

func TestLoadDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := config.Load(mapLookup(map[string]string{}))
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if cfg.PrefixesURL != config.DefaultPrefixesURL {
		t.Errorf("PrefixesURL = %q, want %q", cfg.PrefixesURL, config.DefaultPrefixesURL)
	}

	if cfg.PrefixesFile != "" {
		t.Errorf("PrefixesFile = %q, want empty", cfg.PrefixesFile)
	}

	if cfg.HTTPTimeout != config.DefaultHTTPTimeout {
		t.Errorf("HTTPTimeout = %s, want %s", cfg.HTTPTimeout, config.DefaultHTTPTimeout)
	}

	if cfg.DiagTimeout != config.DefaultDiagTimeout {
		t.Errorf("DiagTimeout = %s, want %s", cfg.DiagTimeout, config.DefaultDiagTimeout)
	}

	if cfg.NoFetch {
		t.Error("NoFetch = true, want false")
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Parallel()

	customPrefixes := filepath.Join(t.TempDir(), "custom.txt")
	env := map[string]string{
		"IPOKE_PREFIXES_URL":  "https://example.com/google-prefixes.txt",
		"IPOKE_PREFIXES_FILE": customPrefixes,
		"IPOKE_NO_FETCH":      "true",
		"IPOKE_HTTP_TIMEOUT":  "15s",
		"IPOKE_DIAG_TIMEOUT":  "3s",
	}

	cfg, err := config.Load(mapLookup(env))
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if cfg.PrefixesURL != env["IPOKE_PREFIXES_URL"] || cfg.PrefixesFile != customPrefixes {
		t.Errorf("unexpected URL/file: %+v", cfg)
	}

	if !cfg.NoFetch {
		t.Error("NoFetch = false, want true")
	}

	if cfg.HTTPTimeout != 15*time.Second || cfg.DiagTimeout != 3*time.Second {
		t.Errorf("timeouts = (%s, %s), want (15s, 3s)", cfg.HTTPTimeout, cfg.DiagTimeout)
	}
}

func TestLoadValidationErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		env     map[string]string
		wantErr error
	}{
		{
			name:    "rejects http prefixes url",
			env:     map[string]string{"IPOKE_PREFIXES_URL": "http://example.com/google-prefixes.txt"},
			wantErr: config.ErrInvalidURL,
		},
		{
			name:    "rejects empty host prefixes url",
			env:     map[string]string{"IPOKE_PREFIXES_URL": "https:///google-prefixes.txt"},
			wantErr: config.ErrInvalidURL,
		},
		{
			name:    "rejects invalid bool",
			env:     map[string]string{"IPOKE_NO_FETCH": "maybe"},
			wantErr: config.ErrInvalidBool,
		},
		{
			name:    "rejects zero timeout",
			env:     map[string]string{"IPOKE_HTTP_TIMEOUT": "0s"},
			wantErr: config.ErrInvalidTimeout,
		},
		{
			name:    "rejects excessive timeout",
			env:     map[string]string{"IPOKE_DIAG_TIMEOUT": "61s"},
			wantErr: config.ErrInvalidTimeout,
		},
		{
			name:    "rejects malformed duration",
			env:     map[string]string{"IPOKE_HTTP_TIMEOUT": "fast"},
			wantErr: config.ErrInvalidTimeout,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := config.Load(mapLookup(tc.env))
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Load() error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}
