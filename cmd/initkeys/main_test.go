package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCreateKeyPreservesExistingValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jwt")
	require.NoError(t, createKey(path))
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(before), 32)
	require.NoError(t, createKey(path))
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, before, after)
}

func TestCreateKeyRejectsEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "password")
	require.NoError(t, os.WriteFile(path, nil, 0600))
	require.ErrorContains(t, createKey(path), "empty secret file")
}
