package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/api"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/feature_service_client"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/db/store"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/rbac"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListRepositoriesSharedCatalog(t *testing.T) {
	withRepositoryConfig(t, nil)
	repoID := uuid.New()
	reader := &fakeRepositories{
		rows: []store.ListRepositoriesRow{{
			Uuid:           repoID,
			Ecosystem:      "maven",
			SecurityLevel:  "remediated",
			Name:           "lightwell/java/remediated",
			RepositoryHref: "/pulp/repos/java-remediated/",
		}},
		count: 1,
	}
	collection, items := callRepositories(t, repositoryHandler{reader: reader, featuresSet: true}, "/api/lightwell-next/v1.0/repositories/?limit=10&search=java", "12345")

	require.Len(t, collection.Data, 1)
	assert.Equal(t, "maven", collection.Data[0].Ecosystem)
	assert.Equal(t, "remediated", collection.Data[0].SecurityLevel)
	assert.Equal(t, "lightwell/java/remediated", collection.Data[0].Name)
	assert.Equal(t, "/pulp/repos/java-remediated/", collection.Data[0].RepositoryHref)
	assert.Equal(t, repoID.String(), collection.Data[0].UUID)
	_, hasAdvisory := items[0]["advisory_count"]
	assert.False(t, hasAdvisory)

	assert.EqualValues(t, 1, collection.Meta.Count)
	assert.EqualValues(t, 10, collection.Meta.Limit)
	assert.EqualValues(t, 0, collection.Meta.Offset)
	assert.Contains(t, collection.Links.First, "limit=10")
	assert.Contains(t, collection.Links.First, "offset=0")
	assert.Contains(t, collection.Links.First, "search=java")
	assert.Empty(t, collection.Links.Next)

	assert.Equal(t, config.LightwellOrg, reader.last.OrgID)
	assert.False(t, reader.last.ApplyEntitlements)
	assert.Empty(t, reader.last.IgnoredNames)
	require.NotNil(t, reader.last.Search)
	assert.Equal(t, "java", *reader.last.Search)
	assert.Equal(t, "name", reader.last.SortColumn)
	assert.False(t, reader.last.SortDesc)
	assert.EqualValues(t, 10, reader.last.PageLimit)
}

func TestListRepositoriesDemoReplacesSharedCatalog(t *testing.T) {
	withRepositoryConfig(t, []string{"lightwell/javascript/validated"})
	reader := &fakeRepositories{count: 0}
	features := &entitledClient{names: []string{"lightwell-network", "lightwell-network-demo"}}
	handler := repositoryHandler{reader: reader, features: features, featuresSet: true}
	callRepositories(t, handler, "/api/lightwell-next/v1.0/repositories/?demo=true&content_type=python&name=lightwell/python/validated-demo&sort_by=nope,ecosystem:desc&limit=500&offset=-4", "42")

	assert.Equal(t, config.LightwellDemoOrg, reader.last.OrgID)
	require.NotNil(t, reader.last.Ecosystem)
	assert.Equal(t, "python", *reader.last.Ecosystem)
	require.NotNil(t, reader.last.Name)
	assert.Equal(t, "lightwell/python/validated-demo", *reader.last.Name)
	assert.Equal(t, "ecosystem", reader.last.SortColumn)
	assert.True(t, reader.last.SortDesc)
	assert.EqualValues(t, 200, reader.last.PageLimit)
	assert.EqualValues(t, 0, reader.last.PageOffset)
	assert.True(t, reader.last.ApplyEntitlements)
	assert.Equal(t, []string{"lightwell-network", "lightwell-network-demo"}, reader.last.EntitledFeatures)
	assert.Equal(t, []string{"lightwell/javascript/validated"}, reader.last.IgnoredNames)
	assert.Equal(t, "42", features.orgID)
}

func TestListRepositoriesInvalidDemoStaysShared(t *testing.T) {
	withRepositoryConfig(t, nil)
	reader := &fakeRepositories{count: 0}
	callRepositories(t, repositoryHandler{reader: reader, featuresSet: true}, "/api/lightwell-next/v1.0/repositories/?demo=maybe", "12345")
	assert.Equal(t, config.LightwellOrg, reader.last.OrgID)
}

func TestListRepositoriesFeatureServiceErrorFailsClosed(t *testing.T) {
	withRepositoryConfig(t, nil)
	reader := &fakeRepositories{count: 0}
	handler := repositoryHandler{reader: reader, features: defaultsOnError{}, featuresSet: true}
	callRepositories(t, handler, "/api/lightwell-next/v1.0/repositories/", "12345")
	assert.True(t, reader.last.ApplyEntitlements)
	assert.Empty(t, reader.last.EntitledFeatures)
}

