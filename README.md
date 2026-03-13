# Nexos.ai Telegram Bot

![Nexos.ai](nexos_logo.png "Nexos.ai")

Example of rudimentary Telegram bot for [Nexos.ai](https://nexos.ai). Simple experiment in pure vibecode with local hosted models. Made with the use of [Pi](https://shittycodingagent.ai/).

## Highlights

- Per-chat Nexos API key storage
- Optional AES-256-GCM encryption for stored API keys
- SQLite, PostgreSQL, and MySQL support
- Embedded database migrations that run automatically at startup
- Polling-only startup that clears active Telegram webhooks when needed
- Native Telegram slash-command menu via `setMyCommands`
- Persistent reply keyboard for common actions
- `/listmodels` inline buttons for quick model selection
- Streamed AI replies using live Telegram message edits
- Configurable chat-context strategies: `last_user_messages` and `time_window`
- Graceful shutdown on `SIGINT` / `SIGTERM`

## Bot behavior

Typical flow:

1. A user saves a Nexos API key with `/apikey <key>`.
2. The bot stores that key for the current Telegram chat.
3. The user picks a model with `/model <name>` or `/listmodels`.
4. The user sends any normal text message.
5. The bot streams the Nexos response into Telegram by editing a `Thinking…` message.
6. User and assistant messages are saved for future context, depending on the configured strategy.

The database schema defaults new chat records to model `GPT 5.1` until the user chooses a different one.

## Commands

| Command | Description |
| --- | --- |
| `/start` | Show the welcome message and reply keyboard |
| `/help` | Show help and usage information |
| `/apikey <key>` | Save the Nexos API key for the current chat |
| `/getapikey` | Show whether an API key is set (masked) |
| `/model <name>` | Set the model used for chat |
| `/getmodel` | Show the current model |
| `/listmodels` | Fetch available models and show inline selection buttons |
| `/models` | Alias for `/listmodels` |
| `/clear` | Clear saved conversation history for the current chat |

## Reply keyboard

`/start` and `/help` both show a persistent keyboard with these actions:

- `Help`
- `Set API Key`
- `Get API Key`
- `Set model`
- `Show current model`
- `List all available models`

Note: `Clear context` is still available as `/clear` from the slash-command menu, but it is not shown on the reply keyboard.

## Quick start

### Prerequisites

- Go `1.26.1+`
- A Telegram bot token from `@BotFather`
- A Nexos API key
- Docker / Docker Compose (optional)

### 1. Configure environment variables

Copy the example file:

```bash
cp .env.example .env
```

At minimum, set your Telegram bot token:

```env
TELEGRAM_BOT_TOKEN=your_bot_token_here
```

A fuller local example looks like this:

```env
TELEGRAM_BOT_TOKEN=your_bot_token_here
LOG_LEVEL=info
MESSAGE_UPDATE_INTERVAL=250ms

# Optional: encrypt API keys at rest with a 64-character hex key
# ENCRYPTION_KEY=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef

# Chat context strategy
CONTEXT_STRATEGY=last_user_messages
CONTEXT_LAST_USER_MESSAGES=1
# CONTEXT_STRATEGY=time_window
# CONTEXT_TIME_WINDOW=30m

# Database (default: sqlite)
DB_DRIVER=sqlite
DB_PATH=bot.db
```

To generate an encryption key:

```bash
openssl rand -hex 32
```

If you enable `ENCRYPTION_KEY`, keep using the same value across restarts so previously stored API keys can still be decrypted.

### 2. Run locally

```bash
go run .
```

Or with `make`:

```bash
make run
```

To build a binary:

```bash
make build
./bot
```

### 3. Run with Docker Compose

The default profile uses SQLite and also starts `sqlite-web` on port `8080`.

```bash
# Default: SQLite + sqlite-web
TELEGRAM_BOT_TOKEN=your_bot_token docker compose up --build

# PostgreSQL
TELEGRAM_BOT_TOKEN=your_bot_token docker compose --profile postgres up --build

# MySQL
TELEGRAM_BOT_TOKEN=your_bot_token docker compose --profile mysql up --build
```

## Configuration reference

### App settings

| Variable | Required | Default | Description |
| --- | --- | --- | --- |
| `TELEGRAM_BOT_TOKEN` | Yes | - | Telegram bot token |
| `LOG_LEVEL` | No | `info` | Log level: `debug`, `info`, `warn`, `warning`, `error` |
| `ENCRYPTION_KEY` | No | - | Hex-encoded 32-byte AES key used to encrypt stored API keys |
| `MESSAGE_UPDATE_INTERVAL` | No | `250ms` | Minimum delay between streamed Telegram message edits |

### Context strategy settings

| Variable | Required | Default | Description |
| --- | --- | --- | --- |
| `CONTEXT_STRATEGY` | No | `last_user_messages` | Which strategy to use: `last_user_messages` or `time_window` |
| `CONTEXT_LAST_USER_MESSAGES` | No | `1` | Number of user turns to include for `last_user_messages` |
| `CONTEXT_TIME_WINDOW` | No | `30m` | Time window for `time_window`, using Go duration syntax |

### Database settings

| Variable | Required | Default | Description |
| --- | --- | --- | --- |
| `DB_DRIVER` | No | `sqlite` | Database driver: `sqlite`, `postgres`, `postgresql`, or `mysql` |
| `DB_PATH` | No | `bot.db` | SQLite database path |
| `DB_HOST` | No | `localhost` | Postgres/MySQL host |
| `DB_PORT` | No | driver-specific | Postgres/MySQL port |
| `DB_NAME` | No | `bot` | Database name |
| `DB_USER` | No | - | Database user |
| `DB_PASSWORD` | No | - | Database password |
| `DB_SSL_MODE` | No | `disable` | Postgres SSL mode |

### Database examples

#### SQLite (default)

```env
DB_DRIVER=sqlite
DB_PATH=bot.db
```

#### PostgreSQL

```env
DB_DRIVER=postgres
DB_HOST=localhost
DB_PORT=5432
DB_NAME=bot
DB_USER=botuser
DB_PASSWORD=secret
DB_SSL_MODE=disable
```

#### MySQL

```env
DB_DRIVER=mysql
DB_HOST=localhost
DB_PORT=3306
DB_NAME=bot
DB_USER=botuser
DB_PASSWORD=secret
```

## Chat context strategies

The bot can include previous conversation history when sending a new message to Nexos.

### `last_user_messages` (default)

This strategy keeps the current message plus the previous `N-1` user turns.
Associated bot replies from those turns are also included.

```env
CONTEXT_STRATEGY=last_user_messages
CONTEXT_LAST_USER_MESSAGES=1
```

Examples:

```env
# Current message only
CONTEXT_STRATEGY=last_user_messages
CONTEXT_LAST_USER_MESSAGES=1

# Current message + previous 2 user turns
CONTEXT_STRATEGY=last_user_messages
CONTEXT_LAST_USER_MESSAGES=3
```

### `time_window`

This strategy includes all stored messages newer than `now - CONTEXT_TIME_WINDOW`.

```env
CONTEXT_STRATEGY=time_window
CONTEXT_TIME_WINDOW=30m
```

Examples:

```env
# Include the last 30 minutes of history
CONTEXT_STRATEGY=time_window
CONTEXT_TIME_WINDOW=30m

# Include the last 2 hours of history
CONTEXT_STRATEGY=time_window
CONTEXT_TIME_WINDOW=2h
```

### Stored-message role mapping

When history is loaded from the database before a chat request:

- stored `user` messages stay `user` messages
- stored `assistant`, `system`, and `developer` messages are normalized to Nexos `system` messages
- the current Telegram message is always appended as the final `user` message

## Security notes

- `/getapikey` masks stored API keys before displaying them
- API keys are scoped per Telegram chat
- Optional encryption uses AES-256-GCM
- Database access goes through parameterized queries

## Operational notes

- The bot runs in polling mode only
- On startup it checks for an active Telegram webhook and deletes it before polling
- The bot syncs the native Telegram slash-command menu on startup
- Allowed Telegram updates are restricted to `message` and `callback_query`
- Database migrations are embedded in the binary, so Docker images do not need migration files copied separately

### `/listmodels` button lifetime

Model-selection buttons use short callback payloads and an in-memory mapping.
That means a previously sent `/listmodels` message may stop working:

- after the bot restarts
- after the in-memory entry expires

If that happens, send `/listmodels` again to get a fresh set of buttons.

## Project structure

```text
telegram-bot/
├── main.go
├── config/
├── contextstrategy/
├── crypto/
├── db/
│   └── migrations/
├── handlers/
├── nexosapi/
├── Dockerfile
├── docker-compose.yml
├── Makefile
└── README.md
```

## Development

### Common commands

```bash
make help
make build
make run
make test
make fmt
make lint
make docker-build
make docker-run
make docker-stop
```

### Testing

```bash
# Run everything
go test ./...

# Package-focused coverage
go test ./handlers -cover
go test ./db -cover
go test ./nexosapi -cover
```

## License

MIT — see [LICENSE](LICENSE).
