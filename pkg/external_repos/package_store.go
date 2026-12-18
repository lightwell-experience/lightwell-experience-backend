package external_repos

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/db/store"
)

const packageWriteBatch = 400

type txBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// PackageWriter stores Maven and Python packages with sqlc.
type PackageWriter struct {
	db      txBeginner
	queries *store.Queries
}

// NewPackageWriter builds the writer used by import-lightwell-packages.
func NewPackageWriter(pool *pgxpool.Pool, queries *store.Queries) *PackageWriter {
	return &PackageWriter{db: pool, queries: queries}
}

func (w *PackageWriter) ListRepositoriesToImport(ctx context.Context, orgIDs, ecosystems []string, name string) ([]RepositoryToImport, error) {
	if w.queries == nil {
		return nil, fmt.Errorf("package store is not initialized")
	}
	rows, err := w.queries.ListRepositoriesToImport(ctx, store.ListRepositoriesToImportParams{
		OrgIds:         nonNilStrings(orgIDs),
		Ecosystems:     nonNilStrings(ecosystems),
		RepositoryName: name,
	})
	if err != nil {
		return nil, err
	}
	out := make([]RepositoryToImport, 0, len(rows))
	for _, row := range rows {
		out = append(out, RepositoryToImport{
			UUID:                        row.Uuid,
			Name:                        row.Name,
			Ecosystem:                   row.Ecosystem,
			RepositoryHref:              row.RepositoryHref,
			Domain:                      row.Domain,
			OrgID:                       row.OrgID,
			LastImportRepositoryVersion: row.LastImportRepositoryVersion,
			PackageImportForcedAt:       row.PackageImportForcedAt,
			PackageCount:                row.PackageCount,
			BuildCount:                  row.BuildCount,
			VersionCount:                row.VersionCount,
		})
	}
	return out, nil
}

func (w *PackageWriter) SyncMavenPackages(ctx context.Context, repository uuid.UUID, pkgs []PackageInput) error {
	return w.replacePackages(ctx, repository, pkgs, config.EcosystemMaven)
}

func (w *PackageWriter) SyncPythonPackages(ctx context.Context, repository uuid.UUID, pkgs []PackageInput) error {
	return w.replacePackages(ctx, repository, pkgs, config.EcosystemPython)
}

func (w *PackageWriter) ApplyPythonPackageChanges(ctx context.Context, repository uuid.UUID, upserts []PackageInput, removals []VersionKey, removedFiles []FileKey) error {
	if len(upserts) == 0 && len(removals) == 0 && len(removedFiles) == 0 {
		return nil
	}
	return w.inTx(ctx, func(q *store.Queries) error {
		if err := deletePythonVersionsByKey(ctx, q, repository, removals); err != nil {
			return err
		}
		if err := deletePythonFilesByKey(ctx, q, repository, removedFiles); err != nil {
			return err
		}
		merged := mergePackages(upserts)
		packageIDs, err := upsertPackageRows(ctx, q, repository, merged)
		if err != nil {
			return err
		}
		_, versionIDs, err := upsertVersionRows(ctx, q, repository, merged, packageIDs, true, true)
		if err != nil {
			return err
		}
		if err := insertPythonFiles(ctx, q, merged, packageIDs, versionIDs); err != nil {
			return err
		}
		return deleteEmptyPackages(ctx, q, repository, removals)
	})
}

func (w *PackageWriter) CountStoredContent(ctx context.Context, repository uuid.UUID) (int32, int32, int32, error) {
	if w.queries == nil {
		return 0, 0, 0, fmt.Errorf("package store is not initialized")
	}
	packageCount, err := w.queries.CountStoredPackages(ctx, repository)
	if err != nil {
		return 0, 0, 0, err
	}
	buildCount, err := w.queries.CountStoredBuilds(ctx, repository)
	if err != nil {
		return 0, 0, 0, err
	}
	versionCount, err := w.queries.CountStoredVersions(ctx, repository)
	if err != nil {
		return 0, 0, 0, err
	}
	return packageCount, buildCount, versionCount, nil
}

