package postgres

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Host        string
	Port        uint16
	Database    string
	Schema      string
	IAMUser     string
	SSLRootCert string
}

func ConfigFromEnv() (Config, error) {
	host, err := requiredEnv("PG_HOST")
	if err != nil {
		return Config{}, err
	}

	portValue, err := requiredEnv("PG_PORT")
	if err != nil {
		return Config{}, err
	}
	port, err := strconv.Atoi(portValue)
	if err != nil || port < 1 || port > 65535 {
		return Config{}, fmt.Errorf("PG_PORT must be an integer between 1 and 65535")
	}

	database, err := requiredEnv("PG_DATABASE")
	if err != nil {
		return Config{}, err
	}
	schema, err := requiredEnv("PG_SCHEMA")
	if err != nil {
		return Config{}, err
	}
	iamUser, err := requiredEnv("RDS_IAM_USER")
	if err != nil {
		return Config{}, err
	}
	sslRootCert, err := requiredEnv("PGSSLROOTCERT")
	if err != nil {
		return Config{}, err
	}

	return Config{
		Host:        host,
		Port:        uint16(port),
		Database:    database,
		Schema:      schema,
		IAMUser:     iamUser,
		SSLRootCert: sslRootCert,
	}, nil
}

func (c Config) validate() error {
	if strings.TrimSpace(c.Host) == "" {
		return fmt.Errorf("PG_HOST must not be empty")
	}
	if c.Port == 0 {
		return fmt.Errorf("PG_PORT must be between 1 and 65535")
	}
	if strings.TrimSpace(c.Database) == "" {
		return fmt.Errorf("PG_DATABASE must not be empty")
	}
	if strings.TrimSpace(c.Schema) == "" {
		return fmt.Errorf("PG_SCHEMA must not be empty")
	}
	if strings.TrimSpace(c.IAMUser) == "" {
		return fmt.Errorf("RDS_IAM_USER must not be empty")
	}
	if strings.TrimSpace(c.SSLRootCert) == "" {
		return fmt.Errorf("PGSSLROOTCERT must not be empty")
	}
	return nil
}

func requiredEnv(key string) (string, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return "", fmt.Errorf("%s must be set", key)
	}
	return value, nil
}
