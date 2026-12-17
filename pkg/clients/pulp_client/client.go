package pulp_client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/rs/zerolog/log"
)

// Distribution is the Pulp distribution fields this catalog reads.
type Distribution struct {
	Name       string
	BaseURL    string
	Repository string
}

// Client looks up Pulp distributions and repository hrefs.
type Client interface {
	FindGenericDistributionByBasePath(ctx context.Context, basePath string) (*Distribution, error)
	ResolveRepositoryFromBasePath(ctx context.Context, basePath string) (*string, error)
}

var errDistributionNotFound = errors.New("repository distribution not found")

type pulpClient struct {
	domain   string
	server   string
	username string
	password string
	http     *http.Client
}

// New builds a client for one Pulp domain. httpClient is the transport.
// A non-empty username selects basic auth. The caller omits the client certificate in that case.
func New(domain, server, username, password string, httpClient *http.Client) *pulpClient {
	return &pulpClient{
		domain:   domain,
		server:   strings.TrimRight(server, "/"),
		username: username,
		password: password,
		http:     httpClient,
	}
}

// NewConfigured builds a client from clients.pulp.
// A username selects basic auth and the client certificate is not sent.
// An empty username selects the Pulp client certificate.
func NewConfigured(domain string) (*pulpClient, error) {
	pulp := config.Get().Clients.Pulp
	if pulp.Server == "" {
		return nil, fmt.Errorf("pulp server is empty")
	}
	useClientCerts := pulp.Username == ""
	httpClient, err := config.GetHTTPClient(&config.PulpCertUser{}, useClientCerts)
	if err != nil {
		return nil, err
	}
	trustLocalPulp(&httpClient, pulp)
	return New(domain, pulp.Server, pulp.Username, pulp.Password, &httpClient), nil
}

// trustLocalPulp skips verification for the content-sources dev Pulp on localhost
// when no CA is configured. That certificate is private to the content-sources checkout.
// Any other host keeps the system or configured CA.
func trustLocalPulp(client *http.Client, pulp config.Pulp) {
	if pulp.CACert != "" || pulp.CACertPath != "" || client == nil || client.Transport == nil {
		return
	}
	parsed, err := url.Parse(pulp.Server)
	if err != nil || !localPulpHost(parsed.Hostname()) {
		return
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport.TLSClientConfig == nil {
		return
	}
	transport.TLSClientConfig.InsecureSkipVerify = true //nolint:gosec // G402: localhost content-sources Pulp uses a private CA
}

func localPulpHost(host string) bool {
	switch host {
	case "localhost", "127.0.0.1", "::1":
		return true
	default:
		return false
	}
}

func (p *pulpClient) FindGenericDistributionByBasePath(ctx context.Context, basePath string) (*Distribution, error) {
	query := url.Values{}
	query.Set("base_path", basePath)
	body, err := p.get(ctx, p.collectionPath("distributions"), query)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Results []struct {
			Name       *string `json:"name"`
			BaseURL    *string `json:"base_url"`
			Repository *string `json:"repository"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("error decoding distribution list: %w", err)
	}
	if len(parsed.Results) == 0 {
		return nil, nil
	}
	item := parsed.Results[0]
	dist := &Distribution{}
	if item.Name != nil {
		dist.Name = *item.Name
	}
	if item.BaseURL != nil {
		dist.BaseURL = *item.BaseURL
	}
	if item.Repository != nil {
		dist.Repository = *item.Repository
	}
	return dist, nil
}

// ResolveRepositoryFromBasePath returns distribution.repository.
// Some Lightwell Maven distributions point at a publication and leave repository empty.
// Those distributions use the same name as the repository, so the name is the fallback.
func (p *pulpClient) ResolveRepositoryFromBasePath(ctx context.Context, basePath string) (*string, error) {
	dist, err := p.FindGenericDistributionByBasePath(ctx, basePath)
	if err != nil {
		return nil, err
	}
	if dist == nil {
		return nil, errDistributionNotFound
	}

	repositoryHref := dist.Repository
	if repositoryHref == "" {
		repoHref, err := p.findRepositoryHrefByName(ctx, dist.Name)
		if err != nil {
			return nil, err
		}
		if repoHref == "" {
			return nil, nil
		}
		repositoryHref = repoHref
	}
	return &repositoryHref, nil
}

func (p *pulpClient) findRepositoryHrefByName(ctx context.Context, name string) (string, error) {
	query := url.Values{}
	query.Set("name", name)
	body, err := p.get(ctx, p.collectionPath("repositories"), query)
	if err != nil {
		return "", err
	}
	var parsed struct {
		Results []struct {
			PulpHref *string `json:"pulp_href"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("error decoding repository list: %w", err)
	}
	if len(parsed.Results) == 0 || parsed.Results[0].PulpHref == nil {
		return "", nil
	}
	return *parsed.Results[0].PulpHref, nil
}

func (p *pulpClient) collectionPath(collection string) string {
	return "/api/pulp/" + url.PathEscape(p.domain) + "/api/v3/" + collection + "/"
}

func (p *pulpClient) get(ctx context.Context, path string, query url.Values) ([]byte, error) {
	if p.http == nil {
		return nil, fmt.Errorf("pulp http client is nil")
	}
	endpoint := p.server + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Correlation-ID", correlationID(ctx))
	if p.username != "" {
		req.SetBasicAuth(p.username, p.password)
	}
	resp, err := p.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("error reading pulp response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("pulp %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return body, nil
}

func correlationID(ctx context.Context) string {
	value := ctx.Value(config.ContextRequestIDKey{})
	if text, ok := value.(string); ok && text != "" {
		return text
	}
	id := uuid.NewString()
	log.Debug().Str("correlation_id", id).Msg("creating correlation ID for pulp request")
	return id
}
