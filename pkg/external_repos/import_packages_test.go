package external_repos

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/pulp_client"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	loadMavenCentralMetadata = func(context.Context, string, string, string) (mavenCentralMetadata, error) {
		return mavenCentralMetadata{}, nil
	}
	os.Exit(m.Run())
}

func TestLightwellPackageForceRequest(t *testing.T) {
	previous := config.LoadedConfig
	t.Cleanup(func() { config.LoadedConfig = previous })
	config.LoadedConfig = config.Configuration{Loaded: true}

	got, err := lightwellPackageForceRequest()
	require.NoError(t, err)
	assert.Empty(t, got)

	config.LoadedConfig.Options.LightwellPackageImportForceAt = "  2026-10-09T13:00:00Z  "
	got, err = lightwellPackageForceRequest()
	require.NoError(t, err)
	assert.Equal(t, "2026-10-09T13:00:00Z", got)

	config.LoadedConfig.Options.LightwellPackageImportForceAt = "tomorrow"
	_, err = lightwellPackageForceRequest()
	assert.Error(t, err)
}

func TestParseLightwellImportEcosystems(t *testing.T) {
	got, err := parseLightwellImportEcosystems("")
	require.NoError(t, err)
	assert.Equal(t, []string{config.EcosystemMaven, config.EcosystemPython}, got)

	got, err = parseLightwellImportEcosystems(config.EcosystemPython)
	require.NoError(t, err)
	assert.Equal(t, []string{config.EcosystemPython}, got)

	_, err = parseLightwellImportEcosystems(config.EcosystemNpm)
	assert.Error(t, err)
	_, err = parseLightwellImportEcosystems("rpm")
	assert.Error(t, err)
}

func TestPackageImportOrgIDs(t *testing.T) {
	assert.Equal(t, []string{config.LightwellOrg}, packageImportOrgIDs(false))
	assert.Equal(t, []string{config.LightwellOrg, config.LightwellDemoOrg}, packageImportOrgIDs(true))
}

func TestShouldImport(t *testing.T) {
	current := "/versions/5/"
	assert.True(t, shouldImport(&current, "/versions/4/", false))
	assert.False(t, shouldImport(&current, "/versions/5/", false))
	assert.True(t, shouldImport(&current, "/versions/5/", true))
	assert.False(t, shouldImport(nil, "/versions/5/", true))
}

func TestMapMavenFlatPackages(t *testing.T) {
	var calls int
	lookup := newMavenCentralLookup(context.Background(), func(_ context.Context, _, artifact, _ string) (mavenCentralMetadata, error) {
		calls++
		if artifact == "lib" {
			return mavenCentralMetadata{Summary: "lib summary", Description: "lib summary"}, nil
		}
		return mavenCentralMetadata{
			Summary:     "commons summary",
			Description: "commons summary",
			License:     "Apache-2.0",
			Author:      "Apache",
			ProjectURL:  "https://example.com/commons",
		}, nil
	})
	rows := []pulp_client.MavenFlatPackage{
		{GroupID: "org.apache", ArtifactID: "commons", Version: "1.2.3", LastUpdated: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)},
		{GroupID: "org.apache", ArtifactID: "commons", Version: "1.2.3.rhlw-00001", LastUpdated: time.Date(2020, 2, 1, 0, 0, 0, 0, time.UTC)},
		{GroupID: "org.apache", ArtifactID: "lib", Version: "9.0", LastUpdated: time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)},
	}

	got := mapMavenFlatPackages(rows, lookup)
	require.Len(t, got, 2)
	assert.Equal(t, "commons", got[0].Name)
	assert.Equal(t, "org.apache", got[0].Group)
	require.Len(t, got[0].Versions, 2)
	assert.Equal(t, "1.2.3", got[0].Versions[0].Version)
	assert.Empty(t, got[0].Versions[0].Release)
	assert.Equal(t, "1.2.3", got[0].Versions[0].UpstreamVersion)
	rebuild := got[0].Versions[1]
	assert.Equal(t, "1.2.3.rhlw-00001", rebuild.Version)
	assert.Equal(t, "rhlw-00001", rebuild.Release)
	assert.Equal(t, "1.2.3", rebuild.UpstreamVersion)
	assert.Equal(t, "2020-02-01T00:00:00Z", rebuild.PublishedAt)
	assert.Equal(t, "pkg:maven/org.apache/commons@1.2.3.rhlw-00001", rebuild.Purl)
	assert.Equal(t, "commons summary", rebuild.Summary)
	assert.Equal(t, "commons summary", rebuild.Description)
	assert.Equal(t, "Apache", rebuild.Author)
	assert.Empty(t, rebuild.AuthorEmail)
	assert.Equal(t, "https://example.com/commons", rebuild.ProjectURL)
	assert.Equal(t, "lib", got[1].Name)
	assert.Equal(t, 2, calls)
}

