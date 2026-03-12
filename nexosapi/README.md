# Nexos AI API Client

Go client library for Nexos AI Gateway API.

## Installation

```bash
go get github.com/your-repo/nexosapi
```

## Usage

```go
package main

import (
    "context"
    "fmt"
    nexosapi "path/to/nexosapi"
)

func main() {
    client := nexosapi.NewClient("your-api-key")
    
    // Simple chat
    resp, err := client.ChatSimple(context.Background(), "gpt-4o", "Hello!")
    if err != nil {
        fmt.Println("Error:", err)
        return
    }
    fmt.Println(resp.Choices[0].Message.Content)
}
```

## API

### Client Options

- `WithHTTPClient(*http.Client)` - Custom HTTP client
- `WithBaseURL(string)` - Custom base URL

### Methods

- `Chat(ctx, *ChatCompletionRequest) (*ChatCompletionResponse, error)` - Non-streaming chat
- `ChatStream(ctx, *ChatCompletionRequest, handler) error` - Streaming chat
- `ChatSimple(ctx, model, message) (*ChatCompletionResponse, error)` - Simple chat

## Testing

```bash
go test -v ./...
go test -race ./...
```
