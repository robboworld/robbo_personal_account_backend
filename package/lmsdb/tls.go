package lmsdb

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/spf13/viper"
)

// tlsCAPath is the PEM file of the CA that signed the LMS MySQL server certificate (env
// LMS_MYSQL_TLS_CA or lmsMysql.tlsCa). On a Tutor server it is MySQL's own auto-generated
// ca.pem from the data directory. Empty: no TLS unless the DSN sets tls= itself.
func tlsCAPath() string {
	return strings.TrimSpace(viper.GetString("lmsMysql.tlsCa"))
}

// mysqlConfig parses the DSN with the LK defaults. A DSN without its own tls= parameter gets
// TLS pinned to the CA in caPath. A CA that cannot be read is an error: the LK must not fall
// back to plain text when TLS was asked for.
func mysqlConfig(dsn, caPath string) (*mysql.Config, error) {
	cfg, err := mysql.ParseDSN(ensureParseTimeDSN(dsn))
	if err != nil {
		return nil, err
	}
	if caPath == "" || cfg.TLS != nil || cfg.TLSConfig != "" {
		return cfg, nil
	}
	pem, err := os.ReadFile(caPath)
	if err != nil {
		return nil, fmt.Errorf("lms mysql tls ca: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("lms mysql tls ca %s: no PEM certificate", caPath)
	}
	cfg.TLS = pinnedCATLSConfig(roots)
	return cfg, nil
}

// pinnedCATLSConfig accepts only a server certificate signed by roots. The host name is not
// checked: the DSN names the server by IP and MySQL's auto-generated certificate has no IP (no
// SAN at all). The CA's key never leaves the MySQL server, so pinning that CA pins the server.
func pinnedCATLSConfig(roots *x509.CertPool) *tls.Config {
	return &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: true, // replaced by VerifyPeerCertificate below
		VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			return verifyServerChain(rawCerts, roots)
		},
	}
}

func verifyServerChain(rawCerts [][]byte, roots *x509.CertPool) error {
	if len(rawCerts) == 0 {
		return errors.New("lms mysql tls: the server sent no certificate")
	}
	certs := make([]*x509.Certificate, 0, len(rawCerts))
	for _, der := range rawCerts {
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			return fmt.Errorf("lms mysql tls: %w", err)
		}
		certs = append(certs, cert)
	}
	intermediates := x509.NewCertPool()
	for _, cert := range certs[1:] {
		intermediates.AddCert(cert)
	}
	_, err := certs[0].Verify(x509.VerifyOptions{
		Roots:         roots,
		Intermediates: intermediates,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageAny},
	})
	if err != nil {
		return fmt.Errorf("lms mysql tls: %w", err)
	}
	return nil
}
