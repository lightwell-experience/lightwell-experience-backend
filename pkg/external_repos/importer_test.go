package external_repos

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/pulp_client"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/db/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadAllowlists(t *testing.T) {
	prod, err := LoadLightwellAllowlist()
	require.NoError(t, err)
	require.NotEmpty(t, prod)
	demo, err := LoadLightwellDemoAllowlist()
	require.NoError(t, err)
	require.NotEmpty(t, demo)

	names := map[string]string{}
	for _, entry := range prod {
		names[entry.Name] = entry.Type
		require.NotEmpty(t, entry.BasePath)
		require.NotEmpty(t, entry.FeatureName)
	}
	assert.Equal(t, "maven", names["lightwell/java/remediated"])
	assert.Equal(t, "npm", names["lightwell/javascript/remediated"])
	assert.NotContains(t, names, "lightwell/java/remediated-demo")

	demoNames := map[string]bool{}
	for _, entry := range demo {
		demoNames[entry.Name] = true
	}
	assert.True(t, demoNames["lightwell/java/remediated-demo"])
	assert.False(t, demoNames["lightwell/java/remediated"])
}

func TestImportEntriesSkipsIgnoredRepos(t *testing.T) {
	withLightwellOptions(t, []string{"lightwell/javascript/validated", "lightwell/javascript/remediated"}, true)
	pulp := newAllowlistPulp(t)
	saved := &memoryStore{}
	importer := NewLightwellRepoImporter(saved, pulp.client("lightwell"), nil)
	err := importer.importEntries(context.Background(), []LightwellAllowlistEntry{
		{Name: "lightwell/javascript/validated", Type: "npm", BasePath: "javascript/validated", FeatureName: "lightwell-network"},
		{Name: "lightwell/python/validated", Type: "python", BasePath: "python/validated", FeatureName: "lightwell-network"},
		{Name: "lightwell/javascript/remediated", Type: "npm", BasePath: "javascript/remediated", FeatureName: "lightwell-network"},
	}, pulp.client("lightwell"), config.LightwellOrg)
	require.NoError(t, err)
	require.Len(t, saved.rows, 1)
	assert.Equal(t, "lightwell/python/validated", saved.rows[0].Name)
	assert.NotContains(t, pulp.basePaths, "javascript/validated")
	assert.NotContains(t, pulp.basePaths, "javascript/remediated")
	assert.Contains(t, pulp.basePaths, "python/validated")
}

func TestImportEntriesMissingDistributionURL(t *testing.T) {
	withLightwellOptions(t, nil, true)
	pulp := &fakePulp{empty: map[string]bool{"javascript/validated": true}}
	server := pulp.start(t)
	client := pulp_client.New("lightwell", server.URL, "admin", "password", server.Client())
	importer := NewLightwellRepoImporter(&memoryStore{}, client, nil)
	err := importer.importEntries(context.Background(), []LightwellAllowlistEntry{
		{Name: "lightwell/javascript/validated", Type: "npm", BasePath: "javascript/validated", FeatureName: "lightwell-network"},
	}, client, config.LightwellOrg)
	require.EqualError(t, err, `lightwell repo "lightwell/javascript/validated" has no published distribution URL`)
}

func TestImportEntriesPulpErrorHasNoDistributionURL(t *testing.T) {
	withLightwellOptions(t, nil, true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "pulp down", http.StatusBadGateway)
	}))
	t.Cleanup(server.Close)
	client := pulp_client.New("lightwell", server.URL, "admin", "password", server.Client())
	importer := NewLightwellRepoImporter(&memoryStore{}, client, nil)
	err := importer.importEntries(context.Background(), []LightwellAllowlistEntry{
		{Name: "lightwell/python/validated", Type: "python", BasePath: "python/validated", FeatureName: "lightwell-network"},
	}, client, config.LightwellOrg)
	require.EqualError(t, err, `lightwell repo "lightwell/python/validated" has no published distribution URL`)
}

