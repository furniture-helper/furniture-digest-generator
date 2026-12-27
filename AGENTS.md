# Service context

This service prepares product digests for a downstream notification service. It reads product favorites and current product data, then upserts a JSON digest into a processing queue. It does not send notifications itself.

## Digest workflow

1. Read the products on each user's favorite list.
2. For each favorited product, retrieve its current price and availability from the product data table.
3. Compile the user's product information into a JSON digest.
4. Upsert the digest into the queue for the notification service to process.

## Invariants

- The digest is based on the user's favorited products and the current price and availability data, not unrelated products or stale product values.
- The output passed to the queue is JSON.
- Persist the digest with an upsert; do not replace this with an unconditional insert.
- Keep notification delivery in the downstream notification service.

Database schemas, JSON fields, queue keys, and queue-processing semantics are not defined here. Follow the established project contracts when they are introduced; do not assume or invent those details.
