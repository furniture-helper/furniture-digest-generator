package main

import (
	"encoding/json"
	"testing"
	"time"

	"furniture-digest-generator/internal/store"
)

func TestDigestFrequencyFromEnv(t *testing.T) {
	for _, want := range []string{"daily", "weekly", "monthly"} {
		t.Run(want, func(t *testing.T) {
			t.Setenv("DIGEST_FREQUENCY", want)

			frequency, err := digestFrequencyFromEnv()
			if err != nil {
				t.Fatalf("digestFrequencyFromEnv() error = %v", err)
			}
			if frequency != want {
				t.Fatalf("digestFrequencyFromEnv() = %q, want %q", frequency, want)
			}
		})
	}
}

func TestDigestFrequencyFromEnvRejectsMissingAndInvalidValues(t *testing.T) {
	for _, frequency := range []string{"", "none", "yearly"} {
		t.Run(frequency, func(t *testing.T) {
			t.Setenv("DIGEST_FREQUENCY", frequency)
			if _, err := digestFrequencyFromEnv(); err == nil {
				t.Fatal("digestFrequencyFromEnv() error = nil, want validation error")
			}
		})
	}
}

func TestDigestFrequencyLookback(t *testing.T) {
	for _, test := range []struct {
		frequency string
		want      time.Duration
	}{
		{frequency: "daily", want: 24 * time.Hour},
		{frequency: "weekly", want: 7 * 24 * time.Hour},
		{frequency: "monthly", want: 30 * 24 * time.Hour},
	} {
		t.Run(test.frequency, func(t *testing.T) {
			got, err := digestFrequencyLookback(test.frequency)
			if err != nil {
				t.Fatalf("digestFrequencyLookback() error = %v", err)
			}
			if got != test.want {
				t.Fatalf("digestFrequencyLookback() = %s, want %s", got, test.want)
			}
		})
	}

	if _, err := digestFrequencyLookback("yearly"); err == nil {
		t.Fatal("digestFrequencyLookback() error = nil, want unsupported frequency error")
	}
}

func TestDigestMessageType(t *testing.T) {
	for _, test := range []struct {
		frequency string
		want      string
	}{
		{frequency: "daily", want: "daily_digest"},
		{frequency: "weekly", want: "weekly_digest"},
		{frequency: "monthly", want: "monthly_digest"},
	} {
		t.Run(test.frequency, func(t *testing.T) {
			got, err := digestMessageType(test.frequency)
			if err != nil {
				t.Fatalf("digestMessageType() error = %v", err)
			}
			if got != test.want {
				t.Fatalf("digestMessageType() = %q, want %q", got, test.want)
			}
		})
	}

	if _, err := digestMessageType("yearly"); err == nil {
		t.Fatal("digestMessageType() error = nil, want unsupported frequency error")
	}
}

func TestBuildUserDigestsGroupsFavouritesByUser(t *testing.T) {
	firstTitle := "Chair"
	secondTitle := "Table"
	firstLastPrice := "129.95"
	favourites := []store.Favourite{
		{UserID: "user-1", ProductURL: "chair-url"},
		{UserID: "user-2", ProductURL: "table-url"},
		{UserID: "user-1", ProductURL: "missing-url"},
	}
	products := []store.ProductDetails{
		{URL: "chair-url", ProductTitle: &firstTitle, LastPrice: &firstLastPrice},
		{URL: "table-url", ProductTitle: &secondTitle},
	}

	runDate := time.Date(2025, time.February, 3, 0, 0, 0, 0, time.UTC)
	result, err := buildUserDigests(favourites, products, "daily", runDate)
	if err != nil {
		t.Fatalf("buildUserDigests() error = %v", err)
	}
	if len(result) != 2 {
		t.Fatalf("got %d user digests, want 2", len(result))
	}
	if result[0].UserID != "user-1" || len(result[0].Favourites) != 2 {
		t.Fatalf("unexpected first user digest: %+v", result[0])
	}
	if result[0].IdempotencyKey != "07a2ff6f7d81ef0d06ad90888ca59879177bc8b0b8469e9f80786220c0d76576" {
		t.Fatalf("first idempotency key = %q, want SHA-256 of user-1/daily/2025-02-03", result[0].IdempotencyKey)
	}
	firstProduct := result[0].Favourites[0]
	if firstProduct == nil || firstProduct.ProductTitle == nil || *firstProduct.ProductTitle != firstTitle {
		var got *string
		if firstProduct != nil {
			got = firstProduct.ProductTitle
		}
		t.Fatalf("first favourite product title = %v, want %q", got, firstTitle)
	}
	if result[0].Favourites[1] != nil {
		t.Fatalf("missing product details = %+v, want nil", result[0].Favourites[1])
	}
	if result[1].UserID != "user-2" || len(result[1].Favourites) != 1 {
		t.Fatalf("unexpected second user digest: %+v", result[1])
	}
	if result[1].IdempotencyKey != "96716c9c8699753a742ae44c0172f571a9a5b650910a83e36c1c0619c20b0d0a" {
		t.Fatalf("second idempotency key = %q, want SHA-256 of user-2/daily/2025-02-03", result[1].IdempotencyKey)
	}

	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	const want = `[{"user_id":"user-1","idempotency_key":"07a2ff6f7d81ef0d06ad90888ca59879177bc8b0b8469e9f80786220c0d76576","type":"daily_digest","favourites":[{"url":"chair-url","product_title":"Chair","product_price":null,"last_price":"129.95","last_inferred_at":null,"product_image_url":null,"in_stock":null},null]},{"user_id":"user-2","idempotency_key":"96716c9c8699753a742ae44c0172f571a9a5b650910a83e36c1c0619c20b0d0a","type":"daily_digest","favourites":[{"url":"table-url","product_title":"Table","product_price":null,"last_price":null,"last_inferred_at":null,"product_image_url":null,"in_stock":null}]}]`
	if string(encoded) != want {
		t.Fatalf("JSON result = %s, want %s", encoded, want)
	}
}

func TestIdempotencyKeyUsesUTCDate(t *testing.T) {
	date := time.Date(2025, time.February, 4, 1, 0, 0, 0, time.FixedZone("UTC+2", 2*60*60))

	got, err := idempotencyKey("user-1", "daily", date)
	if err != nil {
		t.Fatalf("idempotencyKey() error = %v", err)
	}
	const want = "07a2ff6f7d81ef0d06ad90888ca59879177bc8b0b8469e9f80786220c0d76576"
	if got != want {
		t.Fatalf("idempotencyKey() = %q, want %q", got, want)
	}
}
