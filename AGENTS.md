# Nexos.ai Telegram Bot - Repository Analysis

## Overview

Telegram bot for storing Nexos.ai API keys, selecting per-user chat models, listing available models from the Nexos Gateway API, and chatting with Nexos using streamed Telegram message edits.

Current production behavior includes:
- SQLite, PostgreSQL, and MySQL support
- optional AES-256-GCM encryption for stored API keys
- embedded database migrations that work inside Docker images
- configurable chat-context strategies (`last_user_messages` and `time_window`)
- polling-mode startup that clears webhooks when needed
- native Telegram slash-command menu via `setMyCommands`
- persistent reply keyboard with friendly action labels for help, API-key actions, and model actions
- inline model-selection buttons for `/listmodels`
- streamed AI responses that update one Telegram message live
- graceful shutdown on `SIGINT` / `SIGTERM`

## Current Snapshot

- **Language:** Go 1.26.1
- **Packages:** `telegram-bot`, `config`, `contextstrategy`, `crypto`, `db`, `handlers`, `nexosapi`
- **Non-vendor Go files:** 20 total
  - 12 production files
  - 8 test files
- **Direct dependencies:** 6
- **Total module dependencies:** 21
- **Overall test coverage:** 69.3%

### Package Coverage

| Package | Coverage |
|---|---:|
| `telegram-bot` | 32.8% |
| `telegram-bot/config` | 88.7% |
| `telegram-bot/contextstrategy` | 82.2% |
| `telegram-bot/crypto` | 90.0% |
| `telegram-bot/db` | 61.4% |
| `telegram-bot/handlers` | 81.1% |
| `telegram-bot/nexosapi` | 63.8% |

## Architecture

### 1. Main Application (`main.go`)

Responsibilities:
- loads config and logging
- opens database connection and runs migrations
- enables optional encryption
- creates the Telegram bot and registers handlers
- ensures polling mode by checking/removing webhooks
- syncs the native Telegram command menu
- restricts polling updates to `message` and `callback_query`
- handles graceful shutdown on Ctrl-C / Docker stop

Notable startup flow:
1. `config.Load()` + `config.ConfigureLogging()`
2. `db.NewConnection()`
3. `db.RunMigrations()`
4. optional `crypto.NewEncryptor()`
5. `bot.New()`
6. `ensurePollingMode()`
7. `syncCommandMenu()`
8. register message + callback handlers
9. `b.Start(ctx)`

### 2. Config Layer (`config/`)

Provides:
- environment-driven app config
- log-level parsing
- required token validation
- optional encryption key loading
- delegation of DB settings to `db.Config`

### 3. Context Strategy Layer (`contextstrategy/`)

Provides:
- pluggable chat-context strategies behind a small `Strategy` interface
- `last_user_messages` strategy for turn-based context selection
- `time_window` strategy for duration-based context selection
- shared role mapping that turns stored bot replies into Nexos `system` messages

### 4. Crypto Layer (`crypto/`)

Provides:
- AES-256-GCM encryption/decryption for API keys at rest
- strict validation of `ENCRYPTION_KEY`
- hex-encoded ciphertext storage

### 5. Database Layer (`db/`)

Provides:
- driver-aware SQL connection setup
- embedded `golang-migrate` migrations
- per-chat API key/model/message persistence
- optional encrypt/decrypt hook for API keys

### 6. Handler Layer (`handlers/`)

Provides Telegram-facing behavior for:
- `/start`
- `/help`
- `/apikey <key>`
- `/getapikey`
- `/model <name>`
- `/getmodel`
- `/listmodels` and `/models`
- `/clear`
- callback-based model selection from inline buttons
- free-form chat routed to Nexos streaming chat completions

### 7. Nexos API Client (`nexosapi/`)

Provides:
- `Chat()` for non-streaming chat completions
- `ChatStream()` for SSE streaming completions
- `ListModels()` and `GetModel()`
- typed request/response models
- SSE parsing helpers for streamed chunks

## User-Facing Features

### Commands

- `/start` — welcome message + reply keyboard
- `/help` — help text + reply keyboard
- `/apikey <key>` — save Nexos API key
- `/getapikey` — show masked API key state
- `/model <name>` — save chat model
- `/getmodel` — show current model
- `/listmodels` — fetch models and render one inline button per model
- `/models` — alias for `/listmodels`
- `/clear` — clear saved conversation history

### Reply Keyboard UX

`/start` and `/help` both render a persistent reply keyboard with this layout:
- Row 1: `Help`
- Row 2: `Set API Key`, `Get API Key`
- Row 3: `Set model`, `Show current model`, `List all available models`

