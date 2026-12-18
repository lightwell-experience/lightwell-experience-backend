package pulp_client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListPythonPackageContentPagesAndFilters(t *testing.T) {
	base := "/api/pulp/lightwell/api/v3/repositories/python/python/0190/versions/3/"
	target := "/api/pulp/lightwell/api/v3/repositories/python/python/0190/versions/5/"
	var queries []url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.Query())
		assert.Equal(t, "/api/pulp/lightwell/api/v3/content/python/packages/", r.URL.Path)
		user, _, ok := r.BasicAuth()
		assert.True(t, ok)
		assert.Equal(t, "admin", user)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("offset") {
		case "0":
			_, _ = w.Write([]byte(`{"count":2,"next":"/next","results":[{"name":"Django","version":"5.0","filename":"Django-5.0.tar.gz","packagetype":"sdist","python_version":"source","sha256":"abc","size":12}]}`))
		case "1":
			_, _ = w.Write([]byte(`{"count":2,"next":null,"results":[{"name":"requests","version":"2.0","size":null}]}`))
		default:
			http.Error(w, "unexpected offset", http.StatusBadRequest)
		}
	}))
	t.Cleanup(server.Close)

	client := New("lightwell", server.URL, "admin", "password", server.Client())
	var got []PythonPackageContent
	err := client.ListPythonPackageContent(context.Background(), PythonPackageContentFilters{
		AddedBetween: []string{base, target},
		NameIn:       []string{"django", "requests"},
		Fields:       []string{"name", "version", "filename", "sha256", "size"},
	}, func(rows []PythonPackageContent) error {
		got = append(got, rows...)
		return nil
	})
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "Django", got[0].Name)
	assert.Equal(t, "Django-5.0.tar.gz", got[0].Filename)
	assert.Equal(t, "sdist", got[0].PackageType)
	assert.Equal(t, "source", got[0].PythonVersion)
	assert.Equal(t, "abc", got[0].SHA256)
	require.NotNil(t, got[0].Size)
	assert.Equal(t, int64(12), *got[0].Size)
	assert.Nil(t, got[1].Size)

	require.Len(t, queries, 2)
	assert.Equal(t, base+","+target, queries[0].Get("added_between"))
	assert.Empty(t, queries[0].Get("removed_between"))
	assert.Empty(t, queries[0].Get("repository_version"))
	assert.Equal(t, "django,requests", queries[0].Get("name__in"))
	assert.Equal(t, []string{"name", "version", "filename", "sha256", "size"}, queries[0]["fields"])
	assert.Equal(t, "pk", queries[0].Get("ordering"))
	assert.Equal(t, fmt.Sprint(pythonPackageContentPageSize), queries[0].Get("limit"))
}

func TestListPythonPackageContentStopsOnCallbackError(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte(`{"count":5000,"next":"/next","results":[{"name":"a","version":"1"}]}`))
	}))
	t.Cleanup(server.Close)

	client := New("lightwell", server.URL, "admin", "password", server.Client())
	err := client.ListPythonPackageContent(context.Background(), PythonPackageContentFilters{
		RepositoryVersion: "/versions/5/",
	}, func([]PythonPackageContent) error {
		return fmt.Errorf("stop")
	})
	assert.EqualError(t, err, "stop")
	assert.Equal(t, 1, calls)
}

func TestPythonPackageContentFiltersValidate(t *testing.T) {
	client := New("lightwell", "http://pulp.example", "", "", nil)
	err := client.ListPythonPackageContent(context.Background(), PythonPackageContentFilters{}, nil)
	assert.Error(t, err)
	err = client.ListPythonPackageContent(context.Background(), PythonPackageContentFilters{
		RepositoryVersion: "/versions/1/",
		AddedBetween:      []string{"/versions/1/", "/versions/2/"},
	}, nil)
	assert.Error(t, err)
	err = client.ListPythonPackageContent(context.Background(), PythonPackageContentFilters{
		AddedBetween: []string{"/versions/1/"},
	}, nil)
	assert.Error(t, err)
}
