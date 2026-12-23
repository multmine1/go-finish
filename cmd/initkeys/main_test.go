package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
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

func TestHashPassword(t *testing.T) {
	dir := t.TempDir()
	source, target := filepath.Join(dir, "input"), filepath.Join(dir, "hash")
	require.NoError(t, os.WriteFile(source, nil, 0600))
	require.ErrorContains(t, hashPassword(source, target), "AUTH_PASSWORD")
	for _, password := range []string{"first", "other"} {
		require.NoError(t, os.WriteFile(source, []byte(password), 0600))
		require.NoError(t, hashPassword(source, target))
		hash, err := os.ReadFile(target)
		require.NoError(t, err)
		require.NoError(t, bcrypt.CompareHashAndPassword(hash, []byte(password)))
	}
}
