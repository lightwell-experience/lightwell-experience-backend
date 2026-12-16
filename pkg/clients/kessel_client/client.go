package kessel_client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	url2 "net/url"
	"strings"
	"time"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/project-kessel/kessel-sdk-go/kessel/auth"
	"github.com/project-kessel/kessel-sdk-go/kessel/inventory/v1beta2"
	"github.com/redhatinsights/platform-go-middlewares/v2/identity"
	"google.golang.org/grpc"
)

// KesselClient checks repository relations for one org.
type KesselClient interface {
	GetDefaultWorkspaceID(ctx context.Context, orgID string) (string, int, error)
	CheckRead(ctx context.Context, workspaceID string, permission string) (bool, error)
	CheckWrite(ctx context.Context, workspaceID string, permission string) (bool, error)
}

type kesselClientImpl struct {
	timeout    time.Duration
	rbacClient *http.Client
}

// NewKesselClient returns an error when Inventory or its OIDC client is not configured.
func NewKesselClient() (KesselClient, error) {
	kesselConfig := config.Get().Clients.Kessel
	if kesselConfig.Server == "" {
		return nil, fmt.Errorf("kessel server is empty")
	}
	if kesselConfig.Auth.Enabled && (kesselConfig.Auth.ClientID == "" || kesselConfig.Auth.ClientSecret == "" || kesselConfig.Auth.OIDCIssuer == "") {
		return nil, fmt.Errorf("kessel authentication is enabled but not configured")
	}
	rbacClient, err := RbacHTTPClient(kesselConfig.Timeout)
	if err != nil {
		return nil, err
	}
	return &kesselClientImpl{timeout: kesselConfig.Timeout, rbacClient: rbacClient}, nil
}

type workspaceResponse struct {
	Data []workspace `json:"data"`
}

type workspace struct {
	ID string `json:"id"`
}

// GetDefaultWorkspaceID calls RBAC v2 on the RBAC host for the org default workspace.
func (k *kesselClientImpl) GetDefaultWorkspaceID(ctx context.Context, orgID string) (string, int, error) {
	statusCode := http.StatusInternalServerError
	rbacURL, err := rbacHost()
	if err != nil {
		return "", statusCode, fmt.Errorf("failed to get rbac url: %w", err)
	}
	endpoint := fmt.Sprintf("%s/api/rbac/v2/workspaces/?type=default&with_ancestry=true", rbacURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", statusCode, fmt.Errorf("error creating request: %w", err)
	}
	req.Header.Add("x-rh-rbac-org-id", orgID)
	if config.Get().Clients.Kessel.Auth.Enabled && !config.Get().Clients.RbacAuthenticated {
		token, tokenErr := k.token(ctx)
		if tokenErr != nil {
			return "", statusCode, fmt.Errorf("error getting auth token: %w", tokenErr)
		}
		req.Header.Add("authorization", fmt.Sprintf("Bearer %s", token))
	}

	resp, err := k.rbacClient.Do(req)
	if err != nil {
		return "", statusCode, fmt.Errorf("error during GET request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", statusCode, fmt.Errorf("error during read response body: %w", err)
	}
	if resp.StatusCode != 0 {
		statusCode = resp.StatusCode
	}
	if statusCode < 200 || statusCode >= 300 {
		return "", statusCode, fmt.Errorf("unexpected status code with body: %s", string(body))
	}
	var response workspaceResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return "", statusCode, fmt.Errorf("error unmarshalling response: %w", err)
	}
	if len(response.Data) != 1 {
		return "", statusCode, fmt.Errorf("unexpected number of default workspaces: %d", len(response.Data))
	}
	return response.Data[0].ID, statusCode, nil
}

// CheckRead calls Inventory Check for a view relation.
func (k *kesselClientImpl) CheckRead(ctx context.Context, workspaceID string, permission string) (bool, error) {
	return k.check(ctx, workspaceID, permission, true)
}

// CheckWrite calls Inventory CheckForUpdate for an edit relation.
func (k *kesselClientImpl) CheckWrite(ctx context.Context, workspaceID string, permission string) (bool, error) {
	return k.check(ctx, workspaceID, permission, false)
}

