package external_repos

import (
	"context"
	"net/mail"
	"sort"
	"strings"
	"time"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/pulp_client"
)

// pythonNameInBatchSize bounds the names in one name__in query so the URL stays short.
const pythonNameInBatchSize = 100

// pythonPackageKeyFields is all a removal or existence check needs.
var pythonPackageKeyFields = []string{"name", "version"}

// pythonPackageRemovalFields adds filename so a removed distribution can be deleted
// from package_files. The version check still uses only name and version.
var pythonPackageRemovalFields = []string{"name", "version", "filename"}

// pythonPackageDetailFields is what the mirror stores, plus what picks the representative file
// and what package_files records. Pulp does not return a relative path.
var pythonPackageDetailFields = []string{
	"name", "version", "packagetype", "pulp_created",
	"summary", "description", "author", "author_email",
	"license", "license_expression", "project_url",
	"filename", "python_version", "sha256", "size",
}

type pythonVersionKey struct {
	name    string
	version string
}

func pythonContentKey(row pulp_client.PythonPackageContent) pythonVersionKey {
	return pythonVersionKey{name: normalizePythonName(row.Name), version: row.Version}
}

// pythonVersionReducer folds distribution files into one row per package version.
// Metadata comes from one representative file: the sdist if there is one, else the newest file.
// PublishedAt is the newest pulp_created of any file in the version.
// Every distribution file is kept for package_files.
type pythonVersionReducer struct {
	best   map[pythonVersionKey]pulp_client.PythonPackageContent
	newest map[pythonVersionKey]time.Time
	files  map[pythonVersionKey]map[string]FileInput
}

func newPythonVersionReducer() *pythonVersionReducer {
	return &pythonVersionReducer{
		best:   map[pythonVersionKey]pulp_client.PythonPackageContent{},
		newest: map[pythonVersionKey]time.Time{},
		files:  map[pythonVersionKey]map[string]FileInput{},
	}
}

func (r *pythonVersionReducer) add(rows []pulp_client.PythonPackageContent) error {
	for _, row := range rows {
		key := pythonContentKey(row)
		if row.PulpCreated.After(r.newest[key]) {
			r.newest[key] = row.PulpCreated
		}
		current, ok := r.best[key]
		if !ok || preferPythonDistribution(row, current) {
			r.best[key] = row
		}
		if row.Filename == "" {
			continue
		}
		if r.files[key] == nil {
			r.files[key] = map[string]FileInput{}
		}
		r.files[key][row.Filename] = FileInput{
			Filename:      row.Filename,
			PackageType:   row.PackageType,
			PythonVersion: row.PythonVersion,
			SHA256:        row.SHA256,
			Size:          row.Size,
		}
	}
	return nil
}

func preferPythonDistribution(candidate, current pulp_client.PythonPackageContent) bool {
	candidateSdist := candidate.PackageType == "sdist"
	currentSdist := current.PackageType == "sdist"
	if candidateSdist != currentSdist {
		return candidateSdist
	}
	return candidate.PulpCreated.After(current.PulpCreated)
}

func (r *pythonVersionReducer) has(key pythonVersionKey) bool {
	_, ok := r.best[key]
	return ok
}

func (r *pythonVersionReducer) packages() []PackageInput {
	byName := make(map[string][]pythonVersionKey)
	for key := range r.best {
		byName[key.name] = append(byName[key.name], key)
	}
	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}
	sort.Strings(names)

	out := make([]PackageInput, 0, len(names))
	for _, name := range names {
		keys := byName[name]
		sort.Slice(keys, func(i, j int) bool { return keys[i].version < keys[j].version })
		versions := make([]VersionInput, 0, len(keys))
		for _, key := range keys {
			versions = append(versions, pythonVersionInput(key, r.best[key], r.newest[key], r.files[key]))
		}
		out = append(out, PackageInput{Name: name, Group: "", Versions: versions})
	}
	return out
}

func pythonVersionInput(key pythonVersionKey, row pulp_client.PythonPackageContent, published time.Time, files map[string]FileInput) VersionInput {
	license := row.LicenseExpression
	if license == "" {
		license = row.License
	}
	names := make([]string, 0, len(files))
	for filename := range files {
		names = append(names, filename)
	}
	sort.Strings(names)
	stored := make([]FileInput, 0, len(names))
	for _, filename := range names {
		stored = append(stored, files[filename])
	}
	return VersionInput{
		Version:         key.version,
		Release:         releaseOf(key.version),
		PublishedAt:     published.UTC().Format(time.RFC3339),
		Purl:            pythonPURL(key.name, key.version),
		UpstreamVersion: upstreamOf(key.version),
		ProjectURL:      row.ProjectURL,
		License:         license,
		Summary:         row.Summary,
		Description:     row.Description,
		Author:          pythonAuthor(row.Author, row.AuthorEmail),
		AuthorEmail:     row.AuthorEmail,
		Files:           stored,
	}
}

