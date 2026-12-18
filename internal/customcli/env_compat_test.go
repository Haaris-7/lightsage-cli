package customcli

import (
	"bytes"
	"os"
	"testing"

	"github.com/lightsagehq/lightsage-cli/internal/config"
	"github.com/lightsagehq/lightsage-cli/internal/output"
	"github.com/stretchr/testify/require"
)

func clearAPIKeyEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		simpleCLIAPIKeyEnv,
		canonicalAPIKeyEnv,
		canonicalSimpleAPIKeyEnv,
	} {
		t.Setenv(key, "")
	}
}

func TestInstallEnvAliasesCopiesSimpleCLIAPIKey(t *testing.T) {
	clearAPIKeyEnv(t)
	t.Setenv(simpleCLIAPIKeyEnv, "simple-cli-secret")

	installEnvAliases()

	require.Equal(t, "simple-cli-secret", os.Getenv(canonicalAPIKeyEnv))
}

func TestInstallEnvAliasesKeepsCanonicalAPIKey(t *testing.T) {
	clearAPIKeyEnv(t)
	t.Setenv(simpleCLIAPIKeyEnv, "simple-cli-secret")
	t.Setenv(canonicalAPIKeyEnv, "canonical-secret")

	installEnvAliases()

	require.Equal(t, "canonical-secret", os.Getenv(canonicalAPIKeyEnv))
}

func TestInstallEnvAliasesCopiesLightsageAPIKey(t *testing.T) {
	clearAPIKeyEnv(t)
	t.Setenv(canonicalSimpleAPIKeyEnv, "lightsage-secret")

	installEnvAliases()

	require.Equal(t, "lightsage-secret", os.Getenv(canonicalAPIKeyEnv))
}

func TestLightsageAPIKeyEnvResolvesAsEnvCredential(t *testing.T) {
	clearAPIKeyEnv(t)
	t.Setenv(canonicalSimpleAPIKeyEnv, "lightsage-secret")
	config.Reset()
	output.ResetAgentMode()
	t.Cleanup(func() {
		config.Reset()
		output.ResetAgentMode()
	})

	root, err := NewRootCommand()
	require.NoError(t, err)

	var stdout bytes.Buffer
	root.SetOut(&stdout)
	root.SetArgs([]string{"whoami"})

	require.NoError(t, root.Execute())
	require.Contains(t, stdout.String(), "--lightsage-api-key-auth")
	require.Contains(t, stdout.String(), "[env")
}
