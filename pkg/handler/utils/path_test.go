package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRemovePrefixes(t *testing.T) {
	testCases := []struct {
		Name     string
		Given    string
		Expected Path
	}{
		{
			Name:     "v1.0 status",
			Given:    "/api/lightwell/v1.0/status",
			Expected: Path{"status"},
		},
		{
			Name:     "v1 ping",
			Given:    "/api/lightwell/v1/ping",
			Expected: Path{"ping"},
		},
		{
			Name:     "repositories",
			Given:    "/api/lightwell/v1.0/repositories/",
			Expected: Path{"repositories"},
		},
		{
			Name:     "version-only prefix is not stripped",
			Given:    "/api/v1.0/status",
			Expected: Path{},
		},
		{
			Name:     "lightwell-next prefix is not stripped",
			Given:    "/api/lightwell-next/v1.0/status",
			Expected: Path{},
		},
		{
			Name:     "plain ping",
			Given:    "/ping",
			Expected: Path{},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.Name, func(t *testing.T) {
			assert.Equal(t, testCase.Expected, NewPathWithString(testCase.Given).RemovePrefixes("lightwell"))
		})
	}
}

func TestStartWithResources(t *testing.T) {
	assert.True(t, Path{"ping"}.StartWithResources([]string{"ping"}))
	assert.False(t, Path{"status"}.StartWithResources([]string{"ping"}))
	assert.False(t, Path{}.StartWithResources([]string{"ping"}))
}
