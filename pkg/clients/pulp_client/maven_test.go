package pulp_client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListMavenFlatPackagesUsesCursorPagination(t *testing.T) {
	repoHref := "/api/pulp/lightwell/api/v3/repositories/maven/maven/abc/"
	var requested []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		require.True(t, ok)
		assert.Equal(t, "admin", user)
		assert.Equal(t, "password", pass)
		requested = append(requested, r.RequestURI)
		assert.Equal(t, "cursor", r.URL.Query().Get("pagination"))
		assert.Empty(t, r.URL.Query().Get("offset"))
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("cursor") {
		case "":
			_, _ = w.Write([]byte(`{"next":"http://pulp.internal/api/pulp/lightwell/api/v3/repositories/maven/maven/abc/packages/flat/?pagination=cursor&cursor=page-2","results":[{"group_id":"org.apache","artifact_id":"commons","version":"1.2.3","last_updated":"2020-01-01T00:00:00Z","description":"upstream","licenses":[{"name":"Apache-2.0"}]}]}`))
		case "page-2":
			_, _ = w.Write([]byte(`{"next":null,"results":[{"group_id":"org.apache","artifact_id":"commons","version":"1.2.3.rhlw-00001","last_updated":"2020-02-01T00:00:00Z","description":"rebuild","licenses":[]}]}`))
		default:
			http.Error(w, "unexpected cursor", http.StatusBadRequest)
		}
	}))
	t.Cleanup(server.Close)

	client := New("lightwell", server.URL, "admin", "password", server.Client())
	got, err := client.ListMavenFlatPackages(context.Background(), repoHref)
	require.NoError(t, err, "requests: %v", requested)
	require.Len(t, requested, 2)
	assert.Contains(t, requested[0], "/packages/flat/")
	assert.NotContains(t, requested[0], "cursor=")
	assert.Contains(t, requested[1], "cursor=page-2")
	assert.NotContains(t, requested[1], "pulp.internal")
	require.Len(t, got, 2)
	assert.Equal(t, "1.2.3", got[0].Version)
	assert.Equal(t, []string{"Apache-2.0"}, got[0].Licenses)
	assert.Equal(t, "1.2.3.rhlw-00001", got[1].Version)
	assert.True(t, got[1].LastUpdated.Equal(time.Date(2020, 2, 1, 0, 0, 0, 0, time.UTC)))
}

func TestResolvePulpPageURLUsesConfiguredServer(t *testing.T) {
	got, err := resolvePulpPageURL(
		"https://pulp.example",
		"http://pulp.internal/api/pulp/lightwell/api/v3/repositories/maven/maven/abc/packages/flat/?pagination=cursor&cursor=abc%3D",
	)
	require.NoError(t, err)
	assert.Equal(t, "https://pulp.example/api/pulp/lightwell/api/v3/repositories/maven/maven/abc/packages/flat/?pagination=cursor&cursor=abc%3D", got)

	_, err = resolvePulpPageURL("https://pulp.example", "")
	require.Error(t, err)
}

func TestGetMavenRepositoryMetricsAndNewestPackage(t *testing.T) {
	repoHref := "/api/pulp/lightwell/api/v3/repositories/maven/maven/abc/"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case repoHref + "metrics/":
			_, _ = w.Write([]byte(`{"package_count":2,"version_count":3,"build_count":7}`))
		case repoHref + "packages/":
			assert.Equal(t, "-last_updated", r.URL.Query().Get("ordering"))
			assert.Equal(t, "1", r.URL.Query().Get("limit"))
			_, _ = w.Write([]byte(`{"results":[{"last_updated":"2026-12-01T21:00:36.334486Z"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	client := New("lightwell", server.URL, "admin", "password", server.Client())
	metrics, err := client.GetMavenRepositoryMetrics(context.Background(), repoHref)
	require.NoError(t, err)
	assert.Equal(t, int64(7), metrics.BuildCount)

	newest, ok, err := client.GetMavenNewestPackageLastUpdated(context.Background(), repoHref)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.True(t, newest.Equal(time.Date(2026, 12, 1, 21, 0, 36, 334486000, time.UTC)))
}

func TestGetLatestVersionHref(t *testing.T) {
	repoHref := "/api/pulp/lightwell/api/v3/repositories/maven/maven/abc/"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.RawQuery {
		case "case=empty":
			_, _ = w.Write([]byte(`{"latest_version_href":""}`))
		case "case=null":
			_, _ = w.Write([]byte(`{"latest_version_href":null}`))
		case "case=missing":
			http.NotFound(w, r)
		default:
			_, _ = w.Write([]byte(`{"latest_version_href":"` + repoHref + `versions/5/"}`))
		}
	}))
	t.Cleanup(server.Close)
	client := New("lightwell", server.URL, "admin", "password", server.Client())

	got, err := client.GetLatestVersionHref(context.Background(), repoHref)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, repoHref+"versions/5/", *got)

	got, err = client.GetLatestVersionHref(context.Background(), repoHref+"?case=empty")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Empty(t, *got)

	got, err = client.GetLatestVersionHref(context.Background(), repoHref+"?case=null")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Empty(t, *got)

	got, err = client.GetLatestVersionHref(context.Background(), repoHref+"?case=missing")
	require.NoError(t, err)
	assert.Nil(t, got)
}
