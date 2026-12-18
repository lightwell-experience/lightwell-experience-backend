package external_repos

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/pulp_client"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/db"
	"github.com/rs/zerolog/log"
)

const importMaxConcurrentRepos = 10

// PackageImportOptions selects which repositories import-lightwell-packages reads.
type PackageImportOptions struct {
	Force      bool
	Ecosystem  string
	Repository string
}

// FileInput is one Python distribution file. RelativePath stays empty because
// the Pulp content API does not return a relative path.
type FileInput struct {
	Filename      string
	PackageType   string
	PythonVersion string
	SHA256        string
	Size          *int64
	RelativePath  string
}

// VersionInput is one stored build of a package.
type VersionInput struct {
	Version         string
	Release         string
	PublishedAt     string
	Purl            string
	UpstreamVersion string
	ProjectURL      string
	License         string
	Summary         string
	Description     string
	Author          string
	AuthorEmail     string
	Files           []FileInput
}

// PackageInput is one package and the versions to write.
type PackageInput struct {
	Name     string
	Group    string
	Versions []VersionInput
}

// VersionKey names one stored version.
type VersionKey struct {
	Group   string
	Name    string
	Version string
}

// FileKey names one distribution file of a stored version.
type FileKey struct {
	Group    string
	Name     string
	Version  string
	Filename string
}

// RepositoryToImport is a catalog row the package import walks.
type RepositoryToImport struct {
	UUID                        uuid.UUID
	Name                        string
	Ecosystem                   string
	RepositoryHref              string
	Domain                      string
	OrgID                       string
	LastImportRepositoryVersion string
	PackageImportForcedAt       string
	PackageCount                int32
	BuildCount                  int32
	VersionCount                int32
}

type packageStore interface {
	ListRepositoriesToImport(ctx context.Context, orgIDs, ecosystems []string, name string) ([]RepositoryToImport, error)
	SyncMavenPackages(ctx context.Context, repository uuid.UUID, pkgs []PackageInput) error
	SyncPythonPackages(ctx context.Context, repository uuid.UUID, pkgs []PackageInput) error
	ApplyPythonPackageChanges(ctx context.Context, repository uuid.UUID, upserts []PackageInput, removals []VersionKey, removedFiles []FileKey) error
	CountStoredContent(ctx context.Context, repository uuid.UUID) (packageCount, buildCount, versionCount int32, err error)
	UpdateRepositoryCounts(ctx context.Context, repository uuid.UUID, packageCount, buildCount, versionCount int32) error
	UpdateLastImportRepositoryVersion(ctx context.Context, repository uuid.UUID, version, forceRequest string) error
}

// RunPackageImport reads Maven and Python content from Pulp into the package tables.
// It does not import npm. An empty Pulp server is an error because this command was asked to import.
func RunPackageImport(ctx context.Context, opts PackageImportOptions) error {
	cfg := config.Get()
	if cfg.Clients.Pulp.Server == "" {
		return fmt.Errorf("pulp server is empty")
	}
	ecosystems, err := parseLightwellImportEcosystems(opts.Ecosystem)
	if err != nil {
		return err
	}
	forceRequest, err := lightwellPackageForceRequest()
	if err != nil {
		return err
	}
	if err := db.Connect(); err != nil {
		return err
	}
	defer db.Close()

	writer := NewPackageWriter(db.Pool, db.Queries)
	clients := &domainClients{newClient: func(domain string) (pulp_client.PackageClient, error) {
		return pulp_client.NewConfigured(domain)
	}}
	if err := importLightwellPackages(ctx, writer, clients, packageImportRequest{
		Force:        opts.Force,
		ForceRequest: forceRequest,
		Ecosystems:   ecosystems,
		Repository:   opts.Repository,
		LoadDemo:     cfg.Options.LoadLightwellDemo,
	}); err != nil {
		return err
	}
	log.Info().Msg("imported lightwell packages")
	return nil
}

