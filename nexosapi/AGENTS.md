# Nexosapi Module

## Overview

Go client library for the Nexos Gateway API.

It currently supports:
- non-streaming chat completions
- streaming chat completions over SSE
- model listing and model lookup
- typed request/response structures for the chat API
- helper constructors for message and tool types

## Current Snapshot

- **Files:** `client.go`, `types.go`, `client_test.go`, `README.md`
- **Production LOC:** ~880 (`client.go` + `types.go`)
- **Coverage:** 60.6%

## Core Types

### `Client`

```go
type Client struct {
    HTTPClient *http.Client
    APIKey     string
    BaseURL    string
}
```

Default behavior:
- `BaseURL = https://api.nexos.ai`
- `HTTPClient.Timeout = 120s`

### Options

- `WithHTTPClient(*http.Client)`
- `WithBaseURL(string)`

## Main API Methods

| Method | Endpoint | Notes |
|---|---|---|
| `Chat` | `POST /v1/chat/completions` | Non-streaming chat |
| `ChatStream` | `POST /v1/chat/completions` | SSE streaming chat |
| `ChatSimple` | `POST /v1/chat/completions` | Convenience wrapper |
| `ListModels` | `GET /v1/models` | Returns all available models |
| `GetModel` | `GET /v1/models/{id}` | Returns one model |
| `HandleError` | helper | Exposes internal API error parsing |

## Streaming Behavior

### `ChatStream`

Current implementation:
- copies the request and forces `Stream = true`
- issues a normal HTTP request to `/v1/chat/completions`
- reads the response body with a buffered scanner
- expects SSE lines beginning with `data:`
- ignores blank / non-data lines
- stops on `[DONE]`
- passes parsed chunks to the caller callback

This is important: the implementation no longer assumes raw concatenated JSON. It is SSE-aware.

### `ParseSSEStream`

Parses a single SSE line such as:

```text
data: {"id":"...","choices":[...]}
```

Special case:
- `data: [DONE]` → returns `ErrStreamEnd`

## Models API

### `Model`

Important field used by the bot:
- `ID` — the model identifier shown to users and saved in DB

### `ModelList`

```go
type ModelList struct {
    Object string
    Data   []Model
}
```

The handlers currently only care about `Data[i].ID`.

## Message / Request Helpers

Helper constructors:
- `NewSystemMessage(...)`
- `NewUserMessage(...)`
- `NewAssistantMessage(...)`
- `NewDeveloperMessage(...)`
- `NewToolMessage(...)`
- `NewFunctionTool(...)`

Also includes:
- `ParseToolArguments[T](...)`
- `NewTestChatRequest(...)`

## Error Handling

`handleError(...)` / `HandleError(...)` behavior:
- attempts to decode Nexos API errors into `APIError`
- otherwise returns a generic `API error (<status>): <body>` error

`Chat(...)` explicitly rejects streaming requests and tells the caller to use `ChatStream(...)`.

## Design Notes

- uses only standard library packages in production code
- keeps `Client` intentionally small and stateless
- supports dependency injection through custom `HTTPClient`
- typed request/response models live in `types.go`
- streaming support is suitable for Telegram live-edit UX in `handlers/`

## Testing

Current tests cover:
- client initialization and options
- successful `Chat(...)`
- chat error responses
- rejection of `Chat(...)` with streaming enabled
- successful `ChatSimple(...)`
- SSE-based `ChatStream(...)`
- `ParseSSEStream(...)`
- API error parsing
- message helper constructors
- function tool creation
- tool argument parsing
- `CreatedTime()` conversion
- request JSON marshaling

Run:

```bash
go test ./nexosapi -cover
```

## Usage Examples

### Non-Streaming

```go
client := nexosapi.NewClient(apiKey)
resp, err := client.Chat(ctx, req)
```

### Streaming

```go
err := client.ChatStream(ctx, req, func(chunk *nexosapi.ChatCompletionStreamResponse) error {
    if len(chunk.Choices) == 0 || chunk.Choices[0].Delta.Content == nil {
        return nil
    }

    fmt.Print(*chunk.Choices[0].Delta.Content)
    return nil
})
```

## Current Bot Integration

The bot uses this module for two things:
1. `ChatStream(...)` in `handlers.ChatHandler`
2. `ListModels(...)` in `handlers.ListModelsHandler`

The handlers consume model IDs directly and stream response text by appending `Delta.Content` values.
