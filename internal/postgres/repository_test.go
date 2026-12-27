package postgres

import (
	"context"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type fakeRepositoryPool struct {
	query string
	args  []any
	err   error
}

func (p *fakeRepositoryPool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, nil
}

func (p *fakeRepositoryPool) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	p.query = query
	p.args = args
	return pgconn.CommandTag{}, p.err
}

func TestRecordNotificationScheduledInsertsLedgerRow(t *testing.T) {
	pool := &fakeRepositoryPool{}
	repository := &Repository{pool: pool}
	const key = "07a2ff6f7d81ef0d06ad90888ca59879177bc8b0b8469e9f80786220c0d76576"
	scheduledAt := time.Date(2025, time.February, 3, 10, 30, 0, 0, time.FixedZone("UTC+2", 2*60*60))

	if err := repository.RecordNotificationScheduled(context.Background(), key, "user-1", "daily_digest", scheduledAt); err != nil {
		t.Fatalf("RecordNotificationScheduled() error = %v", err)
	}
	if !strings.Contains(pool.query, "INSERT INTO public.notifications_delivery_ledger") ||
		!strings.Contains(pool.query, "ON CONFLICT (idempotency_key) DO NOTHING") {
		t.Fatalf("query = %q, want conflict-safe ledger insert", pool.query)
	}
	if len(pool.args) != 4 {
		t.Fatalf("got %d query args, want 4", len(pool.args))
	}
	gotKey, ok := pool.args[0].([]byte)
	if !ok {
		t.Fatalf("idempotency_key argument type = %T, want []byte", pool.args[0])
	}
	wantKey, err := hex.DecodeString(key)
	if err != nil {
		t.Fatalf("decode expected test key: %v", err)
	}
	if string(gotKey) != string(wantKey) {
		t.Fatalf("idempotency_key argument = %x, want %x", gotKey, wantKey)
	}
	if pool.args[1] != "user-1" || pool.args[2] != "daily_digest" {
		t.Fatalf("user/type args = (%v, %v), want (user-1, daily_digest)", pool.args[1], pool.args[2])
	}
	gotScheduledAt, ok := pool.args[3].(time.Time)
	if !ok || !gotScheduledAt.Equal(scheduledAt.UTC()) {
		t.Fatalf("scheduled_at argument = %v, want %s", pool.args[3], scheduledAt.UTC())
	}
}

func TestRecordNotificationScheduledRejectsInvalidIdempotencyKey(t *testing.T) {
	for _, key := range []string{"not-hex", "abcd"} {
		t.Run(key, func(t *testing.T) {
			pool := &fakeRepositoryPool{}
			repository := &Repository{pool: pool}
			if err := repository.RecordNotificationScheduled(context.Background(), key, "user-1", "daily_digest", time.Now()); err == nil {
				t.Fatal("RecordNotificationScheduled() error = nil, want invalid key error")
			}
			if pool.query != "" {
				t.Fatalf("executed query for invalid key: %q", pool.query)
			}
		})
	}
}
