package config

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"os"
	"time"

	ce "github.com/lightwell-experience/lightwell-experience-backend/pkg/errors"
)

// CertUser is the client certificate material for an mTLS HTTP client.
type CertUser interface {
	ClientCert() string
	ClientKey() string
	CACert() string
	ClientCertPath() string
	ClientKeyPath() string
	CACertPath() string
}

// GetHTTPClient builds an mTLS client. configClientCerts requires a client certificate and key.
// An empty CA uses the system pool.
func GetHTTPClient(certUser CertUser, configClientCerts bool) (http.Client, error) {
	timeout := 90 * time.Second
	var cert, key []byte
	var err error

	if configClientCerts {
		cert, err = ReadCert(certUser)
		if err != nil {
			return http.Client{}, fmt.Errorf("failed to read client certificate: %w", err)
		}
		key, err = ReadKey(certUser)
		if err != nil {
			return http.Client{}, fmt.Errorf("failed to read client key: %w", err)
		}
	}

	caCert, err := ReadCACert(certUser)
	if err != nil {
		return http.Client{}, fmt.Errorf("failed to read client ca certificate: %w", err)
	}
	transport, err := getTransport(cert, key, caCert, timeout)
	if err != nil {
		return http.Client{}, fmt.Errorf("error creating http transport: %w", err)
	}
	return http.Client{Transport: transport, Timeout: timeout}, nil
}

// ReadCert returns the inline certificate or the file at ClientCertPath.
func ReadCert(certUser CertUser) ([]byte, error) {
	if certUser.ClientCert() != "" {
		return []byte(certUser.ClientCert()), nil
	}
	if certUser.ClientCertPath() == "" {
		return nil, nil
	}
	return os.ReadFile(certUser.ClientCertPath())
}

// ReadKey returns the inline key or the file at ClientKeyPath.
func ReadKey(certUser CertUser) ([]byte, error) {
	if certUser.ClientKey() != "" {
		return []byte(certUser.ClientKey()), nil
	}
	if certUser.ClientKeyPath() == "" {
		return nil, nil
	}
	return os.ReadFile(certUser.ClientKeyPath())
}

// ReadCACert returns the inline CA or the file at CACertPath.
func ReadCACert(certUser CertUser) ([]byte, error) {
	if certUser.CACert() != "" {
		return []byte(certUser.CACert()), nil
	}
	if certUser.CACertPath() == "" {
		return nil, nil
	}
	return os.ReadFile(certUser.CACertPath())
}

func getTransport(certBytes, keyBytes, caCertBytes []byte, timeout time.Duration) (*http.Transport, error) {
	transport := &http.Transport{ResponseHeaderTimeout: timeout}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if certBytes != nil && keyBytes != nil {
		cert, err := tls.X509KeyPair(certBytes, keyBytes)
		if err != nil {
			return nil, fmt.Errorf("could not load keypair: %w", err)
		}
		tlsConfig.Certificates = []tls.Certificate{cert}
	} else if certBytes != nil || keyBytes != nil {
		return nil, ce.ErrCertKeyNotFound
	}
	if caCertBytes != nil {
		pool, err := certPool(caCertBytes)
		if err != nil {
			return nil, err
		}
		tlsConfig.RootCAs = pool
	}
	transport.TLSClientConfig = tlsConfig
	return transport, nil
}

func certPool(caCert []byte) (*x509.CertPool, error) {
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caCert) {
		return nil, fmt.Errorf("could not parse ca cert")
	}
	return pool, nil
}

// FeatureServiceCertUser reads clients.feature_service certificate fields.
type FeatureServiceCertUser struct{}

func (c *FeatureServiceCertUser) ClientCert() string { return Get().Clients.FeatureService.ClientCert }
func (c *FeatureServiceCertUser) ClientKey() string  { return Get().Clients.FeatureService.ClientKey }
func (c *FeatureServiceCertUser) CACert() string     { return Get().Clients.FeatureService.CACert }
func (c *FeatureServiceCertUser) CACertPath() string {
	return Get().Clients.FeatureService.CACertPath
}
func (c *FeatureServiceCertUser) ClientCertPath() string {
	return Get().Clients.FeatureService.ClientCertPath
}
func (c *FeatureServiceCertUser) ClientKeyPath() string {
	return Get().Clients.FeatureService.ClientKeyPath
}

// TermsServiceCertUser reads clients.terms_service certificate fields.
type TermsServiceCertUser struct{}

func (c *TermsServiceCertUser) ClientCert() string { return Get().Clients.TermsService.ClientCert }
func (c *TermsServiceCertUser) ClientKey() string  { return Get().Clients.TermsService.ClientKey }
func (c *TermsServiceCertUser) CACert() string     { return Get().Clients.TermsService.CACert }
func (c *TermsServiceCertUser) CACertPath() string { return Get().Clients.TermsService.CACertPath }
func (c *TermsServiceCertUser) ClientCertPath() string {
	return Get().Clients.TermsService.ClientCertPath
}
func (c *TermsServiceCertUser) ClientKeyPath() string {
	return Get().Clients.TermsService.ClientKeyPath
}

// PulpCertUser reads clients.pulp certificate fields.
// Basic auth does not send this certificate. An empty username uses it.
type PulpCertUser struct{}

func (c *PulpCertUser) ClientCert() string     { return Get().Clients.Pulp.ClientCert }
func (c *PulpCertUser) ClientKey() string      { return Get().Clients.Pulp.ClientKey }
func (c *PulpCertUser) CACert() string         { return Get().Clients.Pulp.CACert }
func (c *PulpCertUser) CACertPath() string     { return Get().Clients.Pulp.CACertPath }
func (c *PulpCertUser) ClientCertPath() string { return Get().Clients.Pulp.ClientCertPath }
func (c *PulpCertUser) ClientKeyPath() string  { return Get().Clients.Pulp.ClientKeyPath }
