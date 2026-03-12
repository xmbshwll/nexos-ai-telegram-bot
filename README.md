# Nexos.ai Telegram Bot

![Nexos.ai](nexos_logo.png "Nexos.ai")

Example of rudimentary Telegram bot for [Nexos.ai](https://nexos.ai). Simple experiment in pure vibecode with local hosted models. Made with the use of [Pi](https://shittycodingagent.ai/).

## Features

- Store and manage Nexos.ai API keys per user
- Configurable chat context strategies (`last_user_messages` or `time_window`)
- Multi-database support with automatic connection pooling
- Docker Compose setup with multiple profiles
- Comprehensive test coverage
- Strict linting configuration

## Quick Start

### Prerequisites

- Go 1.26+
- Docker & Docker Compose (optional)
- Telegram Bot Token (from @BotFather)

### Environment Setup

1. Copy the example environment file:
   ```bash
   cp .env.example .env
   ```

2. Edit `.env` and add your Telegram bot token:
   ```bash
   TELEGRAM_BOT_TOKEN=your_token_here

   # Default strategy: react only to the current user message
   CONTEXT_STRATEGY=last_user_messages
   CONTEXT_LAST_USER_MESSAGES=1

   # Alternative strategy: use a time-based window
   # CONTEXT_STRATEGY=time_window
   # CONTEXT_TIME_WINDOW=30m
   ```

### Running Locally

```bash
# Run directly
go run .

# Or build and run
make build
./telegram-bot
```

### Running with Docker

```bash
# SQLite (default) - includes sqlite-web UI on port 8080
docker-compose up -d

# PostgreSQL
docker-compose --profile postgres up -d

# MySQL
docker-compose --profile mysql up -d
```

## Bot Commands

- `/start` - Welcome message and bot introduction
- `/help` - List all available commands
- `/apikey <key>` - Save your Nexos.ai API key
- `/getapikey` - Check if your API key is set (masked for security)

## Context Strategy Configuration

The bot can control how much conversation history is sent to Nexos on each chat request.

### Configuration variables

| Variable | Default | Used by | Description |
| --- | --- | --- | --- |
| `CONTEXT_STRATEGY` | `last_user_messages` | all strategies | Selects which context strategy to use |
| `CONTEXT_LAST_USER_MESSAGES` | `1` | `last_user_messages` | Number of user turns to include, counting the current message |
| `CONTEXT_TIME_WINDOW` | `30m` | `time_window` | Time window to include, using Go duration syntax such as `30m`, `2h`, or `24h` |

### `last_user_messages` (default)

Uses the most recent user turns instead of a time range.

Behavior:
- always includes the current user message
- when `CONTEXT_LAST_USER_MESSAGES=1`, no previous history is sent
- when the value is greater than `1`, the bot includes the previous `N-1` user messages plus the stored bot replies that happened during those turns
- useful when you want predictable, bounded context size

```env
CONTEXT_STRATEGY=last_user_messages
CONTEXT_LAST_USER_MESSAGES=1
```

Example:

```env
# Current message only
CONTEXT_STRATEGY=last_user_messages
CONTEXT_LAST_USER_MESSAGES=1

# Current message + previous 2 user turns
CONTEXT_STRATEGY=last_user_messages
CONTEXT_LAST_USER_MESSAGES=3
```

### `time_window`

Uses all stored messages from the configured time window before appending the current user message.

Behavior:
- includes every stored message newer than `now - CONTEXT_TIME_WINDOW`
- good for more natural back-and-forth conversations where recency matters more than turn count
- `0s` effectively means no previous history

```env
CONTEXT_STRATEGY=time_window
CONTEXT_TIME_WINDOW=30m
```

Example:

```env
# Include messages from the last 30 minutes
CONTEXT_STRATEGY=time_window
CONTEXT_TIME_WINDOW=30m

# Include messages from the last 2 hours
CONTEXT_STRATEGY=time_window
CONTEXT_TIME_WINDOW=2h
```

### How stored history is mapped

When saved messages are loaded from the database:
- stored `user` messages stay `user` messages
- stored bot-side messages (`assistant`, `system`, and `developer`) are normalized to `system` messages before being sent to Nexos
- the current incoming Telegram message is always appended as the final `user` message

## Project Structure

```
.
├── main.go              # Entry point, bot initialization
├── handlers/            # Telegram bot handlers
│   ├── handlers.go      # Command handlers implementation
│   └── handlers_test.go # Handler tests
├── contextstrategy/     # Pluggable chat context strategies
├── db/                  # Database abstraction layer
│   ├── db.go           # Database interface and implementations
│   └── db_test.go       # Database tests
├── docker-compose.yml   # Docker services configuration
├── Makefile            # Build and development tasks
├── .golangci.yml       # Comprehensive linting configuration
└── go.mod              # Go dependencies
```

## Database Configuration

The bot supports three database backends:

### SQLite (Default)
```env
DB_DRIVER=sqlite
DB_PATH=bot.db
```

### PostgreSQL
```env
DB_DRIVER=postgres
DB_HOST=localhost
DB_PORT=5432
DB_NAME=bot
DB_USER=botuser
DB_PASSWORD=secret
```

### MySQL
```env
DB_DRIVER=mysql
DB_HOST=localhost
DB_PORT=3306
DB_NAME=bot
DB_USER=botuser
DB_PASSWORD=secret
```

## Development

### Running Tests

```bash
# Run all tests
go test ./...

# Run tests with coverage
go test -cover ./...

# Run specific package tests
go test ./handlers/... -v
```

### Linting

```bash
# Run linter
make lint

# Auto-fix linting issues
make lint-fix
```

### Available Make Commands

```bash
make build      # Build the binary
make run        # Run the application
make test       # Run tests
make lint       # Run linter
make lint-fix   # Fix linting issues automatically
make clean      # Clean build artifacts
```

## Testing

The project includes comprehensive tests:

- **Database tests** (`db/db_test.go`): Test API key storage, retrieval, and configuration loading
- **Handler tests** (`handlers/handlers_test.go`): Test bot command handlers with mocked dependencies
- **Integration tests**: Test multiple database backends

### Test Coverage

Run tests with coverage report:
```bash
go test -cover ./...
```

## Security

- API keys are masked when displayed (showing only first 4 and last 4 characters)
- Keys are stored with user isolation (per chat ID)
- Database connections use prepared statements
- No global variables - dependency injection pattern used throughout

## Architecture

### Dependency Injection

The bot uses a clean dependency injection pattern:

```go
type BotApp struct {
    Store db.Store
}

type HandlerDependencies struct {
    Store db.Store
}
```

### Database Interface

The `db.Store` interface allows easy mocking for tests:

```go
type Store interface {
    SaveAPIKey(chatID int64, apiKey string) error
    GetAPIKey(chatID int64) (string, error)
    Close() error
}
```

### Handler Pattern

Each command has a dedicated handler method:

```go
func (h *HandlerDependencies) StartHandler(ctx context.Context, bot *bot.Bot, update *models.Update)
```

## License

MIT License - See LICENSE file for details.