func upstreamOf(version string) string {
	upstream, _ := splitVersion(version)
	return upstream
}

func releaseOf(version string) string {
	_, release := splitVersion(version)
	return release
}

// pythonAuthor returns author, or the display name from author_email when author is empty.
func pythonAuthor(author, authorEmail string) string {
	if strings.TrimSpace(author) != "" {
		return author
	}
	authorEmail = strings.TrimSpace(authorEmail)
	if authorEmail == "" {
		return author
	}
	addr, err := mail.ParseAddress(authorEmail)
	if err != nil || addr.Name == "" {
		return author
	}
	return addr.Name
}

func fetchPythonPackages(ctx context.Context, pulpClient pulp_client.PackageClient, versionHref string) ([]PackageInput, error) {
	reducer := newPythonVersionReducer()
	err := pulpClient.ListPythonPackageContent(ctx, pulp_client.PythonPackageContentFilters{
		RepositoryVersion: versionHref,
		Fields:            pythonPackageDetailFields,
	}, reducer.add)
	if err != nil {
		return nil, err
	}
	return reducer.packages(), nil
}

// fetchPythonPackageChanges reads what changed between two versions of a repository.
// Added files are written. A version that lost every file is removed. A version that
// still has files keeps its stored metadata, and the removed distribution filenames
// are returned so package_files can drop them.
func fetchPythonPackageChanges(ctx context.Context, pulpClient pulp_client.PackageClient, baseVersion, targetVersion string) ([]PackageInput, []VersionKey, []FileKey, error) {
	between := []string{baseVersion, targetVersion}

	added := newPythonVersionReducer()
	if err := pulpClient.ListPythonPackageContent(ctx, pulp_client.PythonPackageContentFilters{
		AddedBetween: between,
		Fields:       pythonPackageDetailFields,
	}, added.add); err != nil {
		return nil, nil, nil, err
	}

	lostFiles := map[pythonVersionKey]struct{}{}
	var removedFiles []FileKey
	if err := pulpClient.ListPythonPackageContent(ctx, pulp_client.PythonPackageContentFilters{
		RemovedBetween: between,
		Fields:         pythonPackageRemovalFields,
	}, func(rows []pulp_client.PythonPackageContent) error {
		for _, row := range rows {
			key := pythonContentKey(row)
			if !added.has(key) {
				lostFiles[key] = struct{}{}
			}
			if row.Filename != "" {
				removedFiles = append(removedFiles, FileKey{
					Group:    "",
					Name:     key.name,
					Version:  key.version,
					Filename: row.Filename,
				})
			}
		}
		return nil
	}); err != nil {
		return nil, nil, nil, err
	}

	removals, err := pythonVersionsWithoutFiles(ctx, pulpClient, targetVersion, lostFiles)
	if err != nil {
		return nil, nil, nil, err
	}
	sort.Slice(removedFiles, func(i, j int) bool {
		if removedFiles[i].Name != removedFiles[j].Name {
			return removedFiles[i].Name < removedFiles[j].Name
		}
		if removedFiles[i].Version != removedFiles[j].Version {
			return removedFiles[i].Version < removedFiles[j].Version
		}
		return removedFiles[i].Filename < removedFiles[j].Filename
	})
	return added.packages(), removals, removedFiles, nil
}

func pythonVersionsWithoutFiles(ctx context.Context, pulpClient pulp_client.PackageClient, versionHref string, candidates map[pythonVersionKey]struct{}) ([]VersionKey, error) {
	if len(candidates) == 0 {
		return nil, nil
	}
	nameSet := map[string]struct{}{}
	for key := range candidates {
		nameSet[key.name] = struct{}{}
	}
	names := make([]string, 0, len(nameSet))
	for name := range nameSet {
		names = append(names, name)
	}
	sort.Strings(names)

	remaining := map[pythonVersionKey]struct{}{}
	for start := 0; start < len(names); start += pythonNameInBatchSize {
		batch := names[start:min(start+pythonNameInBatchSize, len(names))]
		if err := pulpClient.ListPythonPackageContent(ctx, pulp_client.PythonPackageContentFilters{
			RepositoryVersion: versionHref,
			NameIn:            batch,
			Fields:            pythonPackageKeyFields,
		}, func(rows []pulp_client.PythonPackageContent) error {
			for _, row := range rows {
				key := pythonContentKey(row)
				if _, ok := candidates[key]; ok {
					remaining[key] = struct{}{}
				}
			}
			return nil
		}); err != nil {
			return nil, err
		}
	}

	removals := make([]VersionKey, 0)
	for key := range candidates {
		if _, ok := remaining[key]; ok {
			continue
		}
		removals = append(removals, VersionKey{Group: "", Name: key.name, Version: key.version})
	}
	sort.Slice(removals, func(i, j int) bool {
		if removals[i].Name != removals[j].Name {
			return removals[i].Name < removals[j].Name
		}
		return removals[i].Version < removals[j].Version
	})
	return removals, nil
}
