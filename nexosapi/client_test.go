package nexosapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"telegram-bot/nexosapi"
)

const (
	testAPIKey = "test-key"
	testModel  = "gpt-4o"
)

func newTestChatRequest(userMessage string) *nexosapi.ChatCompletionRequest {
	return &nexosapi.ChatCompletionRequest{
		Model: testModel,
		Messages: []nexosapi.ChatMessage{
			nexosapi.NewUserMessage(userMessage),
		},
	}
}

func newTestServer(t *testing.T, statusCode int, body string, validate func(*http.Request)) *httptest.Server {
	t.Helper()

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if validate != nil {
			validate(r)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		_, _ = w.Write([]byte(body))
	}))
}

func newTestClient(baseURL string) *nexosapi.Client {
	return nexosapi.NewClient(testAPIKey, nexosapi.WithBaseURL(baseURL))
}

func validateChatRequest(t *testing.T, r *http.Request) {
	t.Helper()

	if r.Method != http.MethodPost {
		t.Errorf("Method = %v, want POST", r.Method)
	}
	if r.URL.Path != "/v1/chat/completions" {
		t.Errorf("Path = %v, want /v1/chat/completions", r.URL.Path)
	}
	if auth := r.Header.Get("Authorization"); !strings.HasPrefix(auth, "Bearer ") {
		t.Errorf("Authorization = %v, want Bearer token", auth)
	}
}

func TestNewClient(t *testing.T) {
	tests := []struct {
		name    string
		apiKey  string
		opts    []nexosapi.Option
		wantKey string
		wantURL string
	}{
		{
			name:    "default",
			apiKey:  testAPIKey,
			wantKey: testAPIKey,
			wantURL: "https://api.nexos.ai",
		},
		{
			name:    "custom base url",
			apiKey:  testAPIKey,
			opts:    []nexosapi.Option{nexosapi.WithBaseURL("https://custom.api.com")},
			wantKey: testAPIKey,
			wantURL: "https://custom.api.com",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := nexosapi.NewClient(tt.apiKey, tt.opts...)
			if client.APIKey != tt.wantKey {
				t.Errorf("APIKey = %v, want %v", client.APIKey, tt.wantKey)
			}
			if client.Endpoint() != tt.wantURL {
				t.Errorf("Endpoint() = %v, want %v", client.Endpoint(), tt.wantURL)
			}
		})
	}
}

func TestClient_Chat_SuccessfulRequest(t *testing.T) {
	server := newTestServer(t, http.StatusOK, `{
		"id": "chatcmpl-123",
		"choices": [{"index": 0, "message": {"role": "assistant", "content": "Hi there!"}, "finish_reason": "stop"}],
		"created": 1234567890,
		"model": "gpt-4o",
		"usage": {"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15}
	}`, func(r *http.Request) {
		validateChatRequest(t, r)
	})
	defer server.Close()

	client := newTestClient(server.URL)
	resp, err := client.Chat(context.Background(), newTestChatRequest("Hello"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "chatcmpl-123" {
		t.Errorf("ID = %v, want chatcmpl-123", resp.ID)
	}
	if len(resp.Choices) != 1 {
		t.Errorf("len(Choices) = %v, want 1", len(resp.Choices))
	}
	if resp.Choices[0].Message.Content != "Hi there!" {
		t.Errorf("Content = %v, want Hi there!", resp.Choices[0].Message.Content)
	}
}

func TestClient_Chat_ErrorResponse(t *testing.T) {
	server := newTestServer(
		t,
		http.StatusBadRequest,
		`{"message": "Invalid model", "type": "invalid_request_error"}`,
		func(r *http.Request) {
			validateChatRequest(t, r)
		},
	)
	defer server.Close()

	client := newTestClient(server.URL)
	_, err := client.Chat(context.Background(), newTestChatRequest("Hello"))
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "Invalid model") {
		t.Errorf("error = %v, want containing Invalid model", err)
	}
}

func TestClient_Chat_StreamingNotSupported(t *testing.T) {
	client := nexosapi.NewClient(testAPIKey)
	req := newTestChatRequest("Hello")
	stream := true
	req.Stream = &stream

	_, err := client.Chat(context.Background(), req)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "ChatStream") {
		t.Errorf("error = %v, want containing ChatStream", err)
	}
}

