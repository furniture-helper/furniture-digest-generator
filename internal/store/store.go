package store

import (
	"context"
	"time"
)

type Favourite struct {
	UserID     string
	ProductURL string
}

type ProductDetails struct {
	URL             string     `json:"url"`
	ProductTitle    *string    `json:"product_title"`
	ProductPrice    *string    `json:"product_price"`
	LastPrice       *string    `json:"last_price"`
	LastInferredAt  *time.Time `json:"last_inferred_at"`
	ProductImageURL *string    `json:"product_image_url"`
	InStock         *bool      `json:"in_stock"`
}

type FavouritesReader interface {
	ListActive(ctx context.Context, frequency string) ([]Favourite, error)
}

type ProductReader interface {
	GetCurrentByURLs(ctx context.Context, urls []string, historyCutoff time.Time) ([]ProductDetails, error)
}
