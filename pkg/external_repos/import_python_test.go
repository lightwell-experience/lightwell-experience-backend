package external_repos

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/pulp_client"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testPythonRepoHref = "/api/pulp/lightwell/api/v3/repositories/python/python/0190/"
	testPythonBase     = testPythonRepoHref + "versions/3/"
	testPythonTarget   = testPythonRepoHref + "versions/5/"
)

func TestFetchPythonPackagesReducesDistributions(t *testing.T) {
	email := "Jane Doe <jane@example.com>"
	wheelSize := int64(20)
	sdistSize := int64(12)
	stub := &pythonContentStub{current: []pulp_client.PythonPackageContent{
		{
			Name: "zope_interface", Version: "6.0", PackageType: "bdist_wheel",
			PulpCreated: day(3), Summary: "from wheel",
			Filename: "zope_interface-6.0-py3-none-any.whl", PythonVersion: "py3", SHA256: "wheel", Size: &wheelSize,
		},
		{
			Name: "Zope.Interface", Version: "6.0", PackageType: "sdist",
			PulpCreated: day(1), Summary: "from sdist", Description: "long text",
			License: "ZPL", AuthorEmail: email, ProjectURL: "https://example.com/zope",
			Filename: "Zope.Interface-6.0.tar.gz", PythonVersion: "source", SHA256: "sdist", Size: &sdistSize,
		},
		{
			Name: "requests", Version: "2.0", PackageType: "bdist_wheel",
			PulpCreated: day(2), Summary: "old wheel", Filename: "requests-2.0-py2-none-any.whl",
		},
		{
			Name: "requests", Version: "2.0", PackageType: "bdist_wheel",
			PulpCreated: day(4), Summary: "new wheel", License: "Apache-2.0", LicenseExpression: "MIT",
			Author: "Kenneth", AuthorEmail: "Other <o@example.com>",
			Filename: "requests-2.0-py3-none-any.whl", PythonVersion: "py3", SHA256: "new",
		},
	}}

	got, err := fetchPythonPackages(context.Background(), stub.client(), testPythonTarget)
	require.NoError(t, err)
	require.Len(t, stub.calls, 1)
	assert.Equal(t, testPythonTarget, stub.calls[0].RepositoryVersion)
	assert.Equal(t, pythonPackageDetailFields, stub.calls[0].Fields)

	require.Len(t, got, 2)
	assert.Equal(t, "requests", got[0].Name)
	assert.Equal(t, "zope-interface", got[1].Name)
	assert.Empty(t, got[1].Group)

	req := got[0].Versions[0]
	assert.Equal(t, "new wheel", req.Summary)
	assert.Equal(t, "MIT", req.License)
	assert.Equal(t, "Kenneth", req.Author)
	assert.Equal(t, "2026-01-04T00:00:00Z", req.PublishedAt)
	assert.Equal(t, "pkg:pypi/requests@2.0", req.Purl)
	assert.Equal(t, "2.0", req.UpstreamVersion)
	assert.Empty(t, req.Release)
	require.Len(t, req.Files, 2)
	assert.Empty(t, req.Files[0].RelativePath)
	assert.Empty(t, req.Files[1].RelativePath)

	zope := got[1].Versions[0]
	assert.Equal(t, "6.0", zope.Version)
	assert.Equal(t, "pkg:pypi/zope-interface@6.0", zope.Purl)
	assert.Equal(t, "2026-01-03T00:00:00Z", zope.PublishedAt)
	assert.Equal(t, "from sdist", zope.Summary)
	assert.Equal(t, "long text", zope.Description)
	assert.Equal(t, "ZPL", zope.License)
	assert.Equal(t, "Jane Doe", zope.Author)
	assert.Equal(t, email, zope.AuthorEmail)
	assert.Equal(t, "https://example.com/zope", zope.ProjectURL)
	require.Len(t, zope.Files, 2)
	assert.Equal(t, "Zope.Interface-6.0.tar.gz", zope.Files[0].Filename)
	assert.Equal(t, "sdist", zope.Files[0].PackageType)
	assert.Equal(t, "source", zope.Files[0].PythonVersion)
	assert.Equal(t, "sdist", zope.Files[0].SHA256)
	require.NotNil(t, zope.Files[0].Size)
	assert.Equal(t, int64(12), *zope.Files[0].Size)
	assert.Empty(t, zope.Files[0].RelativePath)
	assert.Equal(t, "zope_interface-6.0-py3-none-any.whl", zope.Files[1].Filename)
	assert.Nil(t, got[0].Versions[0].Files[0].Size)
}

