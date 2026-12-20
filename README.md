# Way of working

This repository is read-only, click on "Use this template" => "Create a new repository" and work on your copy just as you would on a live one. \
Please make sure the first commit on your repo is the fresh copy of the original repository, please start your work from the second commit only. \
Once you are satisfied with your work, please send your public repository url to the hiring manager.

# Hiring instructions

Please refer to [these instructions](INSTRUCTIONS.md).

# Ads API

See the [OpenAPI contract](ads/internal/cmd/ads-api/specs/openapi.yaml) for payloads, filters and status codes.

## Interactive API documentation

From the repository root, start Ads, Users and PostgreSQL 16 with ports 8080, 8081 and 5432 available.

```sh
docker compose up -d --build --wait
```

Open [Swagger UI](http://localhost:8080/swagger/) and select **Try it out** then **Execute**. The API serves the [OpenAPI contract](http://localhost:8080/openapi.yaml) and UI assets locally.

For writes, click **Authorize** and paste the UUID alone, without `Bearer`. Reloading the page clears it.

| Seed user | Authorization |
| --- | --- |
| alice | `00000000-0000-0000-0000-000000000001` |
| bob | `00000000-0000-0000-0000-000000000002` |

Create an ad before testing deletion. For imports, run the example twice with `Idempotency-Key` set to `import-demo-001` to replay the same IDs.

Compose enables Swagger by default. Set `SWAGGER_ENABLED=false` in your shell and run `docker compose up -d --wait` to hide both the UI and the contract. Set it to `true` and rerun the command to enable them. Outside Compose, documentation is disabled by default.

## Database setup

The database image runs the numbered SQL files only on first initialization. The seed contains 100 ads. Ad 1 belongs to `bob`.

**Upgrade an existing template database** before starting the new API. Pause writes, back up the database and apply only missing migrations, once in order. For a Compose database that already has 001 and 002, run the following with the database service running.

```sh
docker compose exec -T ads-database sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1 -1 \
  -f /docker-entrypoint-initdb.d/003_ad_imports.sql \
  -f /docker-entrypoint-initdb.d/004_manual_publications.sql'
```

## Write examples

The template trusts one hyphenated UUID in `Authorization`. It validates the UUID format and normalizes case, but does not verify the caller's identity. Use this mechanism only in a trusted environment.

```sh
base=http://localhost:8080
owner=00000000-0000-0000-0000-000000000001
ad='{"title":"Bike","price_cents":12000,"photo_url":"https://example.com/bike.jpg"}'
curl -i -H "Authorization: $owner" -H 'Content-Type: application/json' -d "$ad" "$base/ads"

# Run twice to replay the same ordered IDs.
curl -i -H "Authorization: $owner" -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: bikes-001' -d "{\"ads\":[$ad,$ad]}" "$base/ads/import"

# Use the ID returned by the manual creation (101 on a fresh database).
curl -i -X DELETE -H "Authorization: $owner" "$base/ads/101"
```

Send one UTF-8 JSON object with no unknown fields. Title and photo URL must be nonblank and contain no NUL characters. Prices are required, nonnegative integer euro cents, including zero for free items. Manual bodies are limited to 64 KiB. Imports accept 0–100 items and at most 1 MiB.

## Guarantees and trade-offs

- **Manual creation** allows five successful publications per owner in `(now - 24 hours, now]`. A transaction-scoped PostgreSQL advisory lock serializes each owner's writes across instances. A separate READ COMMITTED query sees the previous commit. The database clock is read after locking. The ad and its publication event commit together. A sixth request returns 429 with `Retry-After` in seconds.
- **Deletion** checks ownership in one SQL statement. Success returns 204. Missing, already deleted and other owners' ads return 404. Publication events survive deletion. Tracking starts with the migration because older ads have no reliable origin.
- **Import** writes the entire ordered batch in one transaction, outside the manual quota. Without a key, a retry after a lost response can create another batch. With one `Idempotency-Key` (1–128 visible ASCII characters, no spaces), the owner and key uniquely identify an import. Concurrent retries wait for the first transaction. The same ordered inputs replay the original 201 and IDs, even after deletion. Different content returns 409. A rollback releases the key. Use a new key for each intentional copy. Keys and events have no automatic expiry. Plan retention before scaling, preserving the retry window and all events younger than 24 hours.
- **Ad detail** makes one synchronous Users lookup through a shared client. Set `IDENTITY_URL` and a positive `IDENTITY_TIMEOUT` (default `2s`, within the 10-second request budget). Missing users, lookup failures and invalid nicknames yield `"username":null`. Lists never query Users. Consider a bounded TTL cache if measurements show frequent repeated lookups and the product accepts stale names.

## Tests

Use Go 1.26 or later. The race detector also needs CGO and a compatible C compiler. The example uses the local Compose database.

```sh
go vet -p 2 ./...
export TEST_DATABASE_URL='postgres://ads:ads@localhost:5432/ads?sslmode=disable'
go test -p 2 -count=1 -v ./...
go test -race -p 2 -count=1 ./...
```

Without `TEST_DATABASE_URL`, the `TestPostgres` tests skip. Each test creates and drops its own schema and uses two independent connection pools.

## Proposed price migration (future contract)

Today `{"price_cents":12000}` means €120. Renaming the field and changing its unit in place would break deployed web and mobile clients and could misprice ads by a factor of 100. Agree on the unit, limits and support window with product and both client teams first.

1. Keep integer cents in Go and PostgreSQL. At the HTTP boundary, read the decimal token as `json.Number` and convert its digits to cents with checked integer arithmetic. Format euros from the quotient and remainder on output. Binary floating point can lose cents. Accept `{"price":0}` for free items. Reject negatives, more than two fractional digits and values beyond the agreed limit or signed 64-bit cents. Clients format currency because a JSON number cannot guarantee two displayed decimal places.
2. Check that existing clients tolerate additive fields. During transition, return both fields in detail and list responses, for example `{"price_cents":1234,"price":12.34}`. Accept either field on creation and import. Reject missing prices or contradictory pairs such as `{"price_cents":1200,"price":12.34}` with 400. Apply the same consistency check to `min_price` and `max_price` in euros alongside the legacy filters, preserving the old zero-as-unbounded rule.
3. Roll out readers before writers, monitor adoption by app version and announce a deprecation date. Keep both formats available for rollback. Remove the old fields only after supported clients have migrated, using a versioned contract if necessary.
