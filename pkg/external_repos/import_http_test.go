package external_repos

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/pulp_client"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestImportRepoMavenOverHTTP(t *testing.T) {
	repoHref := "/api/pulp/lightwell-demo/api/v3/repositories/maven/maven/abc/"
	versionHref := repoHref + "versions/5/"
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		require.True(t, ok)
		assert.Equal(t, "admin", user)
		assert.Equal(t, "password", pass)
		paths = append(paths, r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case repoHref:
			_, _ = w.Write([]byte(`{"latest_version_href":"` + versionHref + `"}`))
		case repoHref + "packages/flat/":
			assert.Equal(t, "cursor", r.URL.Query().Get("pagination"))
			assert.Empty(t, r.URL.Query().Get("repository_version"))
			_, _ = w.Write([]byte(`{"next":null,"results":[{"group_id":"org.apache","artifact_id":"commons","version":"1.2.3.rhlw-00001","last_updated":"2020-02-01T00:00:00Z","description":"from pulp","licenses":[{"name":"Apache-2.0"}]}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	var centralCalls int
	previous := loadMavenCentralMetadata
	loadMavenCentralMetadata = func(context.Context, string, string, string) (mavenCentralMetadata, error) {
		centralCalls++
		return mavenCentralMetadata{
			ProjectURL: "https://example.com/commons", License: "Apache-2.0",
			Summary: "commons summary", Description: "commons summary", Author: "Apache",
		}, nil
	}
	t.Cleanup(func() { loadMavenCentralMetadata = previous })

	repo := sampleMavenRepo()
	repo.Domain = "lightwell-demo"
	repo.RepositoryHref = repoHref
	repo.PackageCount, repo.BuildCount, repo.VersionCount = 0, 0, 0
	store := &recordingStore{packageCount: 1, buildCount: 1, versionCount: 1}
	clients := &domainClients{newClient: func(domain string) (pulp_client.PackageClient, error) {
		assert.Equal(t, "lightwell-demo", domain)
		return pulp_client.New(domain, server.URL, "admin", "password", server.Client()), nil
	}}

	require.NoError(t, importRepo(context.Background(), store, clients, repo, false, ""))
	assert.Equal(t, 1, centralCalls)
	require.Len(t, store.maven, 1)
	version := store.maven[0].Versions[0]
	assert.Equal(t, "1.2.3.rhlw-00001", version.Version)
	assert.Equal(t, "rhlw-00001", version.Release)
	assert.Equal(t, "1.2.3", version.UpstreamVersion)
	assert.Equal(t, "pkg:maven/org.apache/commons@1.2.3.rhlw-00001", version.Purl)
	assert.Equal(t, "commons summary", version.Summary)
	assert.Equal(t, "Apache", version.Author)
	assert.Empty(t, version.AuthorEmail)
	assert.Equal(t, versionHref, store.token)
	assert.Equal(t, []string{"sync", "count", "counts", "version"}, store.calls)
	assert.Contains(t, paths[1], "/packages/flat/")
}

func TestImportRepoUnversionedMavenOverHTTP(t *testing.T) {
	repoHref := "/api/pulp/lightwell/api/v3/repositories/maven/maven/unversioned/"
	updated := time.Date(2026, 12, 1, 21, 0, 36, 334486000, time.UTC)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case repoHref:
			_, _ = w.Write([]byte(`{"latest_version_href":""}`))
		case repoHref + "metrics/":
			_, _ = w.Write([]byte(`{"package_count":1,"version_count":1,"build_count":7}`))
		case repoHref + "packages/":
			assert.Equal(t, "-last_updated", r.URL.Query().Get("ordering"))
			_, _ = w.Write([]byte(`{"results":[{"last_updated":"` + updated.Format(time.RFC3339Nano) + `"}]}`))
		case repoHref + "packages/flat/":
			assert.Equal(t, "cursor", r.URL.Query().Get("pagination"))
			assert.NotContains(t, r.URL.Path, "/versions/")
			_, _ = w.Write([]byte(`{"next":null,"results":[{"group_id":"org.test","artifact_id":"lib","version":"1.0","last_updated":"2026-12-01T21:00:36.334486Z"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	repo := sampleMavenRepo()
	repo.RepositoryHref = repoHref
	store := &recordingStore{packageCount: 1, buildCount: 1, versionCount: 1}
	clients := &domainClients{newClient: func(domain string) (pulp_client.PackageClient, error) {
		return pulp_client.New(domain, server.URL, "admin", "password", server.Client()), nil
	}}
	require.NoError(t, importRepo(context.Background(), store, clients, repo, false, ""))
	assert.Equal(t, "unversioned|7|"+updated.UTC().Format(time.RFC3339Nano), store.token)
	require.Len(t, store.maven, 1)
	assert.Equal(t, "lib", store.maven[0].Name)
}

func TestImportRepoPythonOverHTTP(t *testing.T) {
	repoHref := "/api/pulp/stored-domain/api/v3/repositories/python/python/0190/"
	versionHref := repoHref + "versions/5/"
	var contentPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case repoHref:
			_, _ = w.Write([]byte(`{"latest_version_href":"` + versionHref + `"}`))
		default:
			contentPath = r.URL.Path
			assert.Equal(t, versionHref, r.URL.Query().Get("repository_version"))
			_, _ = w.Write([]byte(`{"count":1,"next":null,"results":[{
				"name":"Zope.Interface","version":"6.0","packagetype":"sdist",
				"pulp_created":"2026-01-03T00:00:00Z","summary":"from sdist",
				"author_email":"Jane Doe <jane@example.com>","license":"ZPL",
				"filename":"Zope.Interface-6.0.tar.gz","python_version":"source",
				"sha256":"abc","size":12
			}]}`))
		}
	}))
	t.Cleanup(server.Close)

	repo := sampleMavenRepo()
	repo.Ecosystem = config.EcosystemPython
	repo.Domain = "stored-domain"
	repo.RepositoryHref = repoHref
	repo.PackageCount, repo.BuildCount, repo.VersionCount = 1, 1, 1
	store := &recordingStore{packageCount: 1, buildCount: 1, versionCount: 1}
	clients := &domainClients{newClient: func(domain string) (pulp_client.PackageClient, error) {
		return pulp_client.New(domain, server.URL, "admin", "password", server.Client()), nil
	}}
	require.NoError(t, importRepo(context.Background(), store, clients, repo, false, ""))
	assert.Equal(t, "/api/pulp/stored-domain/api/v3/content/python/packages/", contentPath)
	assert.Equal(t, versionHref, store.token)
	require.Len(t, store.python, 1)
	assert.Equal(t, "zope-interface", store.python[0].Name)
	version := store.python[0].Versions[0]
	assert.Equal(t, "Jane Doe", version.Author)
	assert.Equal(t, "ZPL", version.License)
	require.Len(t, version.Files, 1)
	assert.Equal(t, "Zope.Interface-6.0.tar.gz", version.Files[0].Filename)
	assert.Equal(t, "sdist", version.Files[0].PackageType)
	assert.Equal(t, "source", version.Files[0].PythonVersion)
	assert.Equal(t, "abc", version.Files[0].SHA256)
	require.NotNil(t, version.Files[0].Size)
	assert.Equal(t, int64(12), *version.Files[0].Size)
	assert.Empty(t, version.Files[0].RelativePath)
}

func TestImportRepoUnversionedPythonOverHTTPDoesNotListContent(t *testing.T) {
	repoHref := "/api/pulp/lightwell/api/v3/repositories/python/python/0190/"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != repoHref {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"latest_version_href":""}`))
	}))
	t.Cleanup(server.Close)

	repo := sampleMavenRepo()
	repo.Ecosystem = config.EcosystemPython
	repo.RepositoryHref = repoHref
	store := &recordingStore{packageCount: 1, buildCount: 1, versionCount: 1}
	clients := &domainClients{newClient: func(domain string) (pulp_client.PackageClient, error) {
		return pulp_client.New(domain, server.URL, "admin", "password", server.Client()), nil
	}}
	require.NoError(t, importRepo(context.Background(), store, clients, repo, false, ""))
	assert.Empty(t, store.token)
	assert.Empty(t, store.python)
}