func TestMavenCentralLookup(t *testing.T) {
	flat := pulp_client.MavenFlatPackage{Description: "from pulp", Licenses: []string{"Apache-2.0", "MIT"}}

	t.Run("one fetch per upstream", func(t *testing.T) {
		var calls int
		lookup := newMavenCentralLookup(context.Background(), func(context.Context, string, string, string) (mavenCentralMetadata, error) {
			calls++
			return mavenCentralMetadata{Summary: "from central", Description: "from central", ProjectURL: "https://example.com"}, nil
		})
		first := lookup.details("org.apache", "commons", "1.2.3", flat)
		second := lookup.details("org.apache", "commons", "1.2.3", flat)
		assert.Equal(t, 1, calls)
		assert.Same(t, first, second)
		assert.Equal(t, "from central", first.Summary)
		assert.Empty(t, first.AuthorEmail)
	})

	t.Run("not found falls back to pulp", func(t *testing.T) {
		var calls int
		lookup := newMavenCentralLookup(context.Background(), func(context.Context, string, string, string) (mavenCentralMetadata, error) {
			calls++
			return mavenCentralMetadata{}, fmt.Errorf("POM not found: https://example.com/missing.pom")
		})
		first := lookup.details("org.apache", "commons", "1.2.3", flat)
		other := flat
		other.Description = "other row"
		second := lookup.details("org.apache", "commons", "1.2.3", other)
		assert.Equal(t, 1, calls)
		assert.Same(t, first, second)
		assert.Equal(t, "from pulp", first.Summary)
		assert.Equal(t, "from pulp", first.Description)
		assert.Equal(t, "Apache-2.0, MIT", first.License)
		assert.Empty(t, first.Author)
		assert.Empty(t, first.ProjectURL)
	})

	t.Run("other error writes empty details", func(t *testing.T) {
		var calls int
		lookup := newMavenCentralLookup(context.Background(), func(context.Context, string, string, string) (mavenCentralMetadata, error) {
			calls++
			return mavenCentralMetadata{}, fmt.Errorf("connection refused")
		})
		got := lookup.details("org.apache", "commons", "1.2.3", flat)
		again := lookup.details("org.apache", "commons", "1.2.3", flat)
		assert.Equal(t, 1, calls)
		assert.Same(t, got, again)
		assert.Equal(t, &VersionInput{}, got)
	})
}

