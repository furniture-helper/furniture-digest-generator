package postgres

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/rds/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"furniture-digest-generator/internal/logger"
)

const connectionMaxLifetime = 14 * time.Minute

func NewPool(ctx context.Context, cfg Config) (*pgxpool.Pool, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}

	logger.Get().Debug("loading AWS configuration for PostgreSQL")
	awsConfig, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("load AWS configuration: %w", err)
	}
	return NewPoolWithAWSConfig(ctx, cfg, awsConfig)
}

func NewPoolWithAWSConfig(ctx context.Context, cfg Config, awsConfig aws.Config) (*pgxpool.Pool, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	poolConfig, err := newPoolConfig(cfg, awsConfig)
	if err != nil {
		return nil, err
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("create PostgreSQL connection pool: %w", err)
	}
	logger.Get().Info("PostgreSQL connection pool created")
	return pool, nil
}

func newPoolConfig(cfg Config, awsConfig aws.Config) (*pgxpool.Config, error) {
	if awsConfig.Region == "" {
		return nil, fmt.Errorf("AWS region is required to generate RDS IAM authentication tokens")
	}
	if awsConfig.Credentials == nil {
		return nil, fmt.Errorf("AWS credentials provider is required to generate RDS IAM authentication tokens")
	}

	connectionURL := url.URL{
		Scheme: "postgres",
		Host:   net.JoinHostPort(cfg.Host, strconv.Itoa(int(cfg.Port))),
		Path:   "/" + cfg.Database,
		RawQuery: url.Values{
			"sslmode":     {"verify-full"},
			"sslrootcert": {cfg.SSLRootCert},
		}.Encode(),
	}
	poolConfig, err := pgxpool.ParseConfig(connectionURL.String())
	if err != nil {
		return nil, fmt.Errorf("parse PostgreSQL connection configuration: %w", err)
	}
	poolConfig.ConnConfig.Host = cfg.Host
	poolConfig.ConnConfig.Port = uint16(cfg.Port)
	poolConfig.ConnConfig.Database = cfg.Database
	poolConfig.ConnConfig.User = cfg.IAMUser
	poolConfig.ConnConfig.Password = ""
	poolConfig.MaxConnLifetime = connectionMaxLifetime

	endpoint := connectionURL.Host
	poolConfig.BeforeConnect = func(ctx context.Context, connConfig *pgx.ConnConfig) error {
		token, err := auth.BuildAuthToken(ctx, endpoint, awsConfig.Region, cfg.IAMUser, awsConfig.Credentials)
		if err != nil {
			return fmt.Errorf("generate RDS IAM authentication token: %w", err)
		}
		connConfig.Password = token
		return nil
	}

	return poolConfig, nil
}
