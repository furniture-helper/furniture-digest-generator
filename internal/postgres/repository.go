package postgres

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"furniture-digest-generator/internal/logger"
	"furniture-digest-generator/internal/store"
)

type repositoryPool interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type Repository struct {
	pool            repositoryPool
	favouritesTable string
	productsTable   string
}

func NewRepository(pool *pgxpool.Pool, schema string) (*Repository, error) {
	if pool == nil {
		return nil, fmt.Errorf("PostgreSQL connection pool must not be nil")
	}
	if strings.TrimSpace(schema) == "" {
		return nil, fmt.Errorf("PostgreSQL schema must not be empty")
	}

	return &Repository{
		pool:            pool,
		favouritesTable: pgx.Identifier{schema, "favourites"}.Sanitize(),
		productsTable:   pgx.Identifier{schema, "page_inferred_labels"}.Sanitize(),
	}, nil
}

func (r *Repository) RecordNotificationScheduled(ctx context.Context, idempotencyKey, userID, notificationType string, scheduledAt time.Time) error {
	key, err := hex.DecodeString(idempotencyKey)
	if err != nil {
		return fmt.Errorf("decode notification idempotency key: %w", err)
	}
	if len(key) != 32 {
		return fmt.Errorf("notification idempotency key must decode to 32 bytes, got %d", len(key))
	}

	logger.Get().Debug("recording notification delivery ledger entry", "notification_type", notificationType)
	_, err = r.pool.Exec(ctx,
		`INSERT INTO public.notifications_delivery_ledger
		     (idempotency_key, user_id, notification_type, scheduled_at)
		 VALUES ($1, $2::uuid, $3, $4)
		 ON CONFLICT (idempotency_key) DO NOTHING`,
		key,
		userID,
		notificationType,
		scheduledAt.UTC(),
	)
	if err != nil {
		return fmt.Errorf("insert notifications delivery ledger row: %w", err)
	}
	return nil
}

func (r *Repository) ListActive(ctx context.Context, frequency string) ([]store.Favourite, error) {
	query := fmt.Sprintf(
		`SELECT f.user_id::text, f.product_url
		 FROM %s AS f
		 JOIN public.digest_preferences AS dp ON dp.user_id = f.user_id
		 WHERE f.deleted_at IS NULL AND dp.preference = $1
		 ORDER BY f.id`,
		r.favouritesTable,
	)
	rows, err := r.pool.Query(ctx, query, frequency)
	if err != nil {
		return nil, fmt.Errorf("query active favourites: %w", err)
	}
	defer rows.Close()

	logger.Get().Debug("reading active favourites")
	favourites := make([]store.Favourite, 0)
	for rows.Next() {
		var favourite store.Favourite
		if err := rows.Scan(
			&favourite.UserID,
			&favourite.ProductURL,
		); err != nil {
			return nil, fmt.Errorf("scan active favourite: %w", err)
		}
		favourites = append(favourites, favourite)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active favourites: %w", err)
	}
	logger.Get().Info("loaded active favourites", "count", len(favourites))
	return favourites, nil
}

func (r *Repository) GetCurrentByURLs(ctx context.Context, urls []string, historyCutoff time.Time) ([]store.ProductDetails, error) {
	if len(urls) == 0 {
		logger.Get().Debug("skipping current product lookup because no URLs were provided")
		return []store.ProductDetails{}, nil
	}

	logger.Get().Info("querying current product details", "url_count", len(urls))
	query := fmt.Sprintf(
		`SELECT p.url, p.product_title, p.product_price::text, history.last_price,
		        p.last_inferred_at, p.product_image_url, p.in_stock
		 FROM %s AS p
		 LEFT JOIN LATERAL (
		     SELECT price::text AS last_price
		     FROM public.product_price_history
		     WHERE url = p.url AND recorded_at < $2
		     ORDER BY recorded_at DESC
		     LIMIT 1
		 ) AS history ON true
		 WHERE p.url = ANY($1)
		 ORDER BY p.url`,
		r.productsTable,
	)

	rows, err := r.pool.Query(ctx, query, urls, historyCutoff)
	if err != nil {
		return nil, fmt.Errorf("query current product details: %w", err)
	}
	defer rows.Close()

	products := make([]store.ProductDetails, 0)
	for rows.Next() {
		var product store.ProductDetails
		var title, price, lastPrice, imageURL pgtype.Text
		var lastInferredAt pgtype.Timestamptz
		var inStock pgtype.Bool
		if err := rows.Scan(
			&product.URL,
			&title,
			&price,
			&lastPrice,
			&lastInferredAt,
			&imageURL,
			&inStock,
		); err != nil {
			return nil, fmt.Errorf("scan current product details: %w", err)
		}

		product.ProductTitle = textPointer(title)
		product.ProductPrice = textPointer(price)
		product.LastPrice = textPointer(lastPrice)
		product.ProductImageURL = textPointer(imageURL)
		product.LastInferredAt = timestampPointer(lastInferredAt)
		product.InStock = boolPointer(inStock)
		products = append(products, product)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate current product details: %w", err)
	}
	logger.Get().Info("loaded current product details", "count", len(products))
	return products, nil
}

func textPointer(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func timestampPointer(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	return &value.Time
}

func boolPointer(value pgtype.Bool) *bool {
	if !value.Valid {
		return nil
	}
	return &value.Bool
}

var (
	_ store.FavouritesReader = (*Repository)(nil)
	_ store.ProductReader    = (*Repository)(nil)
)