func TestClient_ChatSimple(t *testing.T) {
	server := newTestServer(t, http.StatusOK, `{
		"id": "chatcmpl-123",
		"choices": [{"index": 0, "message": {"role": "assistant", "content": "Hello!"}, "finish_reason": "stop"}],
		"model": "gpt-4o",
		"usage": {"prompt_tokens": 5, "completion_tokens": 2, "total_tokens": 7}
	}`, nil)
	defer server.Close()

	client := newTestClient(server.URL)
	resp, err := client.ChatSimple(context.Background(), "gpt-4o", "Say hello")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Choices[0].Message.Content != "Hello!" {
		t.Errorf("Content = %v, want Hello!", resp.Choices[0].Message.Content)
	}
}

func TestClient_ChatStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		validateChatRequest(t, r)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)

		events := []string{
			"data: " +
				`{"id":"chatcmpl-123","created":1234567890,"model":"gpt-4o","choices":[{"index":0,"delta":{"content":"Hello"}}]}` +
				"\n\n",
			"data: " +
				`{"id":"chatcmpl-123","created":1234567890,"model":"gpt-4o","choices":[{"index":0,"delta":{"content":" world"}}]}` +
				"\n\n",
			"data: [DONE]\n\n",
		}
		for _, event := range events {
			_, _ = w.Write([]byte(event))
		}
	}))
	defer server.Close()

	client := newTestClient(server.URL)
	var chunks []string

	err := client.ChatStream(
		context.Background(),
		newTestChatRequest("Say hello"),
		func(chunk *nexosapi.ChatCompletionStreamResponse) error {
			if len(chunk.Choices) == 0 || chunk.Choices[0].Delta.Content == nil {
				return nil
			}
			chunks = append(chunks, *chunk.Choices[0].Delta.Content)
			return nil
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := strings.Join(chunks, ""); got != "Hello world" {
		t.Errorf("streamed content = %q, want %q", got, "Hello world")
	}
}

func TestParseSSEStream(t *testing.T) {
	t.Run("parses content chunk", func(t *testing.T) {
		chunk, err := nexosapi.ParseSSEStream(
			"data: " +
				`{"id":"chatcmpl-123","choices":[{"index":0,"delta":{"content":"Hello"}}]}`,
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(chunk.Choices) != 1 ||
			chunk.Choices[0].Delta.Content == nil ||
			*chunk.Choices[0].Delta.Content != "Hello" {
			t.Fatalf("unexpected chunk: %+v", chunk)
		}
	})

	t.Run("returns done sentinel", func(t *testing.T) {
		chunk, err := nexosapi.ParseSSEStream("data: [DONE]")
		if !errors.Is(err, nexosapi.ErrStreamEnd) {
			t.Fatalf("ParseSSEStream() error = %v, want %v", err, nexosapi.ErrStreamEnd)
		}
		if chunk != nil {
			t.Fatalf("ParseSSEStream() chunk = %+v, want nil", chunk)
		}
	})
}

func TestClient_HandleError(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		body       string
		wantMsg    string
	}{
		{
			name:       "bad request",
			statusCode: http.StatusBadRequest,
			body:       `{"message": "Invalid API key", "type": "invalid_request_error"}`,
			wantMsg:    "Invalid API key",
		},
		{
			name:       "rate limit",
			statusCode: http.StatusTooManyRequests,
			body:       `{"message": "Rate limit exceeded", "type": "rate_limit_error"}`,
			wantMsg:    "Rate limit exceeded",
		},
		{
			name:       "server error",
			statusCode: http.StatusInternalServerError,
			body:       `{"message": "Internal server error", "type": "server_error"}`,
			wantMsg:    "Internal server error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newTestServer(t, tt.statusCode, tt.body, nil)
			defer server.Close()

			client := newTestClient(server.URL)
			req, err := http.NewRequest(http.MethodGet, server.URL, nil)
			if err != nil {
				t.Fatalf("http.NewRequest() error = %v", err)
			}

			resp, err := client.HTTPClient.Do(req)
			if err != nil {
				t.Fatalf("HTTPClient.Do() error = %v", err)
			}
			defer resp.Body.Close()

			err = client.HandleError(resp)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tt.wantMsg) {
				t.Errorf("error = %v, want containing %v", err, tt.wantMsg)
			}
		})
	}
}

