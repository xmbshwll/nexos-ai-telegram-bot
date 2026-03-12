# Config Module

## Overview

Centralized application configuration for the Telegram bot.

This module is responsible for:
- loading environment variables into a single `Config`
- applying sensible defaults
- validating required settings
- configuring structured logging
- exposing the optional encryption key used by `crypto/`

## Current Snapshot

- **Files:** `config.go`, `config_test.go`
- **Production LOC:** 88
- **Coverage:** 47.1%

## Core Types

### `Config`

```go
Config{
    DB                      *db.Config
    LogLevel                string
    BotToken                string
    EncryptionKey           string
    MessageUpdateInterval   string
    ContextStrategy         string
    ContextLastUserMessages string
    ContextTimeWindow       string
}
```

Fields:
- `DB` — delegated database configuration from `db.LoadConfig()`
- `LogLevel` — log level string (`debug`, `info`, `warn`, `error`)
- `BotToken` — Telegram bot token from `TELEGRAM_BOT_TOKEN`
- `EncryptionKey` — optional hex-encoded 32-byte key from `ENCRYPTION_KEY`
- `MessageUpdateInterval` — throttling for Telegram streaming edits
- `ContextStrategy` — selected chat-context strategy (`last_user_messages` or `time_window`)
- `ContextLastUserMessages` — N used by `last_user_messages`
- `ContextTimeWindow` — duration used by `time_window`

## Environment Variables

| Variable | Required | Default | Description |
|---|---|---|---|
| `TELEGRAM_BOT_TOKEN` | Yes | - | Telegram bot token |
| `LOG_LEVEL` | No | `info` | Logging level |
| `ENCRYPTION_KEY` | No | - | Hex-encoded 32-byte AES key for API-key encryption |
| `MESSAGE_UPDATE_INTERVAL` | No | `250ms` | Minimum delay between streamed Telegram message edits |
| `CONTEXT_STRATEGY` | No | `last_user_messages` | Chat-context strategy to use |
| `CONTEXT_LAST_USER_MESSAGES` | No | `1` | Number of user turns used by `last_user_messages` |
| `CONTEXT_TIME_WINDOW` | No | `30m` | Time window used by `time_window` |
| `DB_DRIVER` | No | `sqlite` | Database driver |
| `DB_PATH` | No | `bot.db` | SQLite file path |
| `DB_HOST` | No | `localhost` | DB host for Postgres/MySQL |
| `DB_PORT` | No | - | DB port |
| `DB_NAME` | No | `bot` | Database name |
| `DB_USER` | No | - | Database user |
| `DB_PASSWORD` | No | - | Database password |
| `DB_SSL_MODE` | No | `disable` | Postgres SSL mode |

## Public API

### `Load() *Config`

Loads all app configuration from the environment.

Behavior:
- `LogLevel` defaults to `info`
- DB defaults come from `db.LoadConfig()`
- `BotToken` is read directly from `TELEGRAM_BOT_TOKEN`
- `EncryptionKey` is optional and validated later by `crypto.NewEncryptor()`

### `Validate() error`

Validates required configuration.

Currently enforced:
- `BotToken` must be non-empty
- `MESSAGE_UPDATE_INTERVAL` must be a valid non-negative duration
- `CONTEXT_STRATEGY` must be supported
- the selected strategy's own setting must validate (`CONTEXT_LAST_USER_MESSAGES` or `CONTEXT_TIME_WINDOW`)

Returns a `*ValidationError` on failure.

### `ConfigureLogging(levelStr string)`

Configures the default `slog` logger using a text handler.

Behavior:
- normalizes the configured log level to lowercase
- accepts `warn` and `warning`
- falls back to `info` for unknown values

### `ValidationError`

```go
type ValidationError struct {
    Field   string
    Message string
}
```

Used for fail-fast startup validation.

## Design Notes

- DB configuration is intentionally delegated to the `db` module
- encryption-key presence is not validated here; only the required Telegram token is
- logger setup is intentionally lightweight and global via `slog.SetDefault(...)`
- configuration defaults are deterministic and easy to test with `t.Setenv(...)`

## Testing

Current tests cover:
- default loading behavior
- environment overrides
- log-level variants and normalization
- missing bot token validation
- context-strategy parsing and validation
- `ValidationError.Error()` formatting

Run:

```bash
go test ./config -cover
```

## Integration with Main

`main.go` uses this module in the following order:

```go
cfg := config.Load()
config.ConfigureLogging(cfg.LogLevel)
if err := cfg.Validate(); err != nil {
    // exit
}
```

The optional `EncryptionKey` is then passed to `crypto.NewEncryptor()` if set.
