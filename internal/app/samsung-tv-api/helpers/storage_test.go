package helpers

import (
	"os"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func requirePrivateMode(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return // Windows does not report Unix permission bits.
	}
	info, err := os.Stat(configFilename)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestNewConfiguration(t *testing.T) {
	t.Chdir(t.TempDir())
	config, err := LoadConfiguration()
	require.NoError(t, err)
	require.Empty(t, config.Token)

	config.Token = "test-pairing-token"
	require.NoError(t, SaveConfiguration(&config))
	requirePrivateMode(t)

	saved, err := LoadConfiguration()
	require.NoError(t, err)
	require.Equal(t, config.Token, saved.Token)
}

func TestLegacyConfigurationPermissions(t *testing.T) {
	for _, operation := range []string{"load", "save"} {
		t.Run(operation, func(t *testing.T) {
			t.Chdir(t.TempDir())
			require.NoError(t, os.WriteFile(configFilename, []byte(`{"token":"existing-token"}`), 0o600))
			require.NoError(t, os.Chmod(configFilename, 0o274))

			want := "existing-token"
			if operation == "save" {
				want = "new-token"
				require.NoError(t, SaveConfiguration(&Config{Token: want}))
				requirePrivateMode(t)
			}
			saved, err := LoadConfiguration()
			require.NoError(t, err)
			require.Equal(t, want, saved.Token)
			requirePrivateMode(t)
		})
	}
}