func TestImportEntriesPersistsRepositoryHref(t *testing.T) {
	withLightwellOptions(t, nil, true)
	pulp := newAllowlistPulp(t)
	saved := &memoryStore{}
	importer := NewLightwellRepoImporter(saved, pulp.client("lightwell"), pulp.client("public-lightwell-demo"))
	err := importer.importEntries(context.Background(), []LightwellAllowlistEntry{
		{Name: "lightwell/java/remediated", Type: "maven", BasePath: "java/remediated", FeatureName: "lightwell-network,lightwell-clearinghouse", OsvPath: "lightwell/osv/java/remediated"},
		{Name: "noslash", Type: "maven", BasePath: "noslash", FeatureName: "lightwell-network"},
	}, pulp.client("lightwell"), config.LightwellOrg)
	require.NoError(t, err)
	require.Len(t, saved.rows, 1)
	row := saved.rows[0]
	assert.Equal(t, "maven", row.Ecosystem)
	assert.Equal(t, "remediated", row.SecurityLevel)
	assert.Equal(t, "lightwell", row.Domain)
	assert.Equal(t, config.LightwellOrg, row.OrgID)
	assert.Equal(t, "https://pulp.example/content/java/remediated/", row.DistributionUrl)
	assert.Equal(t, "/api/pulp/lightwell/api/v3/repositories/maven/maven/java-remediated/", row.RepositoryHref)
	assert.Equal(t, "lightwell/osv/java/remediated", row.OsvPath)
	assert.Equal(t, config.RepositoryStatusValid, row.Status)
	assert.NotContains(t, pulp.basePaths, "noslash")
}

func TestImportEntriesSharedDistributionURLDoesNotMerge(t *testing.T) {
	withLightwellOptions(t, nil, true)
	pulp := &fakePulp{sameURL: "https://pulp.example/shared/java/remediated/"}
	server := pulp.start(t)
	saved := &memoryStore{}
	prod := pulp_client.New("lightwell", server.URL, "admin", "password", server.Client())
	demo := pulp_client.New("public-lightwell-demo", server.URL, "admin", "password", server.Client())
	importer := NewLightwellRepoImporter(saved, prod, demo)
	entries := []LightwellAllowlistEntry{{
		Name: "lightwell/java/remediated", Type: "maven", BasePath: "java/remediated", FeatureName: "lightwell-network",
	}}
	require.NoError(t, importer.importEntries(context.Background(), entries, prod, config.LightwellOrg))
	demoEntries := []LightwellAllowlistEntry{{
		Name: "lightwell/java/remediated-demo", Type: "maven", BasePath: "java/remediated", FeatureName: "lightwell-network-demo",
	}}
	require.NoError(t, importer.importEntries(context.Background(), demoEntries, demo, config.LightwellDemoOrg))
	require.Len(t, saved.rows, 2)
	assert.Equal(t, saved.rows[0].DistributionUrl, saved.rows[1].DistributionUrl)
	assert.Equal(t, config.LightwellOrg, saved.rows[0].OrgID)
	assert.Equal(t, config.LightwellDemoOrg, saved.rows[1].OrgID)
	assert.Equal(t, "lightwell", saved.rows[0].Domain)
	assert.Equal(t, "public-lightwell-demo", saved.rows[1].Domain)
	assert.NotEqual(t, saved.rows[0].Name, saved.rows[1].Name)
}

func TestLoadAndSaveSkipsDemoWhenDisabled(t *testing.T) {
	withLightwellOptions(t, nil, false)
	pulp := newAllowlistPulp(t)
	saved := &memoryStore{}
	importer := NewLightwellRepoImporter(saved, pulp.client("lightwell"), pulp.client("public-lightwell-demo"))
	require.NoError(t, importer.LoadAndSave(context.Background()))
	require.NotEmpty(t, saved.rows)
	for _, row := range saved.rows {
		assert.Equal(t, config.LightwellOrg, row.OrgID)
		assert.NotContains(t, row.Name, "-demo")
	}
	for _, domain := range pulp.domains {
		assert.Equal(t, "lightwell", domain)
	}
}

func TestIgnoredLightwellRepoExactName(t *testing.T) {
	withLightwellOptions(t, []string{"lightwell/javascript/validated"}, true)
	require.True(t, IgnoredLightwellRepo("lightwell/javascript/validated"))
	require.False(t, IgnoredLightwellRepo("lightwell/javascript/validated-demo"))
	require.False(t, IgnoredLightwellRepo("lightwell/javascript/remediated"))
}

