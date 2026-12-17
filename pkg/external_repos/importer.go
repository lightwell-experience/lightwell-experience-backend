package external_repos

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/pulp_client"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/db/store"
	"github.com/rs/zerolog/log"
)

//go:embed lightwell_repos.json
var lightwellFS embed.FS

//go:embed lightwell_demo_repos.json
var lightwellDemoFS embed.FS

// LightwellAllowlistEntry is one repository in the embedded allowlist.
type LightwellAllowlistEntry struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	BasePath    string `json:"base_path"`
	FeatureName string `json:"feature_name"`
	OsvPath     string `json:"osv_path"`
}

type repositoryStore interface {
	UpsertRepository(ctx context.Context, arg store.UpsertRepositoryParams) (store.Repository, error)
}

// LightwellRepoImporter loads the allowlists and writes one row per org and name.
type LightwellRepoImporter struct {
	store          repositoryStore
	pulpClient     pulp_client.Client
	demoPulpClient pulp_client.Client
}

// NewLightwellRepoImporter builds an importer. demoPulpClient is used for org -4.
func NewLightwellRepoImporter(store repositoryStore, pulpClient pulp_client.Client, demoPulpClient pulp_client.Client) LightwellRepoImporter {
	return LightwellRepoImporter{
		store:          store,
		pulpClient:     pulpClient,
		demoPulpClient: demoPulpClient,
	}
}

// LoadAndSave imports the prod allowlist into org -3.
// When options.load_lightwell_demo is true, it also imports the demo allowlist into org -4.
func (lri *LightwellRepoImporter) LoadAndSave(ctx context.Context) error {
	entries, err := LoadLightwellAllowlist()
	if err != nil {
		return fmt.Errorf("error loading lightwell allowlist: %w", err)
	}
	err = lri.importEntries(ctx, entries, lri.pulpClient, config.LightwellOrg)
	if err != nil {
		return err
	}

	if config.Get().Options.LoadLightwellDemo {
		if lri.demoPulpClient == nil {
			return fmt.Errorf("demo pulp client is not configured")
		}
		demoEntries, err := LoadLightwellDemoAllowlist()
		if err != nil {
			return fmt.Errorf("error loading lightwell demo allowlist: %w", err)
		}
		return lri.importEntries(ctx, demoEntries, lri.demoPulpClient, config.LightwellDemoOrg)
	}
	return nil
}

func (lri *LightwellRepoImporter) importEntries(ctx context.Context, entries []LightwellAllowlistEntry, pulpClient pulp_client.Client, orgID string) error {
	domain, ok := config.DomainForOrg(orgID)
	if !ok {
		return fmt.Errorf("no pulp domain for org %s", orgID)
	}
	for _, entry := range entries {
		// Skip repos named in options.lightwell_ignore_repos before looking up a distribution.
		// A repo that is not published in this environment must not fail the whole import.
		if IgnoredLightwellRepo(entry.Name) {
			log.Info().Str("name", entry.Name).Msg("Skipping ignored lightwell repository")
			continue
		}

		securityLevel, err := getSecurityLevel(entry.BasePath)
		if err != nil {
			log.Warn().Err(err).Str("name", entry.Name).Msg("Skipping lightwell repository with unparseable base path")
			continue
		}

		publishedDistURL := ""
		dist, err := pulpClient.FindGenericDistributionByBasePath(ctx, entry.BasePath)
		if err != nil {
			log.Warn().Err(err).Str("name", entry.Name).Msg("Error fetching distribution for lightwell repository")
		} else if dist != nil {
			publishedDistURL = dist.BaseURL
		}

		if publishedDistURL == "" {
			return fmt.Errorf("lightwell repo %q has no published distribution URL", entry.Name)
		}

		href, err := pulpClient.ResolveRepositoryFromBasePath(ctx, entry.BasePath)
		if err != nil {
			return fmt.Errorf("failed to resolve repository href for lightwell repository %q: %w", entry.Name, err)
		}
		if href == nil || *href == "" {
			return fmt.Errorf("lightwell repo %q has no repository href", entry.Name)
		}

		_, err = lri.store.UpsertRepository(ctx, store.UpsertRepositoryParams{
			RepositoryUuid:  uuid.New(),
			Name:            entry.Name,
			Ecosystem:       entry.Type,
			SecurityLevel:   securityLevel,
			RepositoryHref:  *href,
			BasePath:        entry.BasePath,
			DistributionUrl: publishedDistURL,
			Domain:          domain,
			OrgID:           orgID,
			FeatureName:     entry.FeatureName,
			OsvPath:         entry.OsvPath,
			Status:          config.RepositoryStatusValid,
		})
		if err != nil {
			return fmt.Errorf("failed to save lightwell repository %q: %w", entry.Name, err)
		}
	}
	return nil
}

// IgnoredLightwellRepo reports whether name is listed in options.lightwell_ignore_repos.
// Matching is exact, the same way the repository list API filters these names.
func IgnoredLightwellRepo(name string) bool {
	return slices.Contains(config.Get().Options.LightwellIgnoreRepos, name)
}

func getSecurityLevel(basePath string) (string, error) {
	parts := strings.SplitN(basePath, "/", 2)
	if len(parts) != 2 {
		return "", fmt.Errorf("expected format ecosystem/securitylevel, got %q", basePath)
	}
	return parts[1], nil
}

// LoadLightwellAllowlist reads the embedded prod allowlist.
func LoadLightwellAllowlist() ([]LightwellAllowlistEntry, error) {
	return loadAllowlist(lightwellFS, "lightwell_repos.json")
}

// LoadLightwellDemoAllowlist reads the embedded demo allowlist.
func LoadLightwellDemoAllowlist() ([]LightwellAllowlistEntry, error) {
	return loadAllowlist(lightwellDemoFS, "lightwell_demo_repos.json")
}

func loadAllowlist(fs embed.FS, name string) ([]LightwellAllowlistEntry, error) {
	contents, err := fs.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var entries []LightwellAllowlistEntry
	if err := json.Unmarshal(contents, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}