func TestUnversionedMavenStateToken(t *testing.T) {
	repoHref := "/repo/href/"
	updated := time.Date(2026, 12, 1, 21, 0, 36, 334486000, time.UTC)

	t.Run("packages present", func(t *testing.T) {
		pulp := &stubPulp{metrics: pulp_client.MavenRepositoryMetrics{BuildCount: 7}, newest: updated, newestOK: true}
		got, err := unversionedMavenStateToken(context.Background(), pulp, repoHref)
		require.NoError(t, err)
		assert.Equal(t, "unversioned|7|"+updated.UTC().Format(time.RFC3339Nano), got)
	})

	t.Run("empty repo has a stable token", func(t *testing.T) {
		pulp := &stubPulp{}
		got, err := unversionedMavenStateToken(context.Background(), pulp, repoHref)
		require.NoError(t, err)
		assert.Equal(t, "unversioned|0|", got)
	})

	t.Run("metrics error propagates", func(t *testing.T) {
		pulp := &stubPulp{metricsErr: fmt.Errorf("boom")}
		_, err := unversionedMavenStateToken(context.Background(), pulp, repoHref)
		assert.Error(t, err)
	})
}

func TestImportRepo(t *testing.T) {
	versionFive := "/versions/5/"
	versionSix := "/versions/6/"
	tests := []struct {
		name         string
		force        bool
		forceRequest string
		latest       *string
		repo         func(*RepositoryToImport)
		stored       [3]int32
		countErr     error
		syncErr      error
		wantErr      bool
		wantSync     bool
		wantCounts   bool
		wantToken    string
		wantOrder    []string
	}{
		{
			name:      "missing repository skips",
			latest:    nil,
			stored:    [3]int32{1, 1, 1},
			wantOrder: []string{"count"},
		},
		{
			name:       "unchanged token skips and refreshes differing counts",
			latest:     &versionFive,
			repo:       func(repo *RepositoryToImport) { repo.LastImportRepositoryVersion = versionFive },
			stored:     [3]int32{2, 3, 2},
			wantCounts: true,
			wantOrder:  []string{"count", "counts"},
		},
		{
			name:      "unchanged token leaves matching counts alone",
			latest:    &versionFive,
			repo:      func(repo *RepositoryToImport) { repo.LastImportRepositoryVersion = versionFive },
			stored:    [3]int32{1, 1, 1},
			wantOrder: []string{"count"},
		},
		{
			name:       "changed token imports then stamps",
			latest:     &versionSix,
			repo:       func(repo *RepositoryToImport) { repo.LastImportRepositoryVersion = versionFive },
			stored:     [3]int32{4, 5, 4},
			wantSync:   true,
			wantCounts: true,
			wantToken:  versionSix,
			wantOrder:  []string{"sync", "count", "counts", "version"},
		},
		{
			name:      "force imports an unchanged token",
			force:     true,
			latest:    &versionFive,
			repo:      func(repo *RepositoryToImport) { repo.LastImportRepositoryVersion = versionFive },
			stored:    [3]int32{1, 1, 1},
			wantSync:  true,
			wantToken: versionFive,
			wantOrder: []string{"sync", "count", "version"},
		},
		{
			name:         "sync failure does not record the force request",
			force:        true,
			forceRequest: "2026-10-09T13:00:00Z",
			latest:       &versionFive,
			repo:         func(repo *RepositoryToImport) { repo.LastImportRepositoryVersion = versionFive },
			syncErr:      fmt.Errorf("sync failed"),
			wantErr:      true,
			wantSync:     true,
			wantOrder:    []string{"sync"},
		},
		{
			name:         "new force request imports an unchanged token",
			forceRequest: "2026-10-09T13:00:00Z",
			latest:       &versionFive,
			repo: func(repo *RepositoryToImport) {
				repo.LastImportRepositoryVersion = versionFive
				repo.PackageImportForcedAt = "2026-10-09T12:00:00Z"
			},
			stored:    [3]int32{1, 1, 1},
			wantSync:  true,
			wantToken: versionFive,
			wantOrder: []string{"sync", "count", "version"},
		},
		{
			name:      "count failure does not record the imported version",
			latest:    &versionSix,
			repo:      func(repo *RepositoryToImport) { repo.LastImportRepositoryVersion = versionFive },
			countErr:  fmt.Errorf("count failed"),
			wantErr:   true,
			wantSync:  true,
			wantOrder: []string{"sync", "count"},
		},
		{
			name:         "completed force request does not import again",
			forceRequest: "2026-10-09T13:00:00Z",
			latest:       &versionFive,
			repo: func(repo *RepositoryToImport) {
				repo.LastImportRepositoryVersion = versionFive
				repo.PackageImportForcedAt = "2026-10-09T13:00:00Z"
			},
			stored:    [3]int32{1, 1, 1},
			wantOrder: []string{"count"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := sampleMavenRepo()
			if tt.repo != nil {
				tt.repo(&repo)
			}
			pulp := &stubPulp{
				latest: tt.latest,
				flat: []pulp_client.MavenFlatPackage{{
					GroupID: "org.test", ArtifactID: "test-artifact", Version: "1.0",
					LastUpdated: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC),
				}},
			}
			store := &recordingStore{
				packageCount: tt.stored[0], buildCount: tt.stored[1], versionCount: tt.stored[2],
				countErr: tt.countErr, syncErr: tt.syncErr,
			}
			var domain string
			clients := &domainClients{newClient: func(got string) (pulp_client.PackageClient, error) {
				domain = got
				return pulp, nil
			}}

			err := importRepo(context.Background(), store, clients, repo, tt.force, tt.forceRequest)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			if tt.latest != nil {
				assert.Equal(t, repo.Domain, domain)
			}
			assert.Equal(t, tt.wantSync, len(store.maven) > 0)
			if tt.wantSync {
				require.Len(t, store.maven, 1)
				assert.Equal(t, "test-artifact", store.maven[0].Name)
				assert.Equal(t, repo.RepositoryHref, pulp.flatHrefs[0])
			}
			assert.Equal(t, tt.wantCounts, store.countsUpdated)
			if tt.wantCounts {
				assert.Equal(t, tt.stored, [3]int32{store.updatedPackage, store.updatedBuild, store.updatedVersion})
			}
			assert.Equal(t, tt.wantToken, store.token)
			if tt.wantToken != "" {
				assert.Equal(t, tt.forceRequest, store.forceRequest)
			}
			assert.Equal(t, tt.wantOrder, store.calls)
		})
	}
}

