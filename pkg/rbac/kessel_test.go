package rbac

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRepositoryRelationNames(t *testing.T) {
	assert.Equal(t, "content_sources_repository_view", mapToKesselPermission(ResourceRepositories, RbacVerbRead))
	assert.Equal(t, "content_sources_repository_edit", mapToKesselPermission(ResourceRepositories, RbacVerbWrite))
	assert.Empty(t, mapToKesselPermission(Resource("templates"), RbacVerbRead))
	assert.Empty(t, mapToKesselPermission(ResourceRepositories, Verb("upload")))
}
