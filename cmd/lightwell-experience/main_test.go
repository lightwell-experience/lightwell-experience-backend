package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseArgs(t *testing.T) {
	mode, mock, err := parseArgs([]string{"lightwell-experience"})
	require.NoError(t, err)
	assert.Equal(t, modeAPI, mode)
	assert.False(t, mock)

	mode, mock, err = parseArgs([]string{"lightwell-experience", "api", "mock_rbac"})
	require.NoError(t, err)
	assert.Equal(t, modeAPI, mode)
	assert.True(t, mock)

	mode, mock, err = parseArgs([]string{"lightwell-experience", "mock_rbac", "task-worker"})
	require.NoError(t, err)
	assert.Equal(t, modeTaskWorker, mode)
	assert.True(t, mock)

	_, _, err = parseArgs([]string{"lightwell-experience", "api", "mock_rbac", "extra"})
	require.Error(t, err)
}
