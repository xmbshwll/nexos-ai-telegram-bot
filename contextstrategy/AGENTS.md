# Context Strategy Module (`contextstrategy`)

## Overview

Pluggable chat-context selection for the Telegram bot.

This package decides which previously stored messages should be sent to Nexos for a new user message. It provides:
- a small `Strategy` interface for building chat context
- named strategy selection via config-friendly string constants
- a turn-based strategy: `last_user_messages`
- a time-based strategy: `time_window`
- shared history-to-Nexos message mapping logic

The package is intentionally narrow: it does not talk to Telegram or Nexos directly. It only reads message history through a minimal store interface and returns `nexosapi.ChatMessage` values.

## Current Snapshot

- **Files:** `strategy.go`, `last_user_messages.go`, `time_window.go`, `strategy_test.go`
- **Production LOC:** 191
- **Coverage:** 82.2%

## Core Types

### `Config`

```go
type Config struct {
    Name             string
    LastUserMessages int
    TimeWindow       time.Duration
}
```

Purpose:
- `Name` selects the strategy (`last_user_messages` or `time_window`)
- `LastUserMessages` configures the turn-based strategy
- `TimeWindow` configures the time-based strategy

### `Store`

```go
type Store interface {
    GetMessages(ctx context.Context, chatID int64, since time.Time) ([]db.Message, error)
}
```

This is the only dependency required by strategies.

### `Strategy`

```go
type Strategy interface {
    Build(ctx context.Context, store Store, chatID int64, currentUserMessage string) ([]nexosapi.ChatMessage, error)
}
```

All strategies:
- may fetch persisted history from the store
- must append the current user message to the returned chat context
- return messages already converted to Nexos message types

## Constants and Defaults

```go
const (
    StrategyLastUserMessages = "last_user_messages"
    StrategyTimeWindow       = "time_window"
    DefaultStrategy          = StrategyLastUserMessages
    DefaultLastUserMessages  = 1
    DefaultTimeWindow        = 30 * time.Minute
)
```

## Public API

### `NormalizeName(name string) (string, error)`

Behavior:
- empty string resolves to `DefaultStrategy`
- accepts `last_user_messages`
- accepts `time_window`
- rejects any other value

This is used by the config layer for validation and defaulting.

### `New(cfg Config) (Strategy, error)`

Factory that creates the configured strategy.

Behavior:
- normalizes the configured name
- returns `NewTimeWindow(cfg.TimeWindow)` for `time_window`
- otherwise returns `NewLastUserMessages(cfg.LastUserMessages)`

### `NewLastUserMessages(n int) Strategy`

Builds context from the last `n` user turns, counting the current message.

Current behavior:
- values less than `1` are normalized to `DefaultLastUserMessages`
- if `n <= 1`, no history lookup is needed and only the current user message is returned
- if `n > 1`, the strategy loads full chat history and walks backward to find the oldest user turn that should be kept
- once the cutoff user turn is found, all later stored messages are included
- if fewer user turns exist than requested, all available history is used

Important consequence:
- bot replies that happened during the kept turns are included too, not just user messages

### `NewTimeWindow(window time.Duration) Strategy`

Builds context from all stored messages newer than `now - window`.

Current behavior:
- negative durations are clamped to `0`
- calls `store.GetMessages(ctx, chatID, now-window)`
- appends the current user message after the retrieved history

Operational note:
- config validation already rejects negative durations, but this constructor still defensively normalizes them

## Shared History Mapping

Stored database messages are converted by shared helpers in `strategy.go`.

### `buildMessages(...)`

Responsibilities:
- convert stored `db.Message` values into Nexos chat messages
- skip unsupported/unknown roles
- always append the current incoming user message as the final message

### `mapStoredMessage(...)`

Current role mapping:
- stored `user` → `nexosapi.NewUserMessage(...)`
- stored `assistant` → `nexosapi.NewSystemMessage(...)`
- stored `system` → `nexosapi.NewSystemMessage(...)`
- stored `developer` → `nexosapi.NewSystemMessage(...)`
- anything else → ignored

This mapping is intentional: previously stored bot-side output is normalized to `system` messages before sending context back to Nexos.

## Strategy Details

### `last_user_messages`

Implementation file: `last_user_messages.go`

Helper logic:
- `historyStartForLastUserMessages(history, previousUserCount)` scans history backward
- it counts only stored `user` messages
- when it finds the `previousUserCount`th user message from the end, that index becomes the start of retained history
- if it never finds enough user messages, it falls back to index `0`

Examples:
- `n = 1` → current message only
- `n = 2` → previous user turn + related later bot replies + current message
- `n = 4` with only two prior user turns → all stored history + current message

### `time_window`

Implementation file: `time_window.go`

Behavior summary:
- asks the store for messages since a computed cutoff timestamp
- preserves all returned messages after shared role mapping
- appends the current message last

This strategy is useful when recency matters more than turn count.

## Design Notes

- strategies are deliberately stateless value types
- the package depends only on a minimal `Store` interface, which keeps testing simple
- current user input is not expected to be persisted yet, so every strategy appends it manually
- history filtering is isolated here rather than inside handlers or the DB layer
- unknown stored roles are dropped instead of causing errors

## Testing

Current tests cover:
- `last_user_messages` using only the current message when configured with `1`
- inclusion of previous user turns and related bot replies
- fallback to all available history when fewer user turns exist than requested
- `time_window` passing a non-zero `since` cutoff to the store
- normalization of bot-side stored messages to Nexos `system` messages
- strategy-name normalization
- factory selection via `New(...)`
- rejection of unknown strategy names

Run:

```bash
go test ./contextstrategy -cover
```

## Integration with the Rest of the App

### Config layer

`config.Config` parses environment variables into `contextstrategy.Config` via:
- `ContextStrategyName()`
- `ContextLastUserMessagesCount()`
- `ContextTimeWindowDuration()`
- `ContextStrategyConfig()`

### Main startup

`main.go` currently:
1. loads app config
2. builds a `contextstrategy.Config`
3. calls `contextstrategy.New(...)`
4. injects the resulting strategy into handlers with `handlers.WithContextStrategy(...)`

### Handlers

`handlers.BotHandlers.ChatHandler` uses the configured strategy to build the message list sent to `NexosClient.ChatStream(...)`.

## Extension Guide

To add a new context strategy:

1. add a new strategy name constant in `strategy.go`
2. update `NormalizeName(...)`
3. add any new config fields required by the strategy
4. implement a new `Strategy` type with `Build(...)`
5. wire it into `New(cfg Config)`
6. update config parsing/validation in `config/config.go`
7. document the new environment variable(s) in `README.md`
8. add tests in `strategy_test.go`

Keep new strategies consistent with current package rules:
- return Nexos message types, not raw DB messages
- always append the current user message
- keep DB access limited to `Store.GetMessages(...)`
- prefer deterministic, testable behavior