type packageImportRequest struct {
	Force        bool
	ForceRequest string
	Ecosystems   []string
	Repository   string
	LoadDemo     bool
}

type domainClients struct {
	mu        sync.Mutex
	newClient func(domain string) (pulp_client.PackageClient, error)
	cache     map[string]pulp_client.PackageClient
}

func (d *domainClients) get(domain string) (pulp_client.PackageClient, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cache == nil {
		d.cache = map[string]pulp_client.PackageClient{}
	}
	if client, ok := d.cache[domain]; ok {
		return client, nil
	}
	client, err := d.newClient(domain)
	if err != nil {
		return nil, err
	}
	d.cache[domain] = client
	return client, nil
}

func parseLightwellImportEcosystems(ecosystem string) ([]string, error) {
	switch ecosystem {
	case "":
		return []string{config.EcosystemMaven, config.EcosystemPython}, nil
	case config.EcosystemMaven, config.EcosystemPython:
		return []string{ecosystem}, nil
	default:
		return nil, fmt.Errorf("invalid ecosystem %q: must be maven or python", ecosystem)
	}
}

func packageImportOrgIDs(loadDemo bool) []string {
	orgs := []string{config.LightwellOrg}
	if loadDemo {
		orgs = append(orgs, config.LightwellDemoOrg)
	}
	return orgs
}

func lightwellPackageForceRequest() (string, error) {
	raw := strings.TrimSpace(config.Get().Options.LightwellPackageImportForceAt)
	if raw == "" {
		return "", nil
	}
	if _, err := time.Parse(time.RFC3339, raw); err != nil {
		return "", fmt.Errorf("options.lightwell_package_import_force_at must be an RFC3339 timestamp or empty: %w", err)
	}
	return raw, nil
}