func TestFetchPythonPackageChanges(t *testing.T) {
	stub := &pythonContentStub{
		added: []pulp_client.PythonPackageContent{
			pyFile("requests", "2.1", "bdist_wheel", day(5), "requests-2.1-py3-none-any.whl"),
			pyFile("Django", "5.0", "bdist_wheel", day(5), "Django-5.0-py3-none-any.whl"),
		},
		removed: []pulp_client.PythonPackageContent{
			pyFile("requests", "2.0", "sdist", time.Time{}, "requests-2.0.tar.gz"),
			pyFile("requests", "2.0", "bdist_wheel", time.Time{}, "requests-2.0-py3-none-any.whl"),
			pyFile("django", "4.2", "sdist", time.Time{}, "Django-4.2.tar.gz"),
		},
		current: []pulp_client.PythonPackageContent{
			pyFile("django", "4.1", "sdist", day(1), "Django-4.1.tar.gz"),
			pyFile("django", "4.2", "bdist_wheel", day(2), "Django-4.2-py3-none-any.whl"),
			pyFile("django", "5.0", "sdist", day(3), "Django-5.0.tar.gz"),
			pyFile("django", "5.0", "bdist_wheel", day(5), "Django-5.0-py3-none-any.whl"),
			pyFile("requests", "2.1", "bdist_wheel", day(5), "requests-2.1-py3-none-any.whl"),
			pyFile("unrelated", "1.0", "sdist", day(1), "unrelated-1.0.tar.gz"),
		},
	}
	stub.added[1].Summary = "5.0 wheel"

	upserts, removals, removedFiles, err := fetchPythonPackageChanges(context.Background(), stub.client(), testPythonBase, testPythonTarget)
	require.NoError(t, err)
	require.Len(t, stub.calls, 3)
	assert.Equal(t, []string{testPythonBase, testPythonTarget}, stub.calls[0].AddedBetween)
	assert.Equal(t, pythonPackageDetailFields, stub.calls[0].Fields)
	assert.Equal(t, []string{testPythonBase, testPythonTarget}, stub.calls[1].RemovedBetween)
	assert.Equal(t, pythonPackageRemovalFields, stub.calls[1].Fields)
	assert.Equal(t, testPythonTarget, stub.calls[2].RepositoryVersion)
	assert.Equal(t, []string{"django", "requests"}, stub.calls[2].NameIn)
	assert.Equal(t, pythonPackageKeyFields, stub.calls[2].Fields)

	require.Len(t, upserts, 2)
	assert.Equal(t, "django", upserts[0].Name)
	assert.Equal(t, []string{"5.0"}, versionsOf(upserts[0]))
	assert.Equal(t, "5.0 wheel", upserts[0].Versions[0].Summary)
	assert.Equal(t, "2026-01-05T00:00:00Z", upserts[0].Versions[0].PublishedAt)
	assert.Equal(t, "requests", upserts[1].Name)
	assert.Equal(t, []string{"2.1"}, versionsOf(upserts[1]))
	assert.Equal(t, []VersionKey{{Name: "requests", Version: "2.0"}}, removals)
	assert.Equal(t, []FileKey{
		{Name: "django", Version: "4.2", Filename: "Django-4.2.tar.gz"},
		{Name: "requests", Version: "2.0", Filename: "requests-2.0-py3-none-any.whl"},
		{Name: "requests", Version: "2.0", Filename: "requests-2.0.tar.gz"},
	}, removedFiles)
}

func TestFetchPythonPackageChangesNoChanges(t *testing.T) {
	stub := &pythonContentStub{}
	upserts, removals, removedFiles, err := fetchPythonPackageChanges(context.Background(), stub.client(), testPythonBase, testPythonTarget)
	require.NoError(t, err)
	assert.Empty(t, upserts)
	assert.Empty(t, removals)
	assert.Empty(t, removedFiles)
	assert.Len(t, stub.calls, 2)
}

