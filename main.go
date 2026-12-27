package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/joho/godotenv"

	"furniture-digest-generator/internal/logger"
	"furniture-digest-generator/internal/postgres"
)

func main() {
	if err := run(); err != nil {
		logger.Get().Error("digest run failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if err := godotenv.Load(".env.local"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load .env.local: %w", err)
	}
	if err := logger.InitFromEnv(); err != nil {
		return fmt.Errorf("configure logger: %w", err)
	}
	logger.Get().Info("starting digest run")

	frequency, err := digestFrequencyFromEnv()
	if err != nil {
		return fmt.Errorf("read digest frequency: %w", err)
	}
	lookback, err := digestFrequencyLookback(frequency)
	if err != nil {
		return fmt.Errorf("resolve digest frequency: %w", err)
	}
	queueARN, err := notificationsQueueARNFromEnv()
	if err != nil {
		return fmt.Errorf("read notifications queue ARN: %w", err)
	}

	cfg, err := postgres.ConfigFromEnv()
	if err != nil {
		return fmt.Errorf("read PostgreSQL configuration: %w", err)
	}

	ctx := context.Background()
	pool, err := postgres.NewPool(ctx, cfg)
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	defer pool.Close()

	repository, err := postgres.NewRepository(pool, cfg.Schema)
	if err != nil {
		return fmt.Errorf("create PostgreSQL repository: %w", err)
	}

	favourites, err := repository.ListActive(ctx, frequency)
	if err != nil {
		return fmt.Errorf("list active favourites: %w", err)
	}

	runDate := time.Now().UTC()
	urls := make([]string, 0, len(favourites))
	for _, favourite := range favourites {
		urls = append(urls, favourite.ProductURL)
	}
	products, err := repository.GetCurrentByURLs(ctx, urls, runDate.Add(-lookback))
	if err != nil {
		return fmt.Errorf("get current product details: %w", err)
	}

	logger.Get().Info("building user digests")
	result, err := buildUserDigests(favourites, products, frequency, runDate)
	if err != nil {
		return fmt.Errorf("build user digests: %w", err)
	}
	logger.Get().Debug("built user digests", "count", len(result))

	queue, err := newNotificationsQueue(ctx, queueARN)
	if err != nil {
		return fmt.Errorf("initialize notifications queue: %w", err)
	}
	if err := enqueueDigests(ctx, repository, queue, result, runDate); err != nil {
		return fmt.Errorf("publish user digests: %w", err)
	}
	logger.Get().Info("digest run completed", "count", len(result))
	return nil
}