func TestImportSkipped(t *testing.T) {
	assert.True(t, ImportSkipped(&config.Configuration{}))
	assert.True(t, ImportSkipped(&config.Configuration{Clients: config.Clients{Pulp: config.Pulp{Server: "https://pulp.example"}}}))
	assert.True(t, ImportSkipped(&config.Configuration{Features: config.FeatureSet{Lightwell: config.Feature{Enabled: true}}}))
	assert.False(t, ImportSkipped(&config.Configuration{
		Clients:  config.Clients{Pulp: config.Pulp{Server: "https://pulp.example"}},
		Features: config.FeatureSet{Lightwell: config.Feature{Enabled: true}},
	}))
}

func TestRunImportNoopDoesNotNeedPulp(t *testing.T) {
	previous := config.LoadedConfig
	t.Cleanup(func() { config.LoadedConfig = previous })
	config.LoadedConfig = config.Configuration{Loaded: true}
	require.NoError(t, RunImport(context.Background()))

	config.LoadedConfig.Features.Lightwell.Enabled = true
	require.NoError(t, RunImport(context.Background()))

	config.LoadedConfig.Features.Lightwell.Enabled = false
	config.LoadedConfig.Clients.Pulp.Server = "https://pulp.example"
	require.NoError(t, RunImport(context.Background()))
}

type memoryStore struct {
	rows []store.UpsertRepositoryParams
}

func (m *memoryStore) UpsertRepository(_ context.Context, arg store.UpsertRepositoryParams) (store.Repository, error) {
	m.rows = append(m.rows, arg)
	return store.Repository{Uuid: arg.RepositoryUuid, Name: arg.Name, OrgID: arg.OrgID}, nil
}

type fakePulp struct {
	basePaths []string
	domains   []string
	empty     map[string]bool
	sameURL   string
	server    *httptest.Server
}

func newAllowlistPulp(t *testing.T) *fakePulp {
	t.Helper()
	pulp := &fakePulp{}
	pulp.start(t)
	return pulp
}

func (f *fakePulp) start(t *testing.T) *httptest.Server {
	t.Helper()
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f.server
}

func (f *fakePulp) client(domain string) pulp_client.Client {
	return pulp_client.New(domain, f.server.URL, "admin", "password", f.server.Client())
}

func (f *fakePulp) serve(w http.ResponseWriter, r *http.Request) {
	parts := splitPath(r.URL.Path)
	if len(parts) < 6 || parts[0] != "api" || parts[1] != "pulp" {
		http.NotFound(w, r)
		return
	}
	domain := parts[2]
	f.domains = append(f.domains, domain)
	switch parts[5] {
	case "distributions":
		basePath := r.URL.Query().Get("base_path")
		f.basePaths = append(f.basePaths, basePath)
		if f.empty[basePath] {
			_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{}})
			return
		}
		baseURL := "https://pulp.example/content/" + basePath + "/"
		if f.sameURL != "" {
			baseURL = f.sameURL
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results": []map[string]string{{
				"name":       basePath,
				"base_url":   baseURL,
				"repository": "/api/pulp/" + domain + "/api/v3/repositories/maven/maven/" + slug(basePath) + "/",
			}},
		})
	default:
		http.NotFound(w, r)
	}
}

func splitPath(path string) []string {
	raw := []string{}
	for _, part := range splitSlash(path) {
		if part != "" {
			raw = append(raw, part)
		}
	}
	return raw
}

func splitSlash(path string) []string {
	out := []string{}
	start := 0
	for i := 0; i < len(path); i++ {
		if path[i] == '/' {
			out = append(out, path[start:i])
			start = i + 1
		}
	}
	return append(out, path[start:])
}

func slug(value string) string {
	out := make([]byte, 0, len(value))
	for i := 0; i < len(value); i++ {
		if value[i] == '/' {
			out = append(out, '-')
			continue
		}
		out = append(out, value[i])
	}
	return string(out)
}

func withLightwellOptions(t *testing.T, ignored []string, loadDemo bool) {
	t.Helper()
	previous := config.LoadedConfig
	config.LoadedConfig = config.Configuration{
		Loaded: true,
		Options: config.Options{
			LoadLightwellDemo:    loadDemo,
			LightwellIgnoreRepos: ignored,
		},
	}
	t.Cleanup(func() { config.LoadedConfig = previous })
}
