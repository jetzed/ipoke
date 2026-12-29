package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"slices"

	"github.com/jetzed/ipoke/internal/catalog"
)

const (
	defaultGoogURL  = "https://www.gstatic.com/ipranges/goog.json"
	defaultCloudURL = "https://www.gstatic.com/ipranges/cloud.json"
	maxUpstreamSize = 10 * 1024 * 1024
)

var (
	errUpstreamHTTP    = errors.New("unexpected upstream HTTP status")
	errUpstreamTooBig  = errors.New("upstream catalog exceeded maximum size")
	errUpstreamInvalid = errors.New("invalid upstream IPv4 prefix")
)

type rawCatalog struct {
	Prefixes []rawPrefix `json:"prefixes"`
}

type rawPrefix struct {
	IPv4Prefix string `json:"ipv4Prefix"`
}

func fetchGoogleCorePrefixes(ctx context.Context, client *http.Client, googURL, cloudURL string) ([]netip.Prefix, error) {
	googRaw, err := fetchUpstreamURL(ctx, client, googURL)
	if err != nil {
		return nil, fmt.Errorf("fetch goog catalog: %w", err)
	}

	cloudRaw, err := fetchUpstreamURL(ctx, client, cloudURL)
	if err != nil {
		return nil, fmt.Errorf("fetch cloud catalog: %w", err)
	}

	return subtractCloud(googRaw, cloudRaw)
}

func subtractCloud(googData, cloudData []byte) ([]netip.Prefix, error) {
	googPrefixes, err := parseCatalogJSON(googData)
	if err != nil {
		return nil, fmt.Errorf("parse google catalog: %w", err)
	}

	cloudPrefixes, err := parseCatalogJSON(cloudData)
	if err != nil {
		return nil, fmt.Errorf("parse cloud catalog: %w", err)
	}

	clean := make([]netip.Prefix, 0, len(googPrefixes))
	for _, g := range googPrefixes {
		if coversGoogleDNS(g) {
			continue
		}

		if slices.ContainsFunc(cloudPrefixes, g.Overlaps) {
			continue
		}

		clean = append(clean, g)
	}

	clean = catalog.SortAndDedupe(clean)
	if len(clean) == 0 {
		return nil, catalog.ErrEmptyCatalog
	}

	return clean, nil
}

func coversGoogleDNS(p netip.Prefix) bool {
	dnsPrimary := netip.AddrFrom4([4]byte{8, 8, 8, 8})
	dnsSecondary := netip.AddrFrom4([4]byte{8, 8, 4, 4})

	return p.Contains(dnsPrimary) || p.Contains(dnsSecondary)
}

func fetchUpstreamURL(ctx context.Context, client *http.Client, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	req.Header.Set("User-Agent", "ipoke-updater/1.0")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("execute request: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: %d for %s", errUpstreamHTTP, resp.StatusCode, rawURL)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxUpstreamSize+1))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if len(body) > maxUpstreamSize {
		return nil, fmt.Errorf("%w: %s", errUpstreamTooBig, rawURL)
	}

	return body, nil
}

func parseCatalogJSON(data []byte) ([]netip.Prefix, error) {
	var parsed rawCatalog
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("decode json: %w", err)
	}

	prefixes := make([]netip.Prefix, 0, len(parsed.Prefixes))
	for _, entry := range parsed.Prefixes {
		if entry.IPv4Prefix == "" {
			continue
		}

		p, err := netip.ParsePrefix(entry.IPv4Prefix)
		if err != nil || !p.Addr().Is4() {
			return nil, fmt.Errorf("%w: %q", errUpstreamInvalid, entry.IPv4Prefix)
		}

		prefixes = append(prefixes, p.Masked())
	}

	return prefixes, nil
}
