// Package sourcetls builds the TLS configuration for every connection to the
// Source. It does what the mysql client does by default: without a CA file the
// connection is encrypted when the Source offers TLS and the certificate is not
// checked (PREFERRED); with a CA file TLS is required and the certificate chain
// is checked against that file, not the host name (VERIFY_CA).
package sourcetls

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"

	"github.com/go-sql-driver/mysql"
)

// Name is the name the TLS configuration is registered under for the driver.
const Name = "vdb"

// Config returns the TLS configuration for host. caFile is a PEM file, or
// empty to check nothing.
func Config(host, caFile string) (*tls.Config, error) {
	cfg := &tls.Config{
		ServerName:         host,
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: true, // with a CA file, VerifyConnection checks the chain
	}
	if caFile == "" {
		return cfg, nil
	}
	b, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("sourcetls: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(b) {
		return nil, fmt.Errorf("sourcetls: %s holds no certificate", caFile)
	}
	cfg.VerifyConnection = func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 {
			return errors.New("sourcetls: the Source sent no certificate")
		}
		inter := x509.NewCertPool()
		for _, c := range cs.PeerCertificates[1:] {
			inter.AddCert(c)
		}
		_, err := cs.PeerCertificates[0].Verify(x509.VerifyOptions{Roots: roots, Intermediates: inter})
		return err
	}
	return cfg, nil
}

// Register builds the configuration and registers it for go-sql-driver/mysql
// under Name. The same *tls.Config is returned for the login relay.
func Register(host, caFile string) (*tls.Config, error) {
	cfg, err := Config(host, caFile)
	if err != nil {
		return nil, err
	}
	if err := mysql.RegisterTLSConfig(Name, cfg); err != nil {
		return nil, fmt.Errorf("sourcetls: register: %w", err)
	}
	return cfg, nil
}