func importLightwellPackages(ctx context.Context, store packageStore, clients *domainClients, request packageImportRequest) error {
	if request.ForceRequest != "" {
		log.Info().Str("force_at", request.ForceRequest).Msg("Lightwell package import force request is set")
	}
	repos, err := store.ListRepositoriesToImport(ctx, packageImportOrgIDs(request.LoadDemo), request.Ecosystems, request.Repository)
	if err != nil {
		return fmt.Errorf("error listing lightwell repos: %w", err)
	}

	errsByIdx := make([]error, len(repos))
	var wg sync.WaitGroup
	sem := make(chan struct{}, importMaxConcurrentRepos)
	for i, repo := range repos {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, item RepositoryToImport) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := importRepo(ctx, store, clients, item, request.Force, request.ForceRequest); err != nil {
				log.Error().Err(err).Str("repo", item.Name).Msg("Failed to import lightwell packages, continuing")
				errsByIdx[idx] = fmt.Errorf("repo %s: %w", item.Name, err)
			}
		}(i, repo)
	}
	wg.Wait()

	var errs []error
	for _, err := range errsByIdx {
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func importRepo(ctx context.Context, store packageStore, clients *domainClients, repo RepositoryToImport, force bool, forceRequest string) error {
	switch repo.Ecosystem {
	case config.EcosystemMaven, config.EcosystemPython:
	default:
		log.Info().Str("repo", repo.Name).Str("ecosystem", repo.Ecosystem).Msg("skipping lightwell package import for unsupported ecosystem")
		return nil
	}
	if repo.RepositoryHref == "" {
		return fmt.Errorf("repository href is empty")
	}
	if repo.Domain == "" {
		return fmt.Errorf("repository domain is empty")
	}
	pulpClient, err := clients.get(repo.Domain)
	if err != nil {
		return err
	}

	currentVersion, err := pulpClient.GetLatestVersionHref(ctx, repo.RepositoryHref)
	if err != nil {
		return err
	}

	// stateToken is compared with LastImportRepositoryVersion and stored after an import.
	// For a versioned repository it is the latest version href. versionHref is passed to
	// the Python fetch. It is empty for an unversioned repository, which has no version.
	stateToken := currentVersion
	versionHref := ""
	if currentVersion != nil {
		versionHref = *currentVersion
	}
	if currentVersion != nil && *currentVersion == "" {
		if repo.Ecosystem != config.EcosystemMaven {
			log.Warn().Str("repo", repo.Name).Str("ecosystem", repo.Ecosystem).
				Msg("unversioned lightwell repo is only supported for maven, skipping")
			return saveStoredContentCounts(ctx, store, repo)
		}
		token, err := unversionedMavenStateToken(ctx, pulpClient, repo.RepositoryHref)
		if err != nil {
			return err
		}
		stateToken = &token
		versionHref = ""
	}

	requested := forceRequest != "" && repo.PackageImportForcedAt != forceRequest
	forced := force || requested
	if !shouldImport(stateToken, repo.LastImportRepositoryVersion, forced) {
		return saveStoredContentCounts(ctx, store, repo)
	}
	if err := syncRepoPackages(ctx, store, pulpClient, repo, versionHref, forced); err != nil {
		return err
	}
	if err := saveStoredContentCounts(ctx, store, repo); err != nil {
		return err
	}
	return store.UpdateLastImportRepositoryVersion(ctx, repo.UUID, *stateToken, forceRequest)
}

func syncRepoPackages(ctx context.Context, store packageStore, pulpClient pulp_client.PackageClient, repo RepositoryToImport, versionHref string, forced bool) error {
	if repo.Ecosystem == config.EcosystemPython {
		if base, ok := incrementalBaseVersion(repo.RepositoryHref, repo.LastImportRepositoryVersion, forced); ok {
			upserts, removals, removedFiles, err := fetchPythonPackageChanges(ctx, pulpClient, base, versionHref)
			if err == nil {
				log.Debug().Str("repo", repo.Name).Str("base_version", base).Str("version", versionHref).
					Int("upserted_packages", len(upserts)).Int("removed_versions", len(removals)).
					Msg("applying python package changes")
				return store.ApplyPythonPackageChanges(ctx, repo.UUID, upserts, removals, removedFiles)
			}
			log.Warn().Err(err).Str("repo", repo.Name).Str("base_version", base).
				Msg("failed to read python package changes, importing the full repository")
		}
	}

	switch repo.Ecosystem {
	case config.EcosystemMaven:
		rows, err := pulpClient.ListMavenFlatPackages(ctx, repo.RepositoryHref)
		if err != nil {
			return err
		}
		pkgs := mapMavenFlatPackages(rows, newMavenCentralLookup(ctx, loadMavenCentralMetadata))
		return store.SyncMavenPackages(ctx, repo.UUID, pkgs)
	case config.EcosystemPython:
		pkgs, err := fetchPythonPackages(ctx, pulpClient, versionHref)
		if err != nil {
			return err
		}
		return store.SyncPythonPackages(ctx, repo.UUID, pkgs)
	default:
		return nil
	}
}

func incrementalBaseVersion(repoHref, lastVersion string, forced bool) (string, bool) {
	if forced || lastVersion == "" || repoHref == "" || !strings.HasPrefix(lastVersion, repoHref) {
		return "", false
	}
	return lastVersion, true
}

func saveStoredContentCounts(ctx context.Context, store packageStore, repo RepositoryToImport) error {
	packageCount, buildCount, versionCount, err := store.CountStoredContent(ctx, repo.UUID)
	if err != nil {
		return err
	}
	if packageCount == repo.PackageCount && buildCount == repo.BuildCount && versionCount == repo.VersionCount {
		return nil
	}
	return store.UpdateRepositoryCounts(ctx, repo.UUID, packageCount, buildCount, versionCount)
}

func shouldImport(current *string, last string, force bool) bool {
	if current == nil {
		return false
	}
	if force {
		return true
	}
	return *current != last
}