func (w *PackageWriter) UpdateRepositoryCounts(ctx context.Context, repository uuid.UUID, packageCount, buildCount, versionCount int32) error {
	if w.queries == nil {
		return fmt.Errorf("package store is not initialized")
	}
	return w.queries.UpdateRepositoryCounts(ctx, store.UpdateRepositoryCountsParams{
		PackageCountValue: packageCount,
		VersionCountValue: versionCount,
		BuildCountValue:   buildCount,
		RepoUuid:          repository,
	})
}

func (w *PackageWriter) UpdateLastImportRepositoryVersion(ctx context.Context, repository uuid.UUID, version, forceRequest string) error {
	if w.queries == nil {
		return fmt.Errorf("package store is not initialized")
	}
	return w.queries.UpdateLastImportRepositoryVersion(ctx, store.UpdateLastImportRepositoryVersionParams{
		VersionToken: version,
		ForceRequest: forceRequest,
		RepoUuid:     repository,
	})
}

func (w *PackageWriter) replacePackages(ctx context.Context, repository uuid.UUID, pkgs []PackageInput, ecosystem string) error {
	merged := mergePackages(pkgs)
	return w.inTx(ctx, func(q *store.Queries) error {
		packageIDs, err := upsertPackageRows(ctx, q, repository, merged)
		if err != nil {
			return err
		}
		mavenKeep := []uuid.UUID{}
		pythonKeep := []uuid.UUID{}
		var versionIDs map[string]uuid.UUID
		switch ecosystem {
		case config.EcosystemMaven:
			mavenKeep, _, err = upsertVersionRows(ctx, q, repository, merged, packageIDs, false, false)
		case config.EcosystemPython:
			pythonKeep, versionIDs, err = upsertVersionRows(ctx, q, repository, merged, packageIDs, true, false)
		default:
			return fmt.Errorf("unsupported ecosystem %q", ecosystem)
		}
		if err != nil {
			return err
		}
		if err := q.DeleteMavenPackageVersionsExcept(ctx, store.DeleteMavenPackageVersionsExceptParams{
			RepoUuid:  repository,
			KeepUuids: uuidsOrEmpty(mavenKeep),
		}); err != nil {
			return err
		}
		if err := q.DeletePythonPackageVersionsExcept(ctx, store.DeletePythonPackageVersionsExceptParams{
			RepoUuid:  repository,
			KeepUuids: uuidsOrEmpty(pythonKeep),
		}); err != nil {
			return err
		}
		if ecosystem == config.EcosystemPython {
			if err := replacePythonFiles(ctx, q, merged, packageIDs, versionIDs); err != nil {
				return err
			}
		}
		keepPackages := make([]uuid.UUID, 0, len(packageIDs))
		for _, id := range packageIDs {
			keepPackages = append(keepPackages, id)
		}
		return q.DeletePackagesExcept(ctx, store.DeletePackagesExceptParams{
			RepoUuid:  repository,
			KeepUuids: uuidsOrEmpty(keepPackages),
		})
	})
}