func TestImportRepoUnversioned(t *testing.T) {
	repoHref := "/api/pulp/lightwell/api/v3/repositories/maven/maven/abc/"
	updated := time.Date(2026, 12, 1, 21, 0, 36, 334486000, time.UTC)
	token := "unversioned|7|" + updated.UTC().Format(time.RFC3339Nano)
	emptyLatest := ""

	maven := func() RepositoryToImport {
		repo := sampleMavenRepo()
		repo.RepositoryHref = repoHref
		repo.PackageCount, repo.BuildCount, repo.VersionCount = 1, 1, 1
		return repo
	}
	pulpWithToken := func() *stubPulp {
		return &stubPulp{
			latest:  &emptyLatest,
			metrics: pulp_client.MavenRepositoryMetrics{BuildCount: 7},
			newest:  updated, newestOK: true,
			flat: []pulp_client.MavenFlatPackage{{
				GroupID: "org.test", ArtifactID: "test-artifact", Version: "1.0", LastUpdated: updated,
			}},
		}
	}

	t.Run("first import stamps the token", func(t *testing.T) {
		repo := maven()
		pulp := pulpWithToken()
		store := &recordingStore{packageCount: 1, buildCount: 1, versionCount: 1}
		require.NoError(t, importRepo(context.Background(), store, singleClient(pulp), repo, false, ""))
		assert.Equal(t, []string{"sync", "count", "version"}, store.calls)
		assert.Equal(t, token, store.token)
		assert.Equal(t, []string{repoHref}, pulp.flatHrefs)
		assert.NotContains(t, pulp.calls, "python")
	})

	t.Run("unchanged token skips the import", func(t *testing.T) {
		repo := maven()
		repo.LastImportRepositoryVersion = token
		pulp := pulpWithToken()
		store := &recordingStore{packageCount: 1, buildCount: 1, versionCount: 1}
		require.NoError(t, importRepo(context.Background(), store, singleClient(pulp), repo, false, ""))
		assert.Equal(t, []string{"count"}, store.calls)
		assert.Empty(t, store.token)
		assert.Empty(t, pulp.flatHrefs)
	})

	t.Run("changed token reimports", func(t *testing.T) {
		repo := maven()
		repo.LastImportRepositoryVersion = "unversioned|6|2026-11-01T00:00:00Z"
		pulp := pulpWithToken()
		store := &recordingStore{packageCount: 1, buildCount: 1, versionCount: 1}
		require.NoError(t, importRepo(context.Background(), store, singleClient(pulp), repo, false, ""))
		assert.Equal(t, token, store.token)
		assert.NotEmpty(t, store.maven)
	})

	t.Run("force reimports an unchanged unversioned repo", func(t *testing.T) {
		repo := maven()
		repo.LastImportRepositoryVersion = token
		pulp := pulpWithToken()
		store := &recordingStore{packageCount: 1, buildCount: 1, versionCount: 1}
		require.NoError(t, importRepo(context.Background(), store, singleClient(pulp), repo, true, ""))
		assert.Equal(t, token, store.token)
		assert.NotEmpty(t, store.maven)
	})

	t.Run("unversioned python is skipped and its counts stay", func(t *testing.T) {
		repo := maven()
		repo.Ecosystem = config.EcosystemPython
		repo.LastImportRepositoryVersion = ""
		pulp := pulpWithToken()
		store := &recordingStore{packageCount: 1, buildCount: 1, versionCount: 1}
		require.NoError(t, importRepo(context.Background(), store, singleClient(pulp), repo, false, ""))
		assert.Equal(t, []string{"count"}, store.calls)
		assert.Empty(t, store.token)
		assert.False(t, store.countsUpdated)
		assert.NotContains(t, pulp.calls, "python")
		assert.NotContains(t, pulp.calls, "metrics")
		assert.Empty(t, store.python)
	})

	t.Run("unversioned python still refreshes counts that differ", func(t *testing.T) {
		repo := maven()
		repo.Ecosystem = config.EcosystemPython
		pulp := pulpWithToken()
		store := &recordingStore{packageCount: 9, buildCount: 9, versionCount: 9}
		require.NoError(t, importRepo(context.Background(), store, singleClient(pulp), repo, true, ""))
		assert.Equal(t, []string{"count", "counts"}, store.calls)
		assert.Empty(t, store.token)
		assert.Empty(t, store.python)
	})
}

