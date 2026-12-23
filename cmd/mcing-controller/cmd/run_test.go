package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// metricsConfig returns the Config with the default metrics flags and the certificate path.
func metricsConfig(certPath string) Config {
	var config Config
	config.metricsAddr = ":8443"
	config.metricsCertPath = certPath
	config.metricsCertName = "tls.crt"
	config.metricsCertKey = "tls.key"
	return config
}

func TestNewMetricsOptions(t *testing.T) {
	t.Parallel()

	// Given: a directory with a certificate and a key
	dir := t.TempDir()
	for _, name := range []string{"tls.crt", "tls.key"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600))
	}

	for name, certPath := range map[string]string{"without a certificate": "", "with a certificate": dir} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// When: the options are built
			options, err := newMetricsOptions(metricsConfig(certPath))

			// Then: the endpoint serves HTTPS and filters the requests
			require.NoError(t, err)
			require.Equal(t, ":8443", options.BindAddress)
			require.True(t, options.SecureServing)
			require.NotNil(t, options.FilterProvider)
			require.Equal(t, certPath, options.CertDir)
			if certPath == "" {
				require.Empty(t, options.CertName)
				require.Empty(t, options.KeyName)
			} else {
				require.Equal(t, "tls.crt", options.CertName)
				require.Equal(t, "tls.key", options.KeyName)
			}
		})
	}
}

func TestNewMetricsOptionsMissingFile(t *testing.T) {
	t.Parallel()

	for _, missing := range []string{"tls.crt", "tls.key"} {
		t.Run(missing, func(t *testing.T) {
			t.Parallel()

			// Given: a directory without one of the files
			dir := t.TempDir()
			for _, name := range []string{"tls.crt", "tls.key"} {
				if name != missing {
					require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600))
				}
			}
			config := metricsConfig(dir)

			// When: the endpoint is enabled
			_, err := newMetricsOptions(config)

			// Then: it is an error
			require.ErrorIs(t, err, os.ErrNotExist)

			// When: the endpoint is disabled
			config.metricsAddr = "0"
			options, err := newMetricsOptions(config)

			// Then: the files are not needed
			require.NoError(t, err)
			require.Equal(t, "0", options.BindAddress)
		})
	}
}

func TestMetricsBindAddressDefault(t *testing.T) {
	t.Parallel()

	flag := NewRootCmd().Flags().Lookup("metrics-bind-address")
	require.NotNil(t, flag)
	require.Equal(t, ":8443", flag.DefValue)
}
