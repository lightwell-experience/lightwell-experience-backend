package external_repos

import (
	"context"
	"fmt"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/pulp_client"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/db"
	"github.com/rs/zerolog/log"
)

// ImportSkipped reports that repository import should exit without contacting Pulp or Postgres.
// An empty Pulp server or a disabled Lightwell feature keeps stage booting.
func ImportSkipped(cfg *config.Configuration) bool {
	return cfg.Clients.Pulp.Server == "" || !cfg.Features.Lightwell.Enabled
}

// RunImport loads the Lightwell allowlists. It no-ops when Pulp or the Lightwell feature is unset.
func RunImport(ctx context.Context) error {
	cfg := config.Get()
	if ImportSkipped(cfg) {
		log.Info().
			Bool("pulp_configured", cfg.Clients.Pulp.Server != "").
			Bool("lightwell_enabled", cfg.Features.Lightwell.Enabled).
			Msg("skipping lightwell repository import")
		return nil
	}

	prod, err := pulp_client.NewConfigured(config.LightwellDomainName)
	if err != nil {
		return fmt.Errorf("pulp client: %w", err)
	}
	var demo pulp_client.Client
	if cfg.Options.LoadLightwellDemo {
		demoClient, err := pulp_client.NewConfigured(config.LightwellDemoDomainName)
		if err != nil {
			return fmt.Errorf("demo pulp client: %w", err)
		}
		demo = demoClient
	}

	if err := db.Connect(); err != nil {
		return err
	}
	defer db.Close()

	importer := NewLightwellRepoImporter(db.Queries, prod, demo)
	if err := importer.LoadAndSave(ctx); err != nil {
		return fmt.Errorf("failed to import lightwell repos: %w", err)
	}
	log.Info().Msg("imported lightwell repositories")
	return nil
}
