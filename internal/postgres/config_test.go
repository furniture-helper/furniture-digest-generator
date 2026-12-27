package postgres

import (
	"testing"
)

func TestConfigFromEnv(t *testing.T) {
	t.Setenv("PG_HOST", "db.example")
	t.Setenv("PG_PORT", "5432")
	t.Setenv("PG_DATABASE", "products")
	t.Setenv("PG_SCHEMA", "public")
	t.Setenv("RDS_IAM_USER", "digest_reader")
	t.Setenv("PGSSLROOTCERT", "rds-global-bundle.pem")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv() error = %v", err)
	}
	if cfg.Host != "db.example" || cfg.Port != 5432 || cfg.Database != "products" ||
		cfg.Schema != "public" || cfg.IAMUser != "digest_reader" ||
		cfg.SSLRootCert != "rds-global-bundle.pem" {
		t.Fatalf("ConfigFromEnv() = %+v, want values from environment", cfg)
	}
}

func TestConfigFromEnvRejectsInvalidPort(t *testing.T) {
	t.Setenv("PG_HOST", "db.example")
	t.Setenv("PG_PORT", "70000")
	t.Setenv("PG_DATABASE", "products")
	t.Setenv("PG_SCHEMA", "public")
	t.Setenv("RDS_IAM_USER", "digest_reader")
	t.Setenv("PGSSLROOTCERT", "rds-global-bundle.pem")

	if _, err := ConfigFromEnv(); err == nil {
		t.Fatal("ConfigFromEnv() error = nil, want invalid port error")
	}
}