Notes:
- there is currently **no** `Clear context` reply-keyboard button
- `/clear` still exists as a slash command and native Telegram command-menu entry
- `Set API Key` and `Set model` are prompt buttons; tapping them routes to the same handlers but returns the missing-argument usage message until the user sends `/apikey <key>` or `/model <name>`

### Chat UX

For ordinary text messages:
1. bot sends Telegram `typing`
2. bot sends placeholder message: `Thinking…`
3. Nexos streaming API returns chunks
4. same Telegram message is edited as chunks arrive
5. final user and assistant messages are persisted

### Model Selection UX

`/listmodels` sends:
- a short prompt (`Choose a model:`)
- one inline button per available model

Clicking a button:
- stores that model for the current chat
- answers the callback query with a short toast
- sends a normal confirmation message

## Important Implementation Notes

### Polling vs Webhook Handling

The app is polling-only at runtime. On startup it:
- checks `getWebhookInfo`
- deletes an active webhook if one exists
- retries deletion verification before beginning polling

### Allowed Updates

The bot explicitly requests:
- `message`
- `callback_query`

This matters because Telegram can retain prior `allowed_updates` server-side.

### Reply-Keyboard Action Labels

In addition to slash commands, `main.go` registers exact-text handlers for friendly reply-keyboard labels such as:
- `Help`
- `Set API Key`
- `Get API Key`
- `Set model`
- `Show current model`
- `List all available models`

The argument parsers only treat real slash commands as commands, which prevents labels like `Set model` from being misinterpreted as actual model values.

### Inline Model Buttons Use Short Callback Data

Telegram limits callback data to 64 bytes. Model buttons therefore use short callback payloads like:
- `setmodel:0`
- `setmodel:1`

The real model ID is resolved from an in-memory per-message mapping.

### Current Limitation: Old `/listmodels` Buttons

Model-button mappings are stored in memory, keyed by Telegram `chat_id` + `message_id`.
After a bot restart:
- newly generated `/listmodels` messages work normally
- previously sent `/listmodels` buttons may no longer resolve

Best practice: generate a fresh `/listmodels` message after restart.

### Embedded Migrations

The app embeds `db/migrations/*/*.sql` into the binary. Docker containers do not need migration files copied separately.

## File Structure

```text
telegram-bot/
├── main.go
├── main_test.go
├── main_webhook_test.go
├── config/
│   ├── config.go
│   ├── config_test.go
│   └── AGENTS.md
├── contextstrategy/
│   ├── strategy.go
│   ├── last_user_messages.go
│   ├── time_window.go
│   └── strategy_test.go
├── crypto/
│   ├── encrypt.go
│   ├── encrypt_test.go
│   └── AGENTS.md
├── db/
│   ├── db.go
│   ├── db_test.go
│   ├── migrations/
│   │   ├── sqlite/
│   │   ├── postgres/
│   │   └── mysql/
│   └── AGENTS.md
├── handlers/
│   ├── handlers.go
│   ├── handlers_test.go
│   ├── interfaces.go
│   ├── utils.go
│   └── AGENTS.md
├── nexosapi/
│   ├── client.go
│   ├── client_test.go
│   ├── types.go
│   └── AGENTS.md
├── Dockerfile
├── docker-compose.yml
├── README.md
└── go.mod
```

## Core Dependencies

- `github.com/go-telegram/bot` — Telegram Bot API client
- `github.com/golang-migrate/migrate/v4` — schema migrations
- `modernc.org/sqlite` — pure-Go SQLite driver
- `github.com/lib/pq` — PostgreSQL driver
- `github.com/go-sql-driver/mysql` — MySQL driver
- `github.com/stretchr/testify` — test assertions and mocks

## Development Commands

```bash
# Run tests
go test ./...

# Package coverage
go test ./handlers -cover
go test ./db -cover
go test ./nexosapi -cover

# Docker (SQLite profile)
docker compose --profile sqlite up --build

# Docker (Postgres / MySQL)
docker compose --profile postgres up --build
docker compose --profile mysql up --build
```

## Repository Maturity Assessment

- **Stability:** good, with clean separation between bot, handlers, DB, and API client
- **Testability:** good; handlers and webhook/bootstrap logic are mock-friendly
- **Docker readiness:** improved by embedded migrations and graceful shutdown
- **Operational readiness:** good for a single-process polling bot
- **Main known limitation:** inline model buttons from older messages are not durable across restarts
