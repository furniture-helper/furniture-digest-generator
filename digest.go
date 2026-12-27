package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"furniture-digest-generator/internal/store"
)

type userDigest struct {
	UserID         string                  `json:"user_id"`
	IdempotencyKey string                  `json:"idempotency_key"`
	Type           string                  `json:"type"`
	Favourites     []*store.ProductDetails `json:"favourites"`
}

func buildUserDigests(favourites []store.Favourite, products []store.ProductDetails, frequency string, date time.Time) ([]userDigest, error) {
	digestType, err := digestMessageType(frequency)
	if err != nil {
		return nil, err
	}

	productsByURL := make(map[string]*store.ProductDetails, len(products))
	for i := range products {
		product := products[i]
		productsByURL[product.URL] = &product
	}

	result := make([]userDigest, 0)
	userIndexes := make(map[string]int)
	for _, favourite := range favourites {
		index, exists := userIndexes[favourite.UserID]
		if !exists {
			key, err := idempotencyKey(favourite.UserID, frequency, date)
			if err != nil {
				return nil, fmt.Errorf("generate idempotency key for user %q: %w", favourite.UserID, err)
			}
			index = len(result)
			userIndexes[favourite.UserID] = index
			result = append(result, userDigest{
				UserID:         favourite.UserID,
				IdempotencyKey: key,
				Type:           digestType,
				Favourites:     make([]*store.ProductDetails, 0),
			})
		}

		result[index].Favourites = append(result[index].Favourites, productsByURL[favourite.ProductURL])
	}
	return result, nil
}

func idempotencyKey(userID, frequency string, date time.Time) (string, error) {
	tuple, err := json.Marshal([]string{userID, frequency, date.UTC().Format("2006-01-02")})
	if err != nil {
		return "", fmt.Errorf("encode idempotency key tuple: %w", err)
	}
	hash := sha256.Sum256(tuple)
	return hex.EncodeToString(hash[:]), nil
}
