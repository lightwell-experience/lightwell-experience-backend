package terms_service_client

import (
	"testing"

	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/stretchr/testify/assert"
)

func TestNewTermsServiceClientDisabled(t *testing.T) {
	previous := config.LoadedConfig
	t.Cleanup(func() { config.LoadedConfig = previous })
	config.LoadedConfig = config.Configuration{Loaded: true}
	assert.Nil(t, NewTermsServiceClient())

	config.LoadedConfig.Clients.TermsService.Server = "https://terms.example"
	assert.Nil(t, NewTermsServiceClient())
}
