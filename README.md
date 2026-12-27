# Furniture digest generator

## PostgreSQL data access

The PostgreSQL data layer authenticates to Amazon RDS with IAM database authentication. Set these environment variables:

- `PG_HOST`
- `PG_PORT`
- `PG_DATABASE`
- `PG_SCHEMA`
- `RDS_IAM_USER`
- `PGSSLROOTCERT` (path to the Amazon RDS CA bundle)
- `DIGEST_FREQUENCY` (`daily`, `weekly`, or `monthly`, for the current run)
- `LOG_LEVEL` (`DEBUG`, `INFO`, or `ERROR`; defaults to `INFO`)
- `NOTIFICATIONS_QUEUE_ARN` (ARN of the standard SQS queue for digest messages)

The AWS SDK uses its standard credential chain (such as an ECS task role, EC2 instance profile, or web identity). SQS requests use the region from `NOTIFICATIONS_QUEUE_ARN`.

Each run requires `DIGEST_FREQUENCY`. The active-favourites query joins `public.digest_preferences` and filters by that frequency before returning favourites for product lookup; users with no preference row or a `none` preference are excluded.

For local runs, copy `.env.example` to `.env.local` and fill in the connection values. `main.go` loads `.env.local` when present, then records each user digest in `public.notifications_delivery_ledger` before sending one JSON SQS message per digest. The ledger key is the 32-byte value decoded from the digest's hexadecimal `idempotency_key`; `scheduled_at` is the UTC run timestamp used to build the digest. A duplicate ledger key leaves its existing row unchanged, and the digest is still enqueued. Each SQS message contains the digest data, an `idempotency_key` (lowercase hexadecimal SHA-256 of the compact JSON tuple `[user_id, frequency, UTC date]`, where the date is formatted as `YYYY-MM-DD`), and a `type` of `daily_digest`, `weekly_digest`, or `monthly_digest`. SQS appends messages rather than upserting; the downstream consumer can use the idempotency key when handling duplicate deliveries and owns notification delivery/status updates. Existing process environment variables take precedence.

For deployments, include or mount the Amazon RDS CA bundle and set `PGSSLROOTCERT` to its absolute filesystem path. TLS certificate and hostname verification remain enabled.

The script writes structured JSON workflow and failure logs to standard error. `LOG_LEVEL` is case-insensitive; `DEBUG` includes additional progress details, `INFO` is the default, and `ERROR` reports failures only. Unsupported values stop the run with an error.

Connections use TLS with server certificate verification. IAM authentication tokens are generated for each new connection; pooled sessions are recycled after 14 minutes, ahead of the token's 15-minute validity window.

The `store.FavouritesReader` interface lists active favourites for a requested digest frequency. The `store.ProductReader` interface retrieves current inferred product details and the most recent historical price recorded more than that frequency ago, for multiple URLs in one query; daily, weekly, and monthly use fixed 24-hour, 7-day, and 30-day intervals. `last_price` is JSON `null` when no qualifying history row or price exists. URLs with no matching current product row are omitted from the result. Database implementations are available in `internal/postgres`; numeric values are represented as decimal strings to preserve precision, and nullable product fields use pointers.