func (k *kesselClientImpl) check(ctx context.Context, workspaceID string, permission string, read bool) (bool, error) {
	reqCtx, cancel := context.WithTimeout(ctx, k.timeout)
	defer cancel()
	object, subject, err := requestObjects(ctx, workspaceID)
	if err != nil {
		return false, fmt.Errorf("error building reference objects: %w", err)
	}
	inventoryClient, conn, err := grpcConnection()
	if err != nil {
		return false, fmt.Errorf("error building inventory client: %w", err)
	}
	defer conn.Close()
	if read {
		resp, err := inventoryClient.Check(reqCtx, &v1beta2.CheckRequest{
			Object:   object,
			Relation: permission,
			Subject:  subject,
		})
		if err != nil {
			return false, fmt.Errorf("kessel permission check failed: %w", err)
		}
		return resp.GetAllowed() == v1beta2.Allowed_ALLOWED_TRUE, nil
	}
	resp, err := inventoryClient.CheckForUpdate(reqCtx, &v1beta2.CheckForUpdateRequest{
		Object:   object,
		Relation: permission,
		Subject:  subject,
	})
	if err != nil {
		return false, fmt.Errorf("kessel permission check failed: %w", err)
	}
	return resp.GetAllowed() == v1beta2.Allowed_ALLOWED_TRUE, nil
}

func requestObjects(ctx context.Context, workspaceID string) (*v1beta2.ResourceReference, *v1beta2.SubjectReference, error) {
	id := identity.GetIdentity(ctx)
	object := &v1beta2.ResourceReference{
		ResourceType: "workspace",
		ResourceId:   workspaceID,
		Reporter:     &v1beta2.ReporterReference{Type: "rbac"},
	}
	userID, err := extractUserID(id)
	if err != nil {
		return nil, nil, fmt.Errorf("error extracting user ID: %w", err)
	}
	subject := &v1beta2.SubjectReference{
		Resource: &v1beta2.ResourceReference{
			ResourceType: "principal",
			ResourceId:   fmt.Sprintf("redhat/%s", userID),
			Reporter:     &v1beta2.ReporterReference{Type: "rbac"},
		},
	}
	return object, subject, nil
}

func grpcConnection() (v1beta2.KesselInventoryServiceClient, *grpc.ClientConn, error) {
	kesselConfig := config.Get().Clients.Kessel
	server, ok := config.Get().Clients.KesselInventoryServer("")
	if !ok {
		return nil, nil, fmt.Errorf("kessel server is empty")
	}
	server = strings.TrimPrefix(server, "http://")
	clientBuilder := v1beta2.NewClientBuilder(server)
	if !kesselConfig.Auth.Enabled || kesselConfig.Auth.GrpcInsecure {
		clientBuilder = clientBuilder.Insecure()
	} else {
		oauthCredentials, err := Credentials()
		if err != nil {
			return nil, nil, err
		}
		clientBuilder = clientBuilder.OAuth2ClientAuthenticated(oauthCredentials, nil)
	}
	return clientBuilder.Build()
}

func (k *kesselClientImpl) token(ctx context.Context) (string, error) {
	if !config.Get().Clients.Kessel.Auth.Enabled {
		return "", fmt.Errorf("auth not enabled")
	}
	oauthCredentials, err := Credentials()
	if err != nil {
		return "", err
	}
	resp, err := oauthCredentials.GetToken(ctx, auth.GetTokenOptions{HttpClient: tokenHTTPClient})
	if err != nil {
		return "", fmt.Errorf("error getting token: %w", err)
	}
	return resp.AccessToken, nil
}

func extractUserID(id identity.XRHID) (string, error) {
	switch id.Identity.Type {
	case "User":
		if id.Identity.User == nil {
			return "", fmt.Errorf("user identity is empty")
		}
		return id.Identity.User.UserID, nil
	case "ServiceAccount":
		if id.Identity.ServiceAccount == nil {
			return "", fmt.Errorf("service account identity is empty")
		}
		return id.Identity.ServiceAccount.UserId, nil
	default:
		return "", fmt.Errorf("unknown identity type: %s", id.Identity.Type)
	}
}

func rbacHost() (string, error) {
	parsed, err := url2.ParseRequestURI(config.Get().Clients.RbacBaseURL)
	if err != nil {
		return "", fmt.Errorf("failed to parse rbac base url: %w", err)
	}
	return fmt.Sprintf("%s://%s", parsed.Scheme, parsed.Host), nil
}