func TestImportRepoRejectsMissingIdentity(t *testing.T) {
	repo := sampleMavenRepo()
	repo.RepositoryHref = ""
	err := importRepo(context.Background(), &recordingStore{}, singleClient(&stubPulp{}), repo, false, "")
	assert.Error(t, err)

	repo = sampleMavenRepo()
	repo.Domain = ""
	err = importRepo(context.Background(), &recordingStore{}, singleClient(&stubPulp{}), repo, false, "")
	assert.Error(t, err)
}

func TestImportRepoSkipsNpm(t *testing.T) {
	repo := sampleMavenRepo()
	repo.Ecosystem = config.EcosystemNpm
	var created int
	clients := &domainClients{newClient: func(string) (pulp_client.PackageClient, error) {
		created++
		return &stubPulp{}, nil
	}}
	require.NoError(t, importRepo(context.Background(), &recordingStore{}, clients, repo, true, ""))
	assert.Equal(t, 0, created)
}

func TestImportLightwellPackagesSelectsOrgs(t *testing.T) {
	store := &recordingStore{}
	require.NoError(t, importLightwellPackages(context.Background(), store, singleClient(&stubPulp{}), packageImportRequest{
		Ecosystems: []string{config.EcosystemMaven},
	}))
	assert.Equal(t, []string{config.LightwellOrg}, store.orgIDs)
	assert.Equal(t, []string{config.EcosystemMaven}, store.ecosystems)

	store = &recordingStore{}
	require.NoError(t, importLightwellPackages(context.Background(), store, singleClient(&stubPulp{}), packageImportRequest{
		Ecosystems: []string{config.EcosystemMaven, config.EcosystemPython},
		Repository: "java/validated",
		LoadDemo:   true,
	}))
	assert.Equal(t, []string{config.LightwellOrg, config.LightwellDemoOrg}, store.orgIDs)
	assert.Equal(t, "java/validated", store.repositoryName)
}

