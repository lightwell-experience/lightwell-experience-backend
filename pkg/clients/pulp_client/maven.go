package pulp_client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const mavenFlatCursorPagination = "cursor"

// MavenFlatPackage is one stored Maven version from packages/flat/.
type MavenFlatPackage struct {
	GroupID     string
	ArtifactID  string
	Version     string
	LastUpdated time.Time
	Description string
	Licenses    []string
}

// MavenRepositoryMetrics is the distinct package, version, and build counts for a Maven repository.
type MavenRepositoryMetrics struct {
	PackageCount int64
	VersionCount int64
	BuildCount   int64
}

// GetLatestVersionHref reads latest_version_href for a repository.
// An empty string means the repository is unversioned. A missing repository returns nil, nil.
func (p *pulpClient) GetLatestVersionHref(ctx context.Context, repoHref string) (*string, error) {
	if repoHref == "" {
		return nil, fmt.Errorf("repository href is required")
	}
	endpoint, err := p.resolveEndpoint(repoHref, nil)
	if err != nil {
		return nil, err
	}
	status, body, err := p.doGet(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	if status.code == http.StatusNotFound {
		return nil, nil
	}
	if status.code < 200 || status.code >= 300 {
		return nil, fmt.Errorf("pulp %s: %s", status.text, strings.TrimSpace(string(body)))
	}
	var parsed struct {
		LatestVersionHref *string `json:"latest_version_href"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("error decoding repository: %w", err)
	}
	if parsed.LatestVersionHref == nil {
		empty := ""
		return &empty, nil
	}
	return parsed.LatestVersionHref, nil
}

// ListMavenFlatPackages lists one row per stored Maven version.
// The first request sets pagination=cursor. Later pages follow next on the configured Pulp server.
func (p *pulpClient) ListMavenFlatPackages(ctx context.Context, repoHref string) ([]MavenFlatPackage, error) {
	if repoHref == "" {
		return nil, fmt.Errorf("maven repository href is required")
	}
	var all []MavenFlatPackage
	var pageURL string
	seen := map[string]struct{}{}
	for {
		page, err := p.listMavenFlatPackagesPage(ctx, repoHref, pageURL, seen)
		if err != nil {
			return nil, err
		}
		all = append(all, page.results...)
		if page.next == "" || len(page.results) == 0 {
			break
		}
		pageURL, err = resolvePulpPageURL(p.server, page.next)
		if err != nil {
			return nil, err
		}
	}
	if all == nil {
		all = []MavenFlatPackage{}
	}
	return all, nil
}

type mavenFlatPage struct {
	next    string
	results []MavenFlatPackage
}

func (p *pulpClient) listMavenFlatPackagesPage(ctx context.Context, repoHref, pageURL string, seen map[string]struct{}) (mavenFlatPage, error) {
	var body []byte
	var err error
	if pageURL == "" {
		query := url.Values{}
		query.Set("pagination", mavenFlatCursorPagination)
		body, err = p.get(ctx, joinHref(repoHref, "packages/flat/"), query)
	} else {
		if _, dup := seen[pageURL]; dup {
			return mavenFlatPage{}, fmt.Errorf("maven flat packages cursor page repeated")
		}
		seen[pageURL] = struct{}{}
		body, err = p.getEndpoint(ctx, pageURL)
	}
	if err != nil {
		return mavenFlatPage{}, err
	}
	return decodeMavenFlatPackagePage(body)
}

type mavenFlatPackagePageJSON struct {
	Next    *string                `json:"next"`
	Results []mavenFlatPackageJSON `json:"results"`
}

type mavenFlatPackageJSON struct {
	GroupID     string    `json:"group_id"`
	ArtifactID  string    `json:"artifact_id"`
	Version     string    `json:"version"`
	LastUpdated time.Time `json:"last_updated"`
	Description string    `json:"description"`
	Licenses    []struct {
		Name string `json:"name"`
	} `json:"licenses"`
}

func decodeMavenFlatPackagePage(body []byte) (mavenFlatPage, error) {
	var raw mavenFlatPackagePageJSON
	if err := json.Unmarshal(body, &raw); err != nil {
		return mavenFlatPage{}, fmt.Errorf("error decoding maven flat packages: %w", err)
	}
	page := mavenFlatPage{results: make([]MavenFlatPackage, 0, len(raw.Results))}
	if raw.Next != nil {
		page.next = *raw.Next
	}
	for _, row := range raw.Results {
		licenses := make([]string, 0, len(row.Licenses))
		for _, lic := range row.Licenses {
			if name := strings.TrimSpace(lic.Name); name != "" {
				licenses = append(licenses, name)
			}
		}
		page.results = append(page.results, MavenFlatPackage{
			GroupID:     row.GroupID,
			ArtifactID:  row.ArtifactID,
			Version:     row.Version,
			LastUpdated: row.LastUpdated,
			Description: row.Description,
			Licenses:    licenses,
		})
	}
	return page, nil
}

// resolvePulpPageURL keeps the page path and query from next, and requests the configured Pulp server.
func resolvePulpPageURL(server, next string) (string, error) {
	nextURL, err := url.Parse(next)
	if err != nil || next == "" || (nextURL.Path == "" && nextURL.RawQuery == "" && nextURL.Host == "") {
		return "", fmt.Errorf("invalid maven flat packages page url %q", next)
	}
	base, err := url.Parse(strings.TrimRight(server, "/"))
	if err != nil || base.Scheme == "" || base.Host == "" {
		return "", fmt.Errorf("invalid pulp server url %q", server)
	}
	if nextURL.Host == "" {
		return base.ResolveReference(nextURL).String(), nil
	}
	rewritten := &url.URL{
		Scheme:   base.Scheme,
		Host:     base.Host,
		Path:     nextURL.Path,
		RawQuery: nextURL.RawQuery,
	}
	return rewritten.String(), nil
}

// GetMavenRepositoryMetrics reads distinct Maven package, version, and build counts.
// The fetch does not need a repository version href, so it works for an unversioned repository.
func (p *pulpClient) GetMavenRepositoryMetrics(ctx context.Context, repoHref string) (MavenRepositoryMetrics, error) {
	if repoHref == "" {
		return MavenRepositoryMetrics{}, fmt.Errorf("maven repository href is required")
	}
	body, err := p.get(ctx, joinHref(repoHref, "metrics/"), nil)
	if err != nil {
		return MavenRepositoryMetrics{}, err
	}
	var parsed struct {
		PackageCount int64 `json:"package_count"`
		VersionCount int64 `json:"version_count"`
		BuildCount   int64 `json:"build_count"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return MavenRepositoryMetrics{}, fmt.Errorf("error decoding maven repository metrics: %w", err)
	}
	return MavenRepositoryMetrics{
		PackageCount: parsed.PackageCount,
		VersionCount: parsed.VersionCount,
		BuildCount:   parsed.BuildCount,
	}, nil
}

// GetMavenNewestPackageLastUpdated returns the newest package membership time in a Maven repository.
// It reads packages/ ordered by -last_updated with a single row. The boolean is false when the
// repository has no packages.
func (p *pulpClient) GetMavenNewestPackageLastUpdated(ctx context.Context, repoHref string) (time.Time, bool, error) {
	if repoHref == "" {
		return time.Time{}, false, fmt.Errorf("maven repository href is required")
	}
	query := url.Values{}
	query.Set("ordering", "-last_updated")
	query.Set("limit", "1")
	query.Set("offset", "0")
	body, err := p.get(ctx, joinHref(repoHref, "packages/"), query)
	if err != nil {
		return time.Time{}, false, err
	}
	var parsed struct {
		Results []struct {
			LastUpdated *time.Time `json:"last_updated"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return time.Time{}, false, fmt.Errorf("error decoding newest maven package: %w", err)
	}
	if len(parsed.Results) == 0 || parsed.Results[0].LastUpdated == nil {
		return time.Time{}, false, nil
	}
	return *parsed.Results[0].LastUpdated, true, nil
}
