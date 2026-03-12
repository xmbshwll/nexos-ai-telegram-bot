# Database Module (`db`)

## Overview

Database abstraction layer for the Telegram bot.

This package provides:
- connection setup for SQLite, PostgreSQL, and MySQL
- embedded schema migrations using `golang-migrate`
- persistence for API keys, selected models, and chat history
- optional API-key encryption through a pluggable encryptor

## Current Snapshot

- **Files:** `db.go`, `db_test.go`, migration directories
- **Production LOC:** 408
- **Coverage:** 61.4%

## Supported Drivers

| Driver value | Notes |
|---|---|
| `sqlite` | default |
| `postgres` | primary Postgres name |
| `postgresql` | accepted alias, normalized to `postgres` |
| `mysql` | MySQL 8-compatible |

## Main Responsibilities

### 1. Connection Management

`NewConnection(cfg *Config)`:
- builds a driver-specific DSN
- opens the DB through `database/sql`
- verifies connectivity with `PingContext(...)`
- logs successful connections with `slog`

### 2. Embedded Migrations

`RunMigrations(db, driver)`:
- normalizes the driver name
- creates a `golang-migrate` database instance
- loads migrations from embedded files via `go:embed` + `source/iofs`
- runs `Up()` and treats `ErrNoChange` as success

This design is important for Docker: the binary does not rely on external migration files being present at runtime.

### 3. Persistent Store

`Store` persists:
- API keys (`api_keys.api_key`)
- selected model (`api_keys.model`)
- chat history (`messages` table)

### 4. Optional Encryption

If an `Encryptor` is supplied through `WithEncryptor(...)`:
- `SaveAPIKey` encrypts non-empty keys before writing
- `GetAPIKey` decrypts encrypted values before returning

## Key Types

### `Config`

```go
type Config struct {
    Driver   string
    Host     string
    Port     string
    Database string
    User     string
    Password string
    SSLMode  string
    Path     string
}
```

### `Message`

```go
type Message struct {
    Role      string
    Content   string
    CreatedAt time.Time
}
```

### `Encryptor`

```go
type Encryptor interface {
    Encrypt(plaintext string) (string, error)
    Decrypt(ciphertext string) (string, error)
}
```

## Store API

```go
func (s *Store) SaveAPIKey(ctx context.Context, chatID int64, apiKey string) error
func (s *Store) GetAPIKey(ctx context.Context, chatID int64) (string, error)
func (s *Store) SaveModel(ctx context.Context, chatID int64, model string) error
func (s *Store) GetModel(ctx context.Context, chatID int64) (string, error)
func (s *Store) SaveMessage(ctx context.Context, chatID int64, role, content string) error
func (s *Store) GetMessages(ctx context.Context, chatID int64, since time.Time) ([]Message, error)
func (s *Store) DeleteMessages(ctx context.Context, chatID int64) error
func (s *Store) Close() error
```

## Schema

### `api_keys`

Stores one row per Telegram chat:
- `chat_id`
- `api_key`
- `model`
- timestamps

### `messages`

Stores rolling chat context:
- `id`
- `chat_id`
- `role`
- `content`
- `created_at`

Why this table exists:
- Telegram only delivers the new incoming message; it does not provide the full prior conversation on each update
- Nexos chat requests are stateless unless the bot re-sends prior context
- after a successful chat reply, the handlers persist both the user message and the assistant reply here
- `contextstrategy.last_user_messages` and `contextstrategy.time_window` read this table to rebuild chat history for the next request
- `/clear` works by deleting the current chat's rows from this table

Operational nuance:
- with the default `CONTEXT_LAST_USER_MESSAGES=1`, previous history is not included in the next Nexos request
- even in that default mode, the table still supports other context strategies and conversation reset behavior

## Driver-Specific Behavior

### Query Parameters

- Postgres uses `$1`, `$2`, ... placeholders
- SQLite/MySQL use `?`

### SQLite Time Parsing

`GetMessages(...)` explicitly parses SQLite timestamps from strings.

### Default Model

`GetModel(...)` returns the configured DB default (`GPT 5.1`) when applicable.

## Migrations

Source files live in:

```text
db/migrations/
├── sqlite/
├── postgres/
└── mysql/
```

At build time they are embedded into the Go binary.

## Testing

Notable coverage areas:
- API key save/load/update
- multi-user isolation
- long and empty API key edge cases
- model/message persistence
- delete-history behavior
- encrypted storage behavior
- raw DB verification that encrypted keys are not stored in plaintext
- embedded migration execution outside the repo root

Run:

```bash
go test ./db -cover
```

## Operational Notes

- migrations are now runtime-safe inside Docker images
- API-key encryption is optional and controlled by the caller
- all DB operations are context-aware
- errors are wrapped with useful context

## Constraints / Current Behavior

- no explicit connection pool tuning in this package
- no query timeout beyond caller-provided context
- model-selection button mappings are not stored here; only the chosen final model is persisted
