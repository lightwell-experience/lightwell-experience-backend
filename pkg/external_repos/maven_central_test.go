package external_repos

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFetchMavenCentralMetadataResolvesParentLicense(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/commons-io/commons-io/2.9.0/commons-io-2.9.0.pom":
			_, _ = w.Write([]byte(`<?xml version="1.0"?>
<project>
  <parent>
    <groupId>org.apache.commons</groupId>
    <artifactId>commons-parent</artifactId>
    <version>52</version>
  </parent>
  <description>The Apache Commons IO library</description>
  <url>https://commons.apache.org/proper/commons-io/</url>
</project>`))
		case "/org/apache/commons/commons-parent/52/commons-parent-52.pom":
			_, _ = w.Write([]byte(`<?xml version="1.0"?>
<project>
  <organization><name>The Apache Software Foundation</name></organization>
  <licenses><license><name>Apache License, Version 2.0</name></license></licenses>
</project>`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	original := mavenCentralBaseURL
	mavenCentralBaseURL = server.URL
	t.Cleanup(func() { mavenCentralBaseURL = original })

	metadata, err := loadMavenCentral(context.Background(), "commons-io", "commons-io", "2.9.0.rhlw-00001")
	require.NoError(t, err)
	assert.Equal(t, "The Apache Commons IO library", metadata.Summary)
	assert.Equal(t, "The Apache Commons IO library", metadata.Description)
	assert.Equal(t, "https://commons.apache.org/proper/commons-io/", metadata.ProjectURL)
	assert.Equal(t, "Apache License, Version 2.0", metadata.License)
	assert.Equal(t, "The Apache Software Foundation", metadata.Author)
	assert.Empty(t, metadata.AuthorEmail)
}

func TestFetchMavenCentralMetadataNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)
	original := mavenCentralBaseURL
	mavenCentralBaseURL = server.URL
	t.Cleanup(func() { mavenCentralBaseURL = original })

	_, err := loadMavenCentral(context.Background(), "org.example", "missing", "1.0.0")
	require.Error(t, err)
	assert.True(t, isMavenCentralNotFound(err))
}

func TestFetchMavenCentralRejectsInvalidCoordinates(t *testing.T) {
	_, err := fetchMavenCentralMetadata(context.Background(), nil, "../../127.0.0.1", "commons-io", "1.0.0")
	assert.Error(t, err)
	assert.False(t, isMavenCentralNotFound(err))
	assert.False(t, isMavenCentralNotFound(nil))
	assert.False(t, isMavenCentralNotFound(fmt.Errorf("connection refused")))
}
