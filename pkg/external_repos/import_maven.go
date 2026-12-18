package external_repos

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/pulp_client"
)

// mapMavenFlatPackages copies Pulp flat-package text onto the version rows.
// Description and license come from packages/flat/. Project URL and author stay
// empty: the flat payload does not return them.
func mapMavenFlatPackages(rows []pulp_client.MavenFlatPackage) []PackageInput {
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
			description := row.Description
			versions = append(versions, VersionInput{
				Version:         row.Version,
				Release:         release,
				PublishedAt:     row.LastUpdated.UTC().Format(time.RFC3339),
				Purl:            mavenPURL(row.GroupID, row.ArtifactID, row.Version),
				UpstreamVersion: upstream,
				License:         strings.Join(row.Licenses, ", "),
				Summary:         description,
				Description:     description,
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
