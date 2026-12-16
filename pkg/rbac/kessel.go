package rbac

import (
	"context"
	"fmt"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/kessel_client"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/rs/zerolog"
)

// KesselClientWrapper checks repository relations through Inventory.
type KesselClientWrapper struct {
	kesselClient kessel_client.KesselClient
}

// NewKesselClientWrapper builds the Inventory client from clients.kessel.
func NewKesselClientWrapper() (ClientWrapper, error) {
	kesselClient, err := kessel_client.NewKesselClient()
	if err != nil {
		return nil, fmt.Errorf("failed to create kessel client: %w", err)
	}
	return &KesselClientWrapper{kesselClient: kesselClient}, nil
}

// Allowed checks the repository relation for the caller's default workspace.
func (k *KesselClientWrapper) Allowed(ctx context.Context, resource Resource, verb Verb) (bool, error) {
	logger := zerolog.Ctx(ctx)
	id := identity.GetIdentity(ctx)
	if id.Identity.User == nil && id.Identity.ServiceAccount == nil {
		logger.Error().Msg("no user or service account identity found in context")
		return false, fmt.Errorf("no user or service account identity found in context")
	}
	workspaceID, _, err := k.kesselClient.GetDefaultWorkspaceID(ctx, id.Identity.OrgID)
	if err != nil {
		return false, fmt.Errorf("failed to get root workspace ID: %w", err)
	}
	permission := mapToKesselPermission(resource, verb)
	if verb == RbacVerbRead {
		return k.kesselClient.CheckRead(ctx, workspaceID, permission)
	}
	return k.kesselClient.CheckWrite(ctx, workspaceID, permission)
}

// mapToKesselPermission builds content_sources_repository_view and content_sources_repository_edit.
// Template relations are not mapped.
func mapToKesselPermission(resource Resource, verb Verb) string {
	if resource != ResourceRepositories {
		return ""
	}
	var action string
	switch verb {
	case RbacVerbRead:
		action = "view"
	case RbacVerbWrite:
		action = "edit"
	default:
		return ""
	}
	return fmt.Sprintf("content_sources_%s_%s", "repository", action)
}
