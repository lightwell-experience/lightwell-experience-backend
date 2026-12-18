package external_repos

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/pulp_client"
	"github.com/rs/zerolog/log"
)

// loadMavenCentralMetadata is replaced in tests so the import does not call Maven Central.
var loadMavenCentralMetadata = loadMavenCentral

type mavenCentralLookup struct {
	ctx   context.Context
	load  func(context.Context, string, string, string) (mavenCentralMetadata, error)
	cache map[string]*VersionInput
}

func newMavenCentralLookup(ctx context.Context, load func(context.Context, string, string, string) (mavenCentralMetadata, error)) *mavenCentralLookup {
	if load == nil {
		load = loadMavenCentralMetadata
	}
	return &mavenCentralLookup{ctx: ctx, load: load, cache: map[string]*VersionInput{}}
}

// details loads text for one group, artifact, and upstream version.
// A missing POM falls back to the flat row. Any other Central error writes empty text.
// The result is cached for the upstream version, so rebuilds share one fetch.
// There is no maven_packages cache. Request handlers do not call Maven Central.
func (l *mavenCentralLookup) details(group, artifact, upstream string, row pulp_client.MavenFlatPackage) *VersionInput {
	key := group + "\x00" + artifact + "\x00" + upstream
	if got, ok := l.cache[key]; ok {
		return got
	}
	var details *VersionInput
	meta, err := l.load(l.ctx, group, artifact, upstream)
	switch {
	case err == nil:
		details = &VersionInput{
			ProjectURL:  meta.ProjectURL,
			License:     meta.License,
			Summary:     meta.Summary,
			Description: meta.Description,
			Author:      meta.Author,
			AuthorEmail: meta.AuthorEmail,
		}
	case isMavenCentralNotFound(err):
		details = &VersionInput{
			Summary:     row.Description,
			Description: row.Description,
			License:     strings.Join(row.Licenses, ", "),
		}
	default:
		log.Warn().Err(err).Str("group_id", group).Str("artifact_id", artifact).Str("upstream_version", upstream).Msg("failed to fetch maven central metadata")
		details = &VersionInput{}
	}
	l.cache[key] = details
	return details
}

func mapMavenFlatPackages(rows []pulp_client.MavenFlatPackage, lookup *mavenCentralLookup) []PackageInput {
	type packageKey struct {
		group    string
		artifact string
	}
	order := make([]packageKey, 0)
	grouped := make(map[packageKey][]pulp_client.MavenFlatPackage)
	for _, row := range rows {
		key := packageKey{group: row.GroupID, artifact: row.ArtifactID}
		if _, ok := grouped[key]; !ok {
			order = append(order, key)
		}
		grouped[key] = append(grouped[key], row)
	}
	out := make([]PackageInput, 0, len(order))
	for _, key := range order {
		groupRows := grouped[key]
		versions := make([]VersionInput, 0, len(groupRows))
		for _, row := range groupRows {
			upstream, release := splitVersion(row.Version)
			details := lookup.details(row.GroupID, row.ArtifactID, upstream, row)
			versions = append(versions, VersionInput{
				Version:         row.Version,
				Release:         release,
				PublishedAt:     row.LastUpdated.UTC().Format(time.RFC3339),
				Purl:            mavenPURL(row.GroupID, row.ArtifactID, row.Version),
				UpstreamVersion: upstream,
				ProjectURL:      details.ProjectURL,
				License:         details.License,
				Summary:         details.Summary,
				Description:     details.Description,
				Author:          details.Author,
				AuthorEmail:     details.AuthorEmail,
			})
		}
		out = append(out, PackageInput{Name: key.artifact, Group: key.group, Versions: versions})
	}
	return out
}

func unversionedMavenStateToken(ctx context.Context, pulpClient pulp_client.PackageClient, repoHref string) (string, error) {
	metrics, err := pulpClient.GetMavenRepositoryMetrics(ctx, repoHref)
	if err != nil {
		return "", err
	}
	newest, ok, err := pulpClient.GetMavenNewestPackageLastUpdated(ctx, repoHref)
	if err != nil {
		return "", err
	}
	updated := ""
	if ok {
		updated = newest.UTC().Format(time.RFC3339Nano)
	}
	return fmt.Sprintf("unversioned|%d|%s", metrics.BuildCount, updated), nil
}
