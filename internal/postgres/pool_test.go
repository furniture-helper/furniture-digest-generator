package postgres

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"os"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
)

func TestPoolConfigRefreshesIAMTokenAndRecyclesConnections(t *testing.T) {
	rootCert := writeTestRootCert(t)
	cfg := Config{
		Host:        "db.example",
		Port:        5432,
		Database:    "products",
		Schema:      "public",
		IAMUser:     "digest_reader",
		SSLRootCert: rootCert,
	}
	awsConfig := aws.Config{
		Region:      "us-east-1",
		Credentials: credentials.NewStaticCredentialsProvider("access", "secret", ""),
	}

	poolConfig, err := newPoolConfig(cfg, awsConfig)
	if err != nil {
		t.Fatalf("newPoolConfig() error = %v", err)
	}
	if poolConfig.MaxConnLifetime != 14*time.Minute {
		t.Errorf("MaxConnLifetime = %s, want 14m", poolConfig.MaxConnLifetime)
	}
	if poolConfig.ConnConfig.TLSConfig.RootCAs == nil {
		t.Fatal("TLS RootCAs = nil, want configured root certificate")
	}
	if poolConfig.ConnConfig.TLSConfig.ServerName != cfg.Host {
		t.Errorf("TLS ServerName = %q, want %q", poolConfig.ConnConfig.TLSConfig.ServerName, cfg.Host)
	}

	connConfig := poolConfig.ConnConfig.Copy()
	if err := poolConfig.BeforeConnect(context.Background(), connConfig); err != nil {
		t.Fatalf("BeforeConnect() error = %v", err)
	}
	if connConfig.Password == "" {
		t.Error("BeforeConnect() left the IAM token empty")
	}
	if connConfig.Password == poolConfig.ConnConfig.Password {
		t.Error("BeforeConnect() did not set a fresh IAM token")
	}
}

func TestNewPoolRequiresAWSRegion(t *testing.T) {
	rootCert := writeTestRootCert(t)
	cfg := Config{
		Host:        "db.example",
		Port:        5432,
		Database:    "products",
		Schema:      "public",
		IAMUser:     "digest_reader",
		SSLRootCert: rootCert,
	}
	_, err := newPoolConfig(cfg, aws.Config{
		Credentials: credentials.NewStaticCredentialsProvider("access", "secret", ""),
	})
	if err == nil {
		t.Fatal("newPoolConfig() error = nil, want missing AWS region error")
	}
}

func writeTestRootCert(t *testing.T) string {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().Add(time.Hour),
		IsCA:         true,
		KeyUsage:     x509.KeyUsageCertSign,
	}
	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("CreateCertificate() error = %v", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	certPath := t.TempDir() + string(os.PathSeparator) + "root.pem"
	if err := os.WriteFile(certPath, certPEM, 0600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	return certPath
}