func TestNewMessageFunctions(t *testing.T) {
	t.Run("NewUserMessage", func(t *testing.T) {
		msg := nexosapi.NewUserMessage("Hello")
		if msg.Role != nexosapi.RoleUser {
			t.Errorf("Role = %v, want %v", msg.Role, nexosapi.RoleUser)
		}

		content, ok := msg.Content.(string)
		if !ok || content != "Hello" {
			t.Errorf("Content = %v, want Hello", msg.Content)
		}
	})

	t.Run("NewSystemMessage", func(t *testing.T) {
		msg := nexosapi.NewSystemMessage("You are helpful")
		if msg.Role != nexosapi.RoleSystem {
			t.Errorf("Role = %v, want %v", msg.Role, nexosapi.RoleSystem)
		}
	})

	t.Run("NewAssistantMessage", func(t *testing.T) {
		msg := nexosapi.NewAssistantMessage("I can help")
		if msg.Role != nexosapi.RoleAssistant {
			t.Errorf("Role = %v, want %v", msg.Role, nexosapi.RoleAssistant)
		}
	})

	t.Run("NewToolMessage", func(t *testing.T) {
		msg := nexosapi.NewToolMessage("tool result", "tool_call_id")
		if msg.Role != nexosapi.RoleTool {
			t.Errorf("Role = %v, want %v", msg.Role, nexosapi.RoleTool)
		}
		if msg.ToolCallID != "tool_call_id" {
			t.Errorf("ToolCallID = %v, want tool_call_id", msg.ToolCallID)
		}
	})

	t.Run("NewDeveloperMessage", func(t *testing.T) {
		msg := nexosapi.NewDeveloperMessage("developer text")
		if msg.Role != nexosapi.RoleDeveloper {
			t.Errorf("Role = %v, want %v", msg.Role, nexosapi.RoleDeveloper)
		}
	})
}

func TestNewFunctionTool(t *testing.T) {
	tool := nexosapi.NewFunctionTool(
		"get_weather",
		"Get the weather for a location",
		map[string]any{
			"type": "object",
			"properties": map[string]any{
				"location": map[string]any{"type": "string"},
			},
		},
	)

	if tool.Type != "function" {
		t.Errorf("Type = %v, want function", tool.Type)
	}
	if tool.Function.Name != "get_weather" {
		t.Errorf("Name = %v, want get_weather", tool.Function.Name)
	}
	if tool.Function.Description != "Get the weather for a location" {
		t.Errorf("Description = %v, want Get the weather for a location", tool.Function.Description)
	}
}

func TestParseToolArguments(t *testing.T) {
	type Args struct {
		Location string `json:"location"`
	}

	toolCall := nexosapi.ToolCall{
		ID:   "call_123",
		Type: "function",
		Function: nexosapi.ToolFunction{
			Name:      "get_weather",
			Arguments: `{"location":"San Francisco"}`,
		},
	}

	args, err := nexosapi.ParseToolArguments[Args](toolCall)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if args.Location != "San Francisco" {
		t.Errorf("Location = %v, want San Francisco", args.Location)
	}
}

func TestResponseCreatedTime(t *testing.T) {
	resp := &nexosapi.ChatCompletionResponse{Created: 1700000000}
	want := time.Unix(1700000000, 0)

	if got := resp.CreatedTime(); !got.Equal(want) {
		t.Errorf("CreatedTime() = %v, want %v", got, want)
	}
}

func TestChatCompletionRequest_Marshal(t *testing.T) {
	req := newTestChatRequest("Hello")

	data, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	jsonData := string(data)
	if !strings.Contains(jsonData, `"model":"gpt-4o"`) {
		t.Errorf("expected model in JSON, got: %s", jsonData)
	}
	if !strings.Contains(jsonData, `"content":"Hello"`) {
		t.Errorf("expected content in JSON, got: %s", jsonData)
	}
}