func TestFetchPythonPackageChangesReplacedFile(t *testing.T) {
	stub := &pythonContentStub{
		added:   []pulp_client.PythonPackageContent{pyFile("requests", "2.0", "bdist_wheel", day(5), "requests-2.0-py3-none-any.whl")},
		removed: []pulp_client.PythonPackageContent{pyFile("requests", "2.0", "bdist_wheel", time.Time{}, "requests-2.0-py2-none-any.whl")},
	}
	upserts, removals, removedFiles, err := fetchPythonPackageChanges(context.Background(), stub.client(), testPythonBase, testPythonTarget)
	require.NoError(t, err)
	assert.Len(t, stub.calls, 2)
	require.Len(t, upserts, 1)
	assert.Equal(t, []string{"2.0"}, versionsOf(upserts[0]))
	assert.Empty(t, removals)
	assert.Equal(t, []FileKey{{Name: "requests", Version: "2.0", Filename: "requests-2.0-py2-none-any.whl"}}, removedFiles)
}

func TestFetchPythonPackageChangesBatchesNames(t *testing.T) {
	stub := &pythonContentStub{}
	for i := 0; i < pythonNameInBatchSize+1; i++ {
		stub.removed = append(stub.removed, pyFile(fmt.Sprintf("pkg-%03d", i), "1.0", "sdist", time.Time{}, ""))
	}
	upserts, removals, _, err := fetchPythonPackageChanges(context.Background(), stub.client(), testPythonBase, testPythonTarget)
	require.NoError(t, err)
	require.Len(t, stub.calls, 4)
	assert.Len(t, stub.calls[2].NameIn, pythonNameInBatchSize)
	assert.Len(t, stub.calls[3].NameIn, 1)
	assert.Empty(t, upserts)
	assert.Len(t, removals, pythonNameInBatchSize+1)
}

func TestIncrementalBaseVersion(t *testing.T) {
	base, ok := incrementalBaseVersion(testPythonRepoHref, testPythonBase, false)
	assert.True(t, ok)
	assert.Equal(t, testPythonBase, base)

	_, ok = incrementalBaseVersion(testPythonRepoHref, testPythonBase, true)
	assert.False(t, ok)
	_, ok = incrementalBaseVersion(testPythonRepoHref, "", false)
	assert.False(t, ok)
	_, ok = incrementalBaseVersion(testPythonRepoHref, "/api/pulp/lightwell/api/v3/repositories/python/python/other/versions/3/", false)
	assert.False(t, ok)
}

func TestPythonAuthor(t *testing.T) {
	assert.Equal(t, "Kenneth", pythonAuthor("Kenneth", "Other <o@example.com>"))
	assert.Equal(t, "Jane", pythonAuthor("", "Jane <jane@example.com>"))
	assert.Equal(t, "", pythonAuthor("", "jane@example.com"))
	assert.Equal(t, "", pythonAuthor("", "not an address"))
	assert.Equal(t, "", pythonAuthor("", ""))
}

