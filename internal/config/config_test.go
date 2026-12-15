package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
)

type testKeyring struct {
	values map[string]string
}

func (m *testKeyring) Get(service, key string) (string, error) {
	value, ok := m.values[service+"/"+key]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return value, nil
}

func (m *testKeyring) Set(service, key, value string) error {
	m.values[service+"/"+key] = value
	return nil
}

func (m *testKeyring) Delete(service, key string) error {
	lookup := service + "/" + key
	if _, ok := m.values[lookup]; !ok {
		return errors.New("not found")
	}
	delete(m.values, lookup)
	return nil
}

func TestInitLightsageReadsCanonicalConfig(t *testing.T) {
	homeDir := t.TempDir()
	t.Setenv("HOME", homeDir)
	configDir := filepath.Join(homeDir, ".config", "lightsage")
	require.NoError(t, os.MkdirAll(configDir, 0o700))
	require.NoError(t, os.WriteFile(
		filepath.Join(configDir, "config.yaml"),
		[]byte("security:\n  lightsage_api_key_auth: lightsage-secret\n"),
		0o600,
	))

	Reset()
	t.Cleanup(Reset)
	require.NoError(t, Init("lightsage", "CLI"))
	require.Equal(t, "lightsage-secret", GetConfig().Security.LightsageApiKeyAuth)
	require.Equal(t, filepath.Join(configDir, "config.yaml"), GetConfigPath())
}

func TestLightsageKeyringUsesCanonicalServiceAndKey(t *testing.T) {
	Reset()
	SetKeyringBackend(&testKeyring{values: map[string]string{
		"lightsage/lightsage-api-key-auth": "lightsage-secret",
	}})
	t.Cleanup(func() {
		Reset()
		ResetKeyring()
	})

	require.NoError(t, Init("lightsage", "CLI"))
	require.Equal(t, "lightsage-secret", GetKeyringValue("lightsage-api-key-auth"))
}
