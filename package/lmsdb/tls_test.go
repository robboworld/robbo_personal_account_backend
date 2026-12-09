package lmsdb

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

type testCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pem  []byte
}

// newTestCA makes a CA like MySQL's auto-generated one: a CN, no SAN.
func newTestCA(t *testing.T, cn string) testCA {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return testCA{cert: cert, key: key, pem: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})}
}

// serverCert: signed by ca, CN only — no IP or DNS name, as MySQL's server certificate.
func (ca testCA) serverCert(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(2),
		Subject:               pkix.Name{CommonName: "MySQL_Server_Auto_Generated_Server_Certificate"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// handshake dials a TLS server with the server certificate of serverCA, the client pinned to
// pinnedCA, over 127.0.0.1 (an IP the certificate does not name).
func handshake(t *testing.T, serverCA, pinnedCA testCA) error {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{serverCA.serverCert(t)}})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		_ = conn.(*tls.Conn).Handshake()
		_ = conn.Close()
	}()
	roots := x509.NewCertPool()
	roots.AddCert(pinnedCA.cert)
	conn, err := tls.Dial("tcp", ln.Addr().String(), pinnedCATLSConfig(roots))
	if err != nil {
		return err
	}
	return conn.Close()
}

func TestPinnedCAAcceptsItsServerWithoutHostName(t *testing.T) {
	ca := newTestCA(t, "MySQL_Server_Auto_Generated_CA_Certificate")
	if err := handshake(t, ca, ca); err != nil {
		t.Fatalf("server signed by the pinned CA rejected: %v", err)
	}
}

func TestPinnedCARejectsOtherServer(t *testing.T) {
	pinned := newTestCA(t, "MySQL_Server_Auto_Generated_CA_Certificate")
	other := newTestCA(t, "MySQL_Server_Auto_Generated_CA_Certificate")
	if err := handshake(t, other, pinned); err == nil {
		t.Fatal("server signed by another CA with the same name accepted")
	}
}

func writeCA(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMySQLConfigTLS(t *testing.T) {
	// "tls=false" in the password must not switch TLS off: the parsed DSN decides.
	const dsn = "lk_readonly:tls=false@tcp(203.0.113.10:3306)/openedx"
	caPath := writeCA(t, newTestCA(t, "ca").pem)

	cfg, err := mysqlConfig(dsn, "")
	if err != nil || cfg.TLS != nil {
		t.Fatalf("no CA: TLS = %v, err = %v; want plain DSN as before", cfg.TLS, err)
	}
	if !cfg.ParseTime || cfg.Passwd != "tls=false" || cfg.DBName != "openedx" {
		t.Fatalf("DSN defaults or password lost: parseTime=%v db=%q", cfg.ParseTime, cfg.DBName)
	}

	cfg, err = mysqlConfig(dsn, caPath)
	if err != nil || cfg.TLS == nil || cfg.TLS.VerifyPeerCertificate == nil {
		t.Fatalf("CA set: TLS = %v, err = %v; want the pinned config", cfg.TLS, err)
	}

	cfg, err = mysqlConfig(dsn+"?tls=false", caPath)
	if err != nil || cfg.TLS != nil {
		t.Fatalf("DSN tls=false: TLS = %v, err = %v; the DSN must win", cfg.TLS, err)
	}

	if _, err := mysqlConfig(dsn, filepath.Join(t.TempDir(), "missing.pem")); err == nil {
		t.Fatal("missing CA file: want an error, not plain text")
	}
	if _, err := mysqlConfig(dsn, writeCA(t, []byte("not a certificate"))); err == nil {
		t.Fatal("CA file without PEM: want an error, not plain text")
	}
}

// TestPinnedCAAgainstMySQL checks the pinned CA on a real MySQL server; it runs only with
// LMS_MYSQL_TLS_TEST_DSN (a user that can connect) and LMS_MYSQL_TLS_TEST_CA (the server's
// ca.pem). With REQUIRE SSL on that user the query also proves the connection is encrypted.
func TestPinnedCAAgainstMySQL(t *testing.T) {
	dsn, caPath := os.Getenv("LMS_MYSQL_TLS_TEST_DSN"), os.Getenv("LMS_MYSQL_TLS_TEST_CA")
	if dsn == "" || caPath == "" {
		t.Skip("LMS_MYSQL_TLS_TEST_DSN / LMS_MYSQL_TLS_TEST_CA not set")
	}
	cfg, err := mysqlConfig(dsn, caPath)
	if err != nil {
		t.Fatal(err)
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(connector)
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var name, version string
	if err := db.QueryRowContext(ctx, "SHOW SESSION STATUS LIKE 'Ssl_version'").Scan(&name, &version); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(version, "TLS") {
		t.Fatalf("Ssl_version = %q, want TLS", version)
	}
	t.Logf("connected over %s", version)
}
