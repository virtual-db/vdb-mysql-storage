package sourcetls_test

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/virtual-db/vdb-mysql-storage/internal/sourcetls"
)

// dial connects to a TLS server with a self-signed certificate using the
// Source configuration for another host name. ca gives the CA file's content
// from the server's certificate; nil sets no CA file.
func dial(t *testing.T, ca func(serverCert []byte) []byte) error {
	t.Helper()
	srv := httptest.NewTLSServer(nil)
	t.Cleanup(srv.Close)
	file := ""
	if ca != nil {
		file = filepath.Join(t.TempDir(), "ca.pem")
		if err := os.WriteFile(file, ca(srv.Certificate().Raw), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := sourcetls.Config("other-name", file)
	if err != nil {
		t.Fatal(err)
	}
	c, err := tls.Dial("tcp", srv.Listener.Addr().String(), cfg)
	if err == nil {
		c.Close()
	}
	return err
}

func TestWithoutCAChecksNothing(t *testing.T) {
	if err := dial(t, nil); err != nil {
		t.Fatal(err)
	}
}

func TestCAChecksChainNotHostName(t *testing.T) {
	own := func(der []byte) []byte { return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}) }
	if err := dial(t, own); err != nil {
		t.Fatal(err)
	}
}

func TestCARefusesAnotherIssuer(t *testing.T) {
	other := func([]byte) []byte {
		b, err := os.ReadFile("testdata/other-ca.pem")
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var unknown x509.UnknownAuthorityError
	if err := dial(t, other); !errors.As(err, &unknown) {
		t.Fatalf("want an unknown authority error, got %v", err)
	}
}