func (w *PackageWriter) inTx(ctx context.Context, fn func(*store.Queries) error) error {
	if w.db == nil || w.queries == nil {
		return fmt.Errorf("package store is not initialized")
	}
	tx, err := w.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(w.queries.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func upsertPackageRows(ctx context.Context, q *store.Queries, repository uuid.UUID, pkgs []PackageInput) (map[string]uuid.UUID, error) {
	ids := map[string]uuid.UUID{}
	err := chunk(len(pkgs), packageWriteBatch, func(start, end int) error {
		batch := pkgs[start:end]
		groups := make([]string, len(batch))
		names := make([]string, len(batch))
		for i, pkg := range batch {
			groups[i] = pkg.Group
			names[i] = pkg.Name
		}
		rows, err := q.UpsertPackages(ctx, store.UpsertPackagesParams{
			RepoUuid:      repository,
			PackageGroups: groups,
			Names:         names,
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			ids[packageMapKey(row.PackageGroup, row.Name)] = row.Uuid
		}
		return nil
	})
	return ids, err
}

type flatVersion struct {
	packageID uuid.UUID
	in        VersionInput
}

func upsertVersionRows(ctx context.Context, q *store.Queries, repository uuid.UUID, pkgs []PackageInput, packageIDs map[string]uuid.UUID, python, keepMetadata bool) ([]uuid.UUID, map[string]uuid.UUID, error) {
	flat, err := flattenVersions(pkgs, packageIDs)
	if err != nil {
		return nil, nil, err
	}
	keep := make([]uuid.UUID, 0, len(flat))
	versionIDs := map[string]uuid.UUID{}
	err = chunk(len(flat), packageWriteBatch, func(start, end int) error {
		rows, err := insertVersionBatch(ctx, q, repository, flat[start:end], python, keepMetadata)
		if err != nil {
			return err
		}
		for _, row := range rows {
			keep = append(keep, row.id)
			versionIDs[versionMapKey(row.packageID, row.version)] = row.id
		}
		return nil
	})
	return keep, versionIDs, err
}

type storedVersionRow struct {
	id        uuid.UUID
	packageID uuid.UUID
	version   string
}

func insertVersionBatch(ctx context.Context, q *store.Queries, repository uuid.UUID, batch []flatVersion, python, keepMetadata bool) ([]storedVersionRow, error) {
	cols := versionColumns(repository, batch)
	if python && keepMetadata {
		rows, err := q.UpsertPythonPackageVersionsKeepMetadata(ctx, store.UpsertPythonPackageVersionsKeepMetadataParams(cols))
		if err != nil {
			return nil, err
		}
		out := make([]storedVersionRow, 0, len(rows))
		for _, row := range rows {
			out = append(out, storedVersionRow{id: row.Uuid, packageID: row.PackageUuid, version: row.Version})
		}
		return out, nil
	}
	if python {
		rows, err := q.UpsertPythonPackageVersions(ctx, store.UpsertPythonPackageVersionsParams(cols))
		if err != nil {
			return nil, err
		}
		out := make([]storedVersionRow, 0, len(rows))
		for _, row := range rows {
			out = append(out, storedVersionRow{id: row.Uuid, packageID: row.PackageUuid, version: row.Version})
		}
		return out, nil
	}
	rows, err := q.UpsertMavenPackageVersions(ctx, store.UpsertMavenPackageVersionsParams(cols))
	if err != nil {
		return nil, err
	}
	out := make([]storedVersionRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, storedVersionRow{id: row.Uuid, packageID: row.PackageUuid, version: row.Version})
	}
	return out, nil
}

type versionColumnSet struct {
	RepoUuid         uuid.UUID
	PackageUuids     []uuid.UUID
	Versions         []string
	Releases         []string
	PublishedAts     []string
	Purls            []string
	UpstreamVersions []string
	ProjectUrls      []string
	Licenses         []string
	Summaries        []string
	Descriptions     []string
	Authors          []string
	AuthorEmails     []string
}

func versionColumns(repository uuid.UUID, batch []flatVersion) versionColumnSet {
	cols := versionColumnSet{
		RepoUuid:         repository,
		PackageUuids:     make([]uuid.UUID, len(batch)),
		Versions:         make([]string, len(batch)),
		Releases:         make([]string, len(batch)),
		PublishedAts:     make([]string, len(batch)),
		Purls:            make([]string, len(batch)),
		UpstreamVersions: make([]string, len(batch)),
		ProjectUrls:      make([]string, len(batch)),
		Licenses:         make([]string, len(batch)),
		Summaries:        make([]string, len(batch)),
		Descriptions:     make([]string, len(batch)),
		Authors:          make([]string, len(batch)),
		AuthorEmails:     make([]string, len(batch)),
	}
	for i, row := range batch {
		cols.PackageUuids[i] = row.packageID
		cols.Versions[i] = row.in.Version
		cols.Releases[i] = row.in.Release
		cols.PublishedAts[i] = row.in.PublishedAt
		cols.Purls[i] = row.in.Purl
		cols.UpstreamVersions[i] = row.in.UpstreamVersion
		cols.ProjectUrls[i] = row.in.ProjectURL
		cols.Licenses[i] = row.in.License
		cols.Summaries[i] = row.in.Summary
		cols.Descriptions[i] = row.in.Description
		cols.Authors[i] = row.in.Author
		cols.AuthorEmails[i] = row.in.AuthorEmail
	}
	return cols
}

func flattenVersions(pkgs []PackageInput, packageIDs map[string]uuid.UUID) ([]flatVersion, error) {
	flat := make([]flatVersion, 0)
	for _, pkg := range pkgs {
		packageID, ok := packageIDs[packageMapKey(pkg.Group, pkg.Name)]
		if !ok {
			return nil, fmt.Errorf("package %s:%s was not stored", pkg.Group, pkg.Name)
		}
		for _, version := range pkg.Versions {
			flat = append(flat, flatVersion{packageID: packageID, in: version})
		}
	}
	return flat, nil
}

func replacePythonFiles(ctx context.Context, q *store.Queries, pkgs []PackageInput, packageIDs map[string]uuid.UUID, versionIDs map[string]uuid.UUID) error {
	ids := make([]uuid.UUID, 0, len(versionIDs))
	for _, id := range versionIDs {
		ids = append(ids, id)
	}
	if len(ids) > 0 {
		if err := q.DeletePythonPackageFilesForVersions(ctx, ids); err != nil {
			return err
		}
	}
	return insertPythonFiles(ctx, q, pkgs, packageIDs, versionIDs)
}

type flatFile struct {
	versionID uuid.UUID
	file      FileInput
}

func insertPythonFiles(ctx context.Context, q *store.Queries, pkgs []PackageInput, packageIDs map[string]uuid.UUID, versionIDs map[string]uuid.UUID) error {
	files := make([]flatFile, 0)
	for _, pkg := range pkgs {
		packageID, ok := packageIDs[packageMapKey(pkg.Group, pkg.Name)]
		if !ok {
			return fmt.Errorf("package %s:%s was not stored", pkg.Group, pkg.Name)
		}
		for _, version := range pkg.Versions {
			versionID, ok := versionIDs[versionMapKey(packageID, version.Version)]
			if !ok {
				return fmt.Errorf("version %s was not stored", version.Version)
			}
			for _, file := range dedupeFiles(version.Files) {
				files = append(files, flatFile{versionID: versionID, file: file})
			}
		}
	}
	return chunk(len(files), packageWriteBatch, func(start, end int) error {
		batch := files[start:end]
		arg := store.UpsertPythonPackageFilesParams{
			VersionUuids:   make([]uuid.UUID, len(batch)),
			Filenames:      make([]string, len(batch)),
			Packagetypes:   make([]string, len(batch)),
			PythonVersions: make([]string, len(batch)),
			Sha256s:        make([]string, len(batch)),
			Sizes:          make([]int64, len(batch)),
			HasSizes:       make([]bool, len(batch)),
			RelativePaths:  make([]string, len(batch)),
		}
		for i, row := range batch {
			arg.VersionUuids[i] = row.versionID
			arg.Filenames[i] = row.file.Filename
			arg.Packagetypes[i] = row.file.PackageType
			arg.PythonVersions[i] = row.file.PythonVersion
			arg.Sha256s[i] = row.file.SHA256
			arg.RelativePaths[i] = row.file.RelativePath
			if row.file.Size != nil {
				arg.HasSizes[i] = true
				arg.Sizes[i] = *row.file.Size
			}
		}
		return q.UpsertPythonPackageFiles(ctx, arg)
	})
}

func deletePythonVersionsByKey(ctx context.Context, q *store.Queries, repository uuid.UUID, keys []VersionKey) error {
	return chunk(len(keys), packageWriteBatch, func(start, end int) error {
		batch := keys[start:end]
		groups := make([]string, len(batch))
		names := make([]string, len(batch))
		versions := make([]string, len(batch))
		for i, key := range batch {
			groups[i] = key.Group
			names[i] = key.Name
			versions[i] = key.Version
		}
		return q.DeletePythonPackageVersionsByKey(ctx, store.DeletePythonPackageVersionsByKeyParams{
			RepoUuid:      repository,
			PackageGroups: groups,
			Names:         names,
			Versions:      versions,
		})
	})
}

func deletePythonFilesByKey(ctx context.Context, q *store.Queries, repository uuid.UUID, keys []FileKey) error {
	return chunk(len(keys), packageWriteBatch, func(start, end int) error {
		batch := keys[start:end]
		groups := make([]string, len(batch))
		names := make([]string, len(batch))
		versions := make([]string, len(batch))
		filenames := make([]string, len(batch))
		for i, key := range batch {
			groups[i] = key.Group
			names[i] = key.Name
			versions[i] = key.Version
			filenames[i] = key.Filename
		}
		return q.DeletePythonPackageFilesByKey(ctx, store.DeletePythonPackageFilesByKeyParams{
			RepoUuid:      repository,
			PackageGroups: groups,
			Names:         names,
			Versions:      versions,
			Filenames:     filenames,
		})
	})
}

func deleteEmptyPackages(ctx context.Context, q *store.Queries, repository uuid.UUID, keys []VersionKey) error {
	groups, names := uniquePackageKeys(keys)
	if len(groups) == 0 {
		return nil
	}
	return chunk(len(groups), packageWriteBatch, func(start, end int) error {
		return q.DeleteEmptyPackages(ctx, store.DeleteEmptyPackagesParams{
			RepoUuid:      repository,
			PackageGroups: groups[start:end],
			Names:         names[start:end],
		})
	})
}

func mergePackages(pkgs []PackageInput) []PackageInput {
	type key struct{ group, name string }
	order := make([]key, 0, len(pkgs))
	grouped := make(map[key][]VersionInput, len(pkgs))
	for _, pkg := range pkgs {
		item := key{group: pkg.Group, name: pkg.Name}
		if _, ok := grouped[item]; !ok {
			order = append(order, item)
		}
		grouped[item] = append(grouped[item], pkg.Versions...)
	}
	out := make([]PackageInput, 0, len(order))
	for _, item := range order {
		out = append(out, PackageInput{
			Group:    item.group,
			Name:     item.name,
			Versions: dedupeVersions(grouped[item]),
		})
	}
	return out
}

func dedupeVersions(versions []VersionInput) []VersionInput {
	index := make(map[string]int, len(versions))
	out := make([]VersionInput, 0, len(versions))
	for _, version := range versions {
		if i, ok := index[version.Version]; ok {
			out[i] = version
			continue
		}
		index[version.Version] = len(out)
		out = append(out, version)
	}
	return out
}

func dedupeFiles(files []FileInput) []FileInput {
	index := make(map[string]int, len(files))
	out := make([]FileInput, 0, len(files))
	for _, file := range files {
		if file.Filename == "" {
			continue
		}
		if i, ok := index[file.Filename]; ok {
			out[i] = file
			continue
		}
		index[file.Filename] = len(out)
		out = append(out, file)
	}
	return out
}

func uniquePackageKeys(keys []VersionKey) ([]string, []string) {
	seen := map[string]struct{}{}
	groups := make([]string, 0)
	names := make([]string, 0)
	for _, key := range keys {
		id := packageMapKey(key.Group, key.Name)
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		groups = append(groups, key.Group)
		names = append(names, key.Name)
	}
	return groups, names
}

func packageMapKey(group, name string) string {
	return group + "\x00" + name
}

func versionMapKey(packageID uuid.UUID, version string) string {
	return packageID.String() + "\x00" + version
}

func uuidsOrEmpty(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func chunk(n, size int, fn func(start, end int) error) error {
	if n == 0 {
		return nil
	}
	if size <= 0 {
		size = n
	}
	for start := 0; start < n; start += size {
		end := min(start+size, n)
		if err := fn(start, end); err != nil {
			return err
		}
	}
	return nil
}
