# Handlers Module

## Overview

Telegram-facing behavior for the Nexos bot.

This module handles:
- startup/help messaging
- API key storage and retrieval
- model selection and retrieval
- friendly reply-keyboard action labels for help, API-key actions, and model actions
- `/listmodels` model discovery
- inline button callbacks for model selection
- conversation-history clearing
- free-form AI chat via streamed message edits

## Current Snapshot

- **Files:** `handlers.go`, `interfaces.go`, `utils.go`, `handlers_test.go`
- **Production LOC:** ~860
- **Coverage:** 62.3%

## Core Components

### `BotHandlers`

Main coordinator struct.

Current dependencies:
- `Store`
- `MessageSender`
- `NexosClientFactory`
- pluggable `contextstrategy.Strategy`
- in-memory `modelMenus` map for `/listmodels` button resolution

### `interfaces.go`

Defines abstractions used for testing and decoupling:

#### `Store`
Used for persistence of API keys, models, and messages.

#### `MessageSender`
Current Telegram operations used by handlers:
- `SendMessage(...)`
- `SendChatAction(...)`
- `EditMessageText(...)`
- `AnswerCallbackQuery(...)`

#### `NexosClient`
Current Nexos operations used by handlers:
- `Chat(...)`
- `ChatStream(...)`
- `ListModels(...)`

#### `NexosClientFactory`
Builds a user-specific Nexos client from the stored API key.

### `utils.go`

Provides:
- API key validation and masking
- command argument parsing
- reply keyboard builder for `/start` and `/help`
- inline keyboard builder for `/listmodels`
- callback data encoding/decoding for model selection
- centralized user-facing message constants

## Handler Inventory

| Handler | Trigger | Behavior |
|---|---|---|
| `StartHandler` | `/start` | Sends welcome text + persistent reply keyboard |
| `HelpHandler` | `/help`, `Help` | Sends help text + persistent reply keyboard |
| `APIKeyHandler` | `/apikey <key>`, `Set API Key` | Saves API key for real slash commands; button tap returns usage prompt |
| `GetAPIKeyHandler` | `/getapikey`, `Get API Key` | Returns masked API key state |
| `ModelHandler` | `/model <name>`, `Set model` | Saves model for real slash commands; button tap returns usage prompt |
| `SelectModelHandler` | callback query `setmodel:*` | Saves selected model from inline button |
| `GetModelHandler` | `/getmodel`, `Show current model` | Shows selected model |
| `ListModelsHandler` | `/listmodels`, `/models`, `List all available models` | Fetches model list and renders inline buttons |
| `ClearHandler` | `/clear`, `Clear context` (legacy text alias) | Deletes saved conversation history |
| `ChatHandler` | free-form text | Streams AI response by editing one Telegram message |
| `DefaultHandler` | default text fallback | Echo handler used by bot default routing |

## Key Behaviors

### 1. Startup / Help UX

`/start` and `/help` both render a persistent reply keyboard with:
- Row 1: `Help`
- Row 2: `Set API Key`, `Get API Key`
- Row 3: `Set model`, `Show current model`, `List all available models`

Notes:
- the reply keyboard does **not** currently include `Clear context`
- `/clear` still exists as a slash command and native command-menu entry
- `Set API Key` and `Set model` are prompt buttons; the user must still send `/apikey <key>` or `/model <name>` afterward

The native Telegram slash-command menu is configured in `main.go`, not here.

### 2. API Key Flow

1. user sends `/apikey <key>`
2. key is parsed and validated (`nexos-` prefix)
3. `Store.SaveAPIKey(...)` persists it
4. success or error message is sent

### 3. Model Flow

Manual path:
1. user sends `/model <name>`
2. parsed model is saved through `Store.SaveModel(...)`
3. confirmation message is sent

Button path:
1. user sends `/listmodels`
2. Nexos model IDs are fetched
3. bot sends `Choose a model:` with one inline button per model
4. clicking a button sends short callback data like `setmodel:0`
5. handler resolves the real model ID from an in-memory per-message map
6. model is saved and a callback toast + confirmation message are sent

### 4. Chat Flow

For non-command text:
1. ensure Nexos client factory is configured
2. load stored API key
3. load selected model or fall back to `GPT 5.1`
4. send Telegram `typing`
5. build chat context through the configured `contextstrategy.Strategy`
6. send placeholder message: `Thinking…`
7. call `ChatStream(...)`
8. edit the same Telegram message as chunks arrive
9. save final user and assistant messages after a successful stream

If the stream fails before any chunk, the placeholder is edited to the API error message.

### 5. `/listmodels` Rendering

Current `/listmodels` behavior:
- sends `MsgModelsLoading`
- fetches `GET /v1/models` through `NexosClient.ListModels`
- sends `MsgModelsPrompt` with one inline button per model ID
- does **not** dump all model names as plain text first

## Important Implementation Notes

### Short Callback Data

Telegram limits `callback_data` to 64 bytes.
The handlers therefore use index-based callback payloads:
- `setmodel:0`
- `setmodel:1`
- ...

### In-Memory Button Resolution

Model buttons are resolved through an in-memory map keyed by:
- `chat_id`
- `message_id`

Implication:
- fresh `/listmodels` buttons work normally
- buttons from messages created before a bot restart may no longer resolve reliably

### Command Matching

This package assumes `main.go` wires commands correctly. When adding commands, update both handler registration and bot command menu configuration.

`ParseAPIKeyFromMessage(...)` and `ParseModelFromMessage(...)` only treat real slash commands as valid command input. This prevents friendly reply-keyboard labels like `Set API Key` and `Set model` from being misinterpreted as actual values.

## Testing

Current tests cover:
- utility helpers
- start/help/API key/get API key/clear flows
- streaming chat success and failure paths
- `/listmodels` success and error paths
- callback-based model selection success and failure
- no-configured-client branches

Run:

```bash
go test ./handlers -cover
```

## Extension Guide

### Adding a New Command

1. add handler method to `handlers.go`
2. add any message constants / parsing helpers to `utils.go`
3. test it in `handlers_test.go`
4. register it in `main.go`
5. add it to the native command menu in `main.go`
6. optionally add it to the reply keyboard in `utils.go`

### Adding a New Callback Flow

1. define a callback prefix in `utils.go`
2. add callback parsing helper
3. add handler method in `handlers.go`
4. register `HandlerTypeCallbackQueryData` in `main.go`
5. add tests for success and failure paths