func TestImportRepoPython(t *testing.T) {
	changes := func() *pythonContentStub {
		return &pythonContentStub{
			added:   []pulp_client.PythonPackageContent{pyFile("requests", "2.1", "sdist", day(5), "requests-2.1.tar.gz")},
			removed: []pulp_client.PythonPackageContent{pyFile("requests", "2.0", "sdist", time.Time{}, "requests-2.0.tar.gz")},
			current: []pulp_client.PythonPackageContent{
				pyFile("requests", "1.0", "sdist", day(1), "requests-1.0.tar.gz"),
				pyFile("requests", "2.1", "sdist", day(5), "requests-2.1.tar.gz"),
			},
		}
	}
	tests := []struct {
		name      string
		stub      *pythonContentStub
		last      string
		force     bool
		wantFull  bool
		wantReads int
		wantCall  string
	}{
		{name: "imported before applies changes", stub: changes(), last: testPythonBase, wantReads: 3, wantCall: "changes"},
		{name: "first import reads the repository", stub: changes(), last: "", wantFull: true, wantReads: 1, wantCall: "sync"},
		{name: "forced import reads the repository", stub: changes(), last: testPythonBase, force: true, wantFull: true, wantReads: 1, wantCall: "sync"},
		{
			name: "failed diff reads the repository",
			stub: func() *pythonContentStub {
				item := changes()
				item.addedErr = fmt.Errorf("base version was deleted")
				return item
			}(),
			last: testPythonBase, wantFull: true, wantReads: 2, wantCall: "sync",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := sampleMavenRepo()
			repo.Name = "python/validated"
			repo.Ecosystem = config.EcosystemPython
			repo.RepositoryHref = testPythonRepoHref
			repo.LastImportRepositoryVersion = tt.last
			repo.PackageCount, repo.BuildCount, repo.VersionCount = 1, 2, 2
			pulp := &stubPulp{latest: strPtr(testPythonTarget), python: tt.stub.list}
			store := &recordingStore{packageCount: 1, buildCount: 2, versionCount: 2}

			require.NoError(t, importRepo(context.Background(), store, singleClient(pulp), repo, tt.force, ""))
			assert.Equal(t, tt.wantReads, len(tt.stub.calls))
			assert.Equal(t, testPythonTarget, store.token)
			require.NotEmpty(t, store.calls)
			assert.Equal(t, tt.wantCall, store.calls[0])
			if tt.wantFull {
				require.Len(t, store.python, 1)
				assert.Equal(t, []string{"1.0", "2.1"}, versionsOf(store.python[0]))
				assert.Empty(t, store.changes)
			} else {
				require.Len(t, store.changes, 1)
				assert.Equal(t, []string{"2.1"}, versionsOf(store.changes[0]))
				assert.Equal(t, []VersionKey{{Name: "requests", Version: "2.0"}}, store.removals)
				assert.Equal(t, []FileKey{{Name: "requests", Version: "2.0", Filename: "requests-2.0.tar.gz"}}, store.removedFiles)
				require.Len(t, store.changes[0].Versions[0].Files, 1)
				assert.Empty(t, store.changes[0].Versions[0].Files[0].RelativePath)
			}
		})
	}
}

func TestNormalizePythonNameAndPURL(t *testing.T) {
	assert.Equal(t, "zope-interface", normalizePythonName("Zope.Interface"))
	assert.Equal(t, "zope-interface", normalizePythonName("zope_interface"))
	assert.Equal(t, "pkg:pypi/zope-interface@6.0", pythonPURL("zope-interface", "6.0"))
	upstream, release := splitVersion("1.2.3.rhlw-00001")
	assert.Equal(t, "1.2.3", upstream)
	assert.Equal(t, "rhlw-00001", release)
	upstream, release = splitVersion("1.0+rhlw.2")
	assert.Equal(t, "1.0", upstream)
	assert.Equal(t, "rhlw.2", release)
}

type pythonContentStub struct {
	calls    []pulp_client.PythonPackageContentFilters
	added    []pulp_client.PythonPackageContent
	removed  []pulp_client.PythonPackageContent
	current  []pulp_client.PythonPackageContent
	addedErr error
}

func (s *pythonContentStub) client() pulp_client.PackageClient {
	return &stubPulp{python: s.list}
}

func (s *pythonContentStub) list(filters pulp_client.PythonPackageContentFilters, each func([]pulp_client.PythonPackageContent) error) error {
	s.calls = append(s.calls, filters)
	var rows []pulp_client.PythonPackageContent
	switch {
	case len(filters.AddedBetween) > 0:
		if s.addedErr != nil {
			return s.addedErr
		}
		rows = s.added
	case len(filters.RemovedBetween) > 0:
		rows = s.removed
	default:
		rows = s.current
	}
	if len(rows) == 0 {
		return nil
	}
	return each(rows)
}

func pyFile(name, version, packageType string, created time.Time, filename string) pulp_client.PythonPackageContent {
	return pulp_client.PythonPackageContent{
		Name: name, Version: version, PackageType: packageType, PulpCreated: created, Filename: filename,
	}
}

func versionsOf(pkg PackageInput) []string {
	out := make([]string, 0, len(pkg.Versions))
	for _, version := range pkg.Versions {
		out = append(out, version.Version)
	}
	return out
}

func day(n int) time.Time {
	return time.Date(2026, 1, n, 0, 0, 0, 0, time.UTC)
}

func strPtr(value string) *string {
	return &value
}
