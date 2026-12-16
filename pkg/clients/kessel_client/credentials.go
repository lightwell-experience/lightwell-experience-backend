package kessel_client

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/project-kessel/kessel-sdk-go/kessel/auth"
)

var (
	credentialsOnce sync.Once
	credentials     *auth.OAuth2ClientCredentials
	credentialsErr  error
)

var tokenHTTPClient = &http.Client{Timeout: 10 * time.Second}

// Credentials returns the service-account token source shared by Inventory and authenticated RBAC calls.
func Credentials() (*auth.OAuth2ClientCredentials, error) {
	credentialsOnce.Do(func() {
		a := config.Get().Clients.Kessel.Auth
		if a.ClientID == "" || a.ClientSecret == "" || a.OIDCIssuer == "" {
			credentialsErr = fmt.Errorf("service account credentials not configured: clients.kessel.auth client_id, client_secret and oidc_issuer are required")
			return
		}
		c := auth.NewOAuth2ClientCredentials(a.ClientID, a.ClientSecret, a.OIDCIssuer)
		credentials = &c
	})
	return credentials, credentialsErr
}

// RbacHTTPClient trusts the Clowder CA when it is set and adds the OIDC bearer token when the endpoint is authenticated.
func RbacHTTPClient(timeout time.Duration) (*http.Client, error) {
	clients := config.Get().Clients
	defaultTransport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, fmt.Errorf("http.DefaultTransport is not an *http.Transport")
	}
	transport := defaultTransport.Clone()
	if clients.RbacCACertPath != "" {
		pemBytes, err := os.ReadFile(clients.RbacCACertPath)
		if err != nil {
			return nil, fmt.Errorf("could not read rbac ca certificate: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pemBytes) {
			return nil, fmt.Errorf("no certificates found in rbac ca certificate %s", clients.RbacCACertPath)
		}
		transport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	var rt http.RoundTripper = transport
	if clients.RbacAuthenticated {
		rbacURL, err := url.Parse(clients.RbacBaseURL)
		if err != nil || rbacURL.Scheme != "https" || rbacURL.Host == "" {
			return nil, fmt.Errorf("rbac endpoint is authenticated but base url %q is not https", clients.RbacBaseURL)
		}
		if _, err := Credentials(); err != nil {
			return nil, fmt.Errorf("rbac endpoint is authenticated: %w", err)
		}
		rt = bearerTransport{base: transport}
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: rt,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, nil
}

type bearerTransport struct {
	base http.RoundTripper
}

func (t bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	token, err := gatewayToken(req)
	if err != nil {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, err
	}
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+token)
	return t.base.RoundTrip(req)
}

func gatewayToken(req *http.Request) (string, error) {
	creds, err := Credentials()
	if err != nil {
		return "", fmt.Errorf("rbac endpoint is authenticated: %w", err)
	}
	resp, err := creds.GetToken(req.Context(), auth.GetTokenOptions{HttpClient: tokenHTTPClient})
	if err != nil {
		return "", fmt.Errorf("rbac endpoint is authenticated, could not get token: %w", err)
	}
	if resp.AccessToken == "" {
		return "", fmt.Errorf("rbac endpoint is authenticated, token endpoint returned an empty token")
	}
	return resp.AccessToken, nil
}