func TestListRepositoriesPagingLinks(t *testing.T) {
	withRepositoryConfig(t, nil)
	reader := &fakeRepositories{count: 25}
	collection, _ := callRepositories(t, repositoryHandler{reader: reader, featuresSet: true}, "/api/lightwell-next/v1.0/repositories/?limit=10&offset=10", "12345")
	assert.Contains(t, collection.Links.First, "offset=0")
	assert.Contains(t, collection.Links.Prev, "offset=0")
	assert.Contains(t, collection.Links.Next, "offset=20")
	assert.Contains(t, collection.Links.Last, "offset=20")
}

func TestListRepositoriesDatabaseMissing(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/lightwell-next/v1.0/repositories/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	err := repositoryHandler{}.listRepositories(c)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "database is not configured")
}

func TestListRepositoriesReaderError(t *testing.T) {
	withRepositoryConfig(t, nil)
	reader := &fakeRepositories{listErr: errors.New("select failed")}
	e := echo.New()
	req := repositoryRequest("/api/lightwell-next/v1.0/repositories/", "12345")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	err := repositoryHandler{reader: reader, featuresSet: true}.listRepositories(c)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "select failed")
}

func TestRepositoryRouteUsesRepositoryRead(t *testing.T) {
	e := echo.New()
	RegisterRoutes(e)
	resource, verb, err := rbac.ServicePermissions.Permission(http.MethodGet, "repositories")
	require.NoError(t, err)
	assert.Equal(t, rbac.ResourceRepositories, resource)
	assert.Equal(t, rbac.RbacVerbRead, verb)
}

func TestSortAndPageDefaults(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/repositories/?limit=0&offset=abc&sort_by=", nil)
	c := e.NewContext(req, httptest.NewRecorder())
	pageData := parsePage(c)
	assert.Equal(t, defaultLimit, pageData.Limit)
	assert.Equal(t, defaultOffset, pageData.Offset)
	column, desc := sortColumn(pageData.SortBy)
	assert.Equal(t, "name", column)
	assert.False(t, desc)

	req = httptest.NewRequest(http.MethodGet, "/repositories/?limit=5&offset=5", nil)
	c = e.NewContext(req, httptest.NewRecorder())
	collection := &api.RepositoryCollectionResponse{}
	setCollectionMetadata(collection, c, parsePage(c), 5)
	assert.Equal(t, int64(5), collection.Meta.Count)
	assert.Contains(t, collection.Links.Last, "offset=0")
	assert.Contains(t, collection.Links.Prev, "offset=0")
	assert.Empty(t, collection.Links.Next)
}

type fakeRepositories struct {
	rows    []store.ListRepositoriesRow
	count   int64
	listErr error
	last    store.ListRepositoriesParams
}

func (f *fakeRepositories) ListRepositories(_ context.Context, arg store.ListRepositoriesParams) ([]store.ListRepositoriesRow, error) {
	f.last = arg
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.rows, nil
}

func (f *fakeRepositories) CountRepositories(context.Context, store.CountRepositoriesParams) (int64, error) {
	return f.count, nil
}

type defaultsOnError struct{}

func (defaultsOnError) ListFeatures(context.Context) (feature_service_client.FeaturesResponse, int, error) {
	return feature_service_client.FeaturesResponse{}, http.StatusOK, nil
}

func (defaultsOnError) GetFeatureStatusByOrgID(context.Context, string) (api.FeatureStatus, int, error) {
	return api.FeatureStatus{}, http.StatusOK, nil
}

func (defaultsOnError) GetEntitledFeatures(context.Context, string) ([]string, error) {
	return []string{"RHEL-OS-x86_64", "lightwell-network-demo"}, errors.New("feature service down")
}

func callRepositories(t *testing.T, h repositoryHandler, target, orgID string) (api.RepositoryCollectionResponse, []map[string]any) {
	t.Helper()
	e := echo.New()
	req := repositoryRequest(target, orgID)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	require.NoError(t, h.listRepositories(c))
	var collection api.RepositoryCollectionResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &collection))
	var raw struct {
		Data []map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
	return collection, raw.Data
}

func repositoryRequest(target, orgID string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	return req.WithContext(identity.WithIdentity(req.Context(), identity.XRHID{Identity: identity.Identity{
		OrgID:    orgID,
		Type:     "User",
		Internal: identity.Internal{OrgID: orgID},
		User:     &identity.User{Username: "snapUser"},
	}}))
}

func withRepositoryConfig(t *testing.T, ignored []string) {
	t.Helper()
	previous := config.LoadedConfig
	config.LoadedConfig = config.Configuration{
		Loaded: true,
		Options: config.Options{
			LightwellIgnoreRepos: ignored,
		},
	}
	t.Cleanup(func() { config.LoadedConfig = previous })
}
