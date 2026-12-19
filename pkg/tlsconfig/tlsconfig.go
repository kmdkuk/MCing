// Package tlsconfig builds the mutual TLS configurations of the gRPC connection
// between mcing-controller and mcing-agent.
//
// Both sides read `tls.crt`, `tls.key` and `ca.crt` from a directory, which is
// a Secret volume written by cert-manager. The files are parsed again only when
// their contents change, so a renewed certificate is used without restarting
// the process. ServerConfig reads them on every TLS handshake. ClientConfig reads
// them when it is called, so call it for each new connection.
package tlsconfig

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// File names in a cert-manager Secret of type kubernetes.io/tls.
const (
	CertFileName = "tls.crt"
	KeyFileName  = "tls.key"
	CAFileName   = "ca.crt"
)

// Source reads a key pair and a CA bundle from a directory and caches the parsed result.
type Source struct {
	dir string

	mu      sync.Mutex
	rawCert []byte
	rawKey  []byte
	rawCA   []byte
	cert    *tls.Certificate
	pool    *x509.CertPool
}

// NewSource returns a Source that reads the files in dir.
// It loads them once, so a missing or invalid file is reported immediately.
func NewSource(dir string) (*Source, error) {
	s := &Source{dir: dir} //nolint:exhaustruct_v5 // the cache is filled by load
	if _, _, err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

// load returns the key pair and the CA pool, parsing the files again only if they changed.
func (s *Source) load() (*tls.Certificate, *x509.CertPool, error) {
	rawCert, err := os.ReadFile(filepath.Join(s.dir, CertFileName))
	if err != nil {
		return nil, nil, err
	}
	rawKey, err := os.ReadFile(filepath.Join(s.dir, KeyFileName))
	if err != nil {
		return nil, nil, err
	}
	rawCA, err := os.ReadFile(filepath.Join(s.dir, CAFileName))
	if err != nil {
		return nil, nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cert != nil && bytes.Equal(rawCert, s.rawCert) && bytes.Equal(rawKey, s.rawKey) &&
		bytes.Equal(rawCA, s.rawCA) {
		return s.cert, s.pool, nil
	}

	cert, err := tls.X509KeyPair(rawCert, rawKey)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to load key pair from %s: %w", s.dir, err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(rawCA) {
		return nil, nil, fmt.Errorf("no CA certificate found in %s", filepath.Join(s.dir, CAFileName))
	}

	s.rawCert, s.rawKey, s.rawCA = rawCert, rawKey, rawCA
	s.cert, s.pool = &cert, pool
	return s.cert, s.pool, nil
}

// ServerConfig returns a configuration for mcing-agent.
// It requires a client certificate that is signed by the CA in the directory
// and has the client auth extended key usage.
func (s *Source) ServerConfig() *tls.Config {
	return &tls.Config{ //nolint:exhaustruct_v5 // the rest is set per connection
		MinVersion: tls.VersionTLS13,
		GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
			cert, pool, err := s.load()
			if err != nil {
				return nil, err
			}
			return &tls.Config{ //nolint:exhaustruct_v5 // defaults are fine
				MinVersion:   tls.VersionTLS13,
				Certificates: []tls.Certificate{*cert},
				ClientCAs:    pool,
				ClientAuth:   tls.RequireAndVerifyClientCert,
			}, nil
		},
	}
}

// ClientConfig returns a configuration for mcing-controller to connect to the agent
// whose certificate has serverName in its DNS names.
// The configuration has the files as they are when it is called, and does not reload them.
// The controller calls it for every connection, because it connects to the agent at every sync.
func (s *Source) ClientConfig(serverName string) (*tls.Config, error) {
	if serverName == "" {
		return nil, errors.New("server name is empty")
	}
	cert, pool, err := s.load()
	if err != nil {
		return nil, err
	}
	return &tls.Config{ //nolint:exhaustruct_v5 // defaults are fine
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{*cert},
		RootCAs:      pool,
		ServerName:   serverName,
	}, nil
}
