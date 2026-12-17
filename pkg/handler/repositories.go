package handler

import (
	"context"
	"math"
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/api"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/clients/feature_service_client"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/db"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/db/store"
	ce "github.com/lightwell-experience/lightwell-experience-backend/pkg/errors"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/rbac"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"github.com/rs/zerolog/log"
)

type repositoryReader interface {
	ListRepositories(ctx context.Context, arg store.ListRepositoriesParams) ([]store.ListRepositoriesRow, error)
	CountRepositories(ctx context.Context, arg store.CountRepositoriesParams) (int64, error)
}

type repositoryHandler struct {
	reader      repositoryReader
	features    feature_service_client.FeatureServiceClient
	featuresSet bool
}

// RegisterRepositoryRoutes maps GET /repositories/ to the repositories read permission.
func RegisterRepositoryRoutes(engine *echo.Group) {
	addRepoRoute(engine, http.MethodGet, "/repositories/", repositoryHandler{}.listRepositories, rbac.RbacVerbRead)
}

// listRepositories godoc
// @Summary      List repositories
// @Description  List the shared Lightwell catalog. demo=true returns the demo catalog instead.
// @Tags         repositories
// @Produce      json
// @Param        offset       query  int     false  "Starting point for retrieving a subset of results. Default value: `0`."
// @Param        limit        query  int     false  "Number of items to include in response. Default value: `100`."
// @Param        search       query  string  false  "Search term to filter by name or distribution URL."
// @Param        name         query  string  false  "Filter by repository name."
// @Param        content_type query  string  false  "Filter by ecosystem (maven, python, npm)."
// @Param        sort_by      query  string  false  "Sort the response by name, ecosystem, or security_level. Append :desc for descending order."
// @Param        demo         query  bool    false  "Return the demo catalog instead of the shared catalog."
// @Success      200 {object} api.RepositoryCollectionResponse
// @Failure      400 {object} ce.ErrorResponse
// @Failure      401 {object} ce.ErrorResponse
// @Failure      500 {object} ce.ErrorResponse
// @Router       /repositories/ [get]
func (h repositoryHandler) listRepositories(c echo.Context) error {
	reader := h.reader
	if reader == nil {
		if db.Queries == nil {
			return ce.NewErrorResponse(http.StatusInternalServerError, "Error listing repositories", "database is not configured")
		}
		reader = db.Queries
	}
	features := h.features
	if !h.featuresSet {
		features = clients.FeatureService
	}

	pageData := parsePage(c)
	filters := parseRepositoryFilters(c)
	orgID := config.LightwellOrg
	if filters.Demo {
		orgID = config.LightwellDemoOrg
	}
	apply, entitled := entitledFeatures(c.Request().Context(), callerOrgID(c), features)
	column, desc := sortColumn(pageData.SortBy)
	params := store.ListRepositoriesParams{
		OrgID:             orgID,
		Name:              optionalString(filters.Name),
		Ecosystem:         optionalString(filters.ContentType),
		Search:            optionalString(filters.Search),
		IgnoredNames:      stringSlice(config.Get().Options.LightwellIgnoreRepos),
		ApplyEntitlements: apply,
		EntitledFeatures:  stringSlice(entitled),
		SortColumn:        column,
		SortDesc:          desc,
		PageLimit:         int32From(pageData.Limit),
		PageOffset:        int32From(pageData.Offset),
	}
	rows, err := reader.ListRepositories(c.Request().Context(), params)
	if err != nil {
		return ce.NewErrorResponse(http.StatusInternalServerError, "Error listing repositories", err.Error())
	}
	total, err := reader.CountRepositories(c.Request().Context(), store.CountRepositoriesParams{
		OrgID:             params.OrgID,
		Name:              params.Name,
		Ecosystem:         params.Ecosystem,
		Search:            params.Search,
		IgnoredNames:      params.IgnoredNames,
		ApplyEntitlements: params.ApplyEntitlements,
		EntitledFeatures:  params.EntitledFeatures,
	})
	if err != nil {
		return ce.NewErrorResponse(http.StatusInternalServerError, "Error listing repositories", err.Error())
	}

	repos := make([]api.RepositoryResponse, 0, len(rows))
	for _, row := range rows {
		repos = append(repos, api.RepositoryResponse{
			Ecosystem:      row.Ecosystem,
			SecurityLevel:  row.SecurityLevel,
			Name:           row.Name,
			RepositoryHref: row.RepositoryHref,
			UUID:           row.Uuid.String(),
		})
	}
	collection := &api.RepositoryCollectionResponse{Data: repos}
	setCollectionMetadata(collection, c, pageData, total)
	return c.JSON(http.StatusOK, collection)
}

func entitledFeatures(ctx context.Context, orgID string, fs feature_service_client.FeatureServiceClient) (bool, []string) {
	if fs == nil {
		return false, nil
	}
	names, err := fs.GetEntitledFeatures(ctx, orgID)
	if err != nil {
		log.Error().Err(err).Str("org_id", orgID).Msg("feature service entitlement lookup failed; hiding gated repositories")
		return true, []string{}
	}
	return true, names
}

func callerOrgID(c echo.Context) string {
	id := identity.GetIdentity(c.Request().Context())
	if id.Identity.Internal.OrgID != "" {
		return id.Identity.Internal.OrgID
	}
	return id.Identity.OrgID
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func stringSlice(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func int32From(value int) int32 {
	if value <= 0 {
		return 0
	}
	if value > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(value) //nolint:gosec // value is range-checked
}