func TestImportLightwellPackagesContinuesAfterRepoError(t *testing.T) {
	bad := sampleMavenRepo()
	bad.Name = "broken"
	bad.RepositoryHref = ""
	good := sampleMavenRepo()
	good.Name = "kept"
	latest := "/versions/2/"
	good.LastImportRepositoryVersion = latest
	store := &recordingStore{
		repos:        []RepositoryToImport{bad, good},
		packageCount: 1, buildCount: 1, versionCount: 1,
	}
	pulp := &stubPulp{latest: &latest}
	err := importLightwellPackages(context.Background(), store, singleClient(pulp), packageImportRequest{
		Ecosystems: []string{config.EcosystemMaven},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "broken")
	assert.Equal(t, []string{"count"}, store.calls)
}

func TestImportLightwellPackagesUsesStoredDomain(t *testing.T) {
	latest := "/versions/1/"
	first := sampleMavenRepo()
	first.Domain = "lightwell"
	first.LastImportRepositoryVersion = latest
	second := sampleMavenRepo()
	second.Domain = "lightwell-demo"
	second.LastImportRepositoryVersion = latest
	var mu sync.Mutex
	var domains []string
	clients := &domainClients{newClient: func(domain string) (pulp_client.PackageClient, error) {
		mu.Lock()
		domains = append(domains, domain)
		mu.Unlock()
		return &stubPulp{latest: &latest}, nil
	}}
	store := &recordingStore{repos: []RepositoryToImport{first, second, first}}
	require.NoError(t, importLightwellPackages(context.Background(), store, clients, packageImportRequest{
		Ecosystems: []string{config.EcosystemMaven},
	}))
	assert.ElementsMatch(t, []string{"lightwell", "lightwell-demo"}, domains)
}

func sampleMavenRepo() RepositoryToImport {
	return RepositoryToImport{
		UUID:           uuid.New(),
		Name:           "java/validated",
		Ecosystem:      config.EcosystemMaven,
		RepositoryHref: "/api/pulp/lightwell/api/v3/repositories/maven/maven/abc/",
		Domain:         "lightwell",
		OrgID:          config.LightwellOrg,
		PackageCount:   1,
		BuildCount:     1,
		VersionCount:   1,
	}
}

func singleClient(client pulp_client.PackageClient) *domainClients {
	return &domainClients{newClient: func(string) (pulp_client.PackageClient, error) {
		return client, nil
	}}
}

type stubPulp struct {
	mu         sync.Mutex
	latest     *string
	latestErr  error
	flat       []pulp_client.MavenFlatPackage
	flatErr    error
	flatHrefs  []string
	metrics    pulp_client.MavenRepositoryMetrics
	metricsErr error
	newest     time.Time
	newestOK   bool
	newestErr  error
	python     func(pulp_client.PythonPackageContentFilters, func([]pulp_client.PythonPackageContent) error) error
	calls      []string
}

func (s *stubPulp) mark(name string) {
	s.mu.Lock()
	s.calls = append(s.calls, name)
	s.mu.Unlock()
}

func (s *stubPulp) GetLatestVersionHref(context.Context, string) (*string, error) {
	s.mark("latest")
	return s.latest, s.latestErr
}

func (s *stubPulp) ListMavenFlatPackages(_ context.Context, repoHref string) ([]pulp_client.MavenFlatPackage, error) {
	s.mu.Lock()
	s.calls = append(s.calls, "flat")
	s.flatHrefs = append(s.flatHrefs, repoHref)
	flat, err := s.flat, s.flatErr
	s.mu.Unlock()
	return flat, err
}

func (s *stubPulp) GetMavenRepositoryMetrics(context.Context, string) (pulp_client.MavenRepositoryMetrics, error) {
	s.mark("metrics")
	return s.metrics, s.metricsErr
}

func (s *stubPulp) GetMavenNewestPackageLastUpdated(context.Context, string) (time.Time, bool, error) {
	s.mark("newest")
	return s.newest, s.newestOK, s.newestErr
}

func (s *stubPulp) ListPythonPackageContent(_ context.Context, filters pulp_client.PythonPackageContentFilters, each func([]pulp_client.PythonPackageContent) error) error {
	s.mark("python")
	if s.python == nil {
		return fmt.Errorf("unexpected python content request")
	}
	return s.python(filters, each)
}

type recordingStore struct {
	mu             sync.Mutex
	repos          []RepositoryToImport
	orgIDs         []string
	ecosystems     []string
	repositoryName string
	maven          []PackageInput
	python         []PackageInput
	changes        []PackageInput
	removals       []VersionKey
	removedFiles   []FileKey
	syncErr        error
	packageCount   int32
	buildCount     int32
	versionCount   int32
	countErr       error
	countsUpdated  bool
	updatedPackage int32
	updatedBuild   int32
	updatedVersion int32
	token          string
	forceRequest   string
	calls          []string
}

func (s *recordingStore) mark(name string) {
	s.mu.Lock()
	s.calls = append(s.calls, name)
	s.mu.Unlock()
}

func (s *recordingStore) ListRepositoriesToImport(_ context.Context, orgIDs, ecosystems []string, name string) ([]RepositoryToImport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orgIDs = orgIDs
	s.ecosystems = ecosystems
	s.repositoryName = name
	return s.repos, nil
}

func (s *recordingStore) SyncMavenPackages(_ context.Context, _ uuid.UUID, pkgs []PackageInput) error {
	s.mark("sync")
	s.mu.Lock()
	s.maven = pkgs
	err := s.syncErr
	s.mu.Unlock()
	return err
}

func (s *recordingStore) SyncPythonPackages(_ context.Context, _ uuid.UUID, pkgs []PackageInput) error {
	s.mark("sync")
	s.mu.Lock()
	s.python = pkgs
	err := s.syncErr
	s.mu.Unlock()
	return err
}

func (s *recordingStore) ApplyPythonPackageChanges(_ context.Context, _ uuid.UUID, upserts []PackageInput, removals []VersionKey, removedFiles []FileKey) error {
	s.mark("changes")
	s.mu.Lock()
	s.changes = upserts
	s.removals = removals
	s.removedFiles = removedFiles
	err := s.syncErr
	s.mu.Unlock()
	return err
}

func (s *recordingStore) CountStoredContent(context.Context, uuid.UUID) (int32, int32, int32, error) {
	s.mark("count")
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.packageCount, s.buildCount, s.versionCount, s.countErr
}

func (s *recordingStore) UpdateRepositoryCounts(_ context.Context, _ uuid.UUID, packageCount, buildCount, versionCount int32) error {
	s.mark("counts")
	s.mu.Lock()
	s.countsUpdated = true
	s.updatedPackage = packageCount
	s.updatedBuild = buildCount
	s.updatedVersion = versionCount
	s.mu.Unlock()
	return nil
}

func (s *recordingStore) UpdateLastImportRepositoryVersion(_ context.Context, _ uuid.UUID, version, forceRequest string) error {
	s.mark("version")
	s.mu.Lock()
	s.token = version
	s.forceRequest = forceRequest
	s.mu.Unlock()
	return nil
}
