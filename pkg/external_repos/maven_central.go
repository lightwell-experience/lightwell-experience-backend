package external_repos

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const mavenCentralHTTPTimeout = 30 * time.Second

const mavenCentralBodyLimit = 2 << 20

var mavenCentralBaseURL = "https://repo.maven.apache.org/maven2"

var lightwellVersionSuffix = regexp.MustCompile(`\.rhlw-.*$`)

// mavenCentralMetadata is the POM text copied onto a Maven version row.
// Author is the organization name. AuthorEmail stays empty. Summary and
// Description are both the POM description.
type mavenCentralMetadata struct {
	ProjectURL  string
	License     string
	Summary     string
	Description string
	Author      string
	AuthorEmail string
}

type pomXML struct {
	XMLName      xml.Name `xml:"project"`
	Description  string   `xml:"description"`
	URL          string   `xml:"url"`
	Organization struct {
		Name string `xml:"name"`
	} `xml:"organization"`
	Parent struct {
		GroupID    string `xml:"groupId"`
		ArtifactID string `xml:"artifactId"`
		Version    string `xml:"version"`
	} `xml:"parent"`
	Licenses struct {
		License []struct {
			Name string `xml:"name"`
		} `xml:"license"`
	} `xml:"licenses"`
}

type mavenPomMetadata struct {
	Summary    *string
	License    *string
	ProjectURL *string
	Author     *string
}

func mavenGroupPath(groupID string) string {
	return strings.ReplaceAll(groupID, ".", "/")
}

func mavenCentralPomPath(groupID, artifactID, version string) string {
	groupPath := mavenGroupPath(groupID)
	return fmt.Sprintf("/%s/%s/%s/%s-%s.pom", groupPath, artifactID, version, artifactID, version)
}

func stripLightwellVersionSuffix(version string) string {
	return lightwellVersionSuffix.ReplaceAllString(version, "")
}

func isValidMavenCoordinate(value string) bool {
	return value != "" &&
		!strings.Contains(value, "..") &&
		!strings.ContainsAny(value, `/\@:`)
}

func fetchMavenPom(ctx context.Context, httpClient *http.Client, groupID, artifactID, version string) ([]byte, error) {
	if !isValidMavenCoordinate(groupID) || !isValidMavenCoordinate(artifactID) || !isValidMavenCoordinate(version) {
		return nil, fmt.Errorf("invalid maven coordinates")
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: mavenCentralHTTPTimeout}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mavenCentralBaseURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create POM request: %w", err)
	}
	req.URL.Path = strings.TrimSuffix(req.URL.Path, "/") + mavenCentralPomPath(groupID, artifactID, version)

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch POM: %w", err)
	}
	defer resp.Body.Close()

	pomURL := req.URL.String()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("POM not found: %s", pomURL)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d fetching POM: %s", resp.StatusCode, pomURL)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, mavenCentralBodyLimit))
	if err != nil {
		return nil, fmt.Errorf("failed to read POM body: %w", err)
	}
	return data, nil
}

func parsePom(data []byte) (mavenPomMetadata, error) {
	var pom pomXML
	if err := xml.Unmarshal(data, &pom); err != nil {
		return mavenPomMetadata{}, fmt.Errorf("failed to parse POM XML: %w", err)
	}
	metadata := mavenPomMetadata{}
	if description := strings.TrimSpace(pom.Description); description != "" {
		metadata.Summary = &description
	}
	if projectURL := strings.TrimSpace(pom.URL); projectURL != "" {
		metadata.ProjectURL = &projectURL
	}
	for _, lic := range pom.Licenses.License {
		if name := strings.TrimSpace(lic.Name); name != "" {
			metadata.License = &name
			break
		}
	}
	if author := strings.TrimSpace(pom.Organization.Name); author != "" {
		metadata.Author = &author
	}
	return metadata, nil
}

func fetchMavenCentralMetadata(ctx context.Context, httpClient *http.Client, groupID, artifactID, version string) (mavenPomMetadata, error) {
	upstreamVersion := stripLightwellVersionSuffix(version)
	data, err := fetchMavenPom(ctx, httpClient, groupID, artifactID, upstreamVersion)
	if err != nil {
		return mavenPomMetadata{}, err
	}
	metadata, err := parsePom(data)
	if err != nil {
		return mavenPomMetadata{}, err
	}
	if metadata.License == nil || metadata.Author == nil {
		var pom pomXML
		if xml.Unmarshal(data, &pom) == nil && pom.Parent.GroupID != "" && pom.Parent.ArtifactID != "" && pom.Parent.Version != "" {
			parentData, parentErr := fetchMavenPom(ctx, httpClient, pom.Parent.GroupID, pom.Parent.ArtifactID, pom.Parent.Version)
			if parentErr == nil {
				parentMetadata, parseErr := parsePom(parentData)
				if parseErr == nil {
					if metadata.License == nil {
						metadata.License = parentMetadata.License
					}
					if metadata.Author == nil {
						metadata.Author = parentMetadata.Author
					}
				}
			}
		}
	}
	return metadata, nil
}

func isMavenCentralNotFound(err error) bool {
	return err != nil && strings.Contains(err.Error(), "POM not found")
}

func loadMavenCentral(ctx context.Context, groupID, artifactID, version string) (mavenCentralMetadata, error) {
	metadata, err := fetchMavenCentralMetadata(ctx, nil, groupID, artifactID, version)
	if err != nil {
		return mavenCentralMetadata{}, err
	}
	description := ptrString(metadata.Summary)
	return mavenCentralMetadata{
		ProjectURL:  ptrString(metadata.ProjectURL),
		License:     ptrString(metadata.License),
		Summary:     description,
		Description: description,
		Author:      ptrString(metadata.Author),
	}, nil
}

func ptrString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
