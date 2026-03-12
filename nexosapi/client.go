package nexosapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var ErrStreamEnd = errors.New("stream ended")

const (
	defaultBaseURL               = "https://api.nexos.ai"
	defaultTimeout               = 120 * time.Second
	streamScannerInitialBufSize  = 64 * 1024
	streamScannerMaxTokenBufSize = 1024 * 1024
)

type Client struct {
	HTTPClient *http.Client
	APIKey     string
	BaseURL    string
}

type Option func(*Client)

func WithHTTPClient(client *http.Client) Option {
	return func(c *Client) {
		c.HTTPClient = client
	}
}

func WithBaseURL(url string) Option {
	return func(c *Client) {
		c.BaseURL = url
	}
}

func NewClient(apiKey string, opts ...Option) *Client {
	c := &Client{
		APIKey:     apiKey,
		BaseURL:    defaultBaseURL,
		HTTPClient: &http.Client{Timeout: defaultTimeout},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

func (c *Client) Endpoint() string {
	if c.BaseURL == "" {
		return defaultBaseURL
	}
	return c.BaseURL
}

func (c *Client) Chat(ctx context.Context, req *ChatCompletionRequest) (*ChatCompletionResponse, error) {
	if req.Stream != nil && *req.Stream {
		return nil, errors.New("use ChatStream for streaming requests")
	}

	resp, doErr := c.doRequest(ctx, "POST", "/v1/chat/completions", req)
	if doErr != nil {
		return nil, doErr
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, c.handleError(resp)
	}

	var result ChatCompletionResponse
	decodeErr := json.NewDecoder(resp.Body).Decode(&result)
	if decodeErr != nil {
		return nil, fmt.Errorf("decode response: %w", decodeErr)
	}

	return &result, nil
}

func (c *Client) ChatStream(
	ctx context.Context,
	req *ChatCompletionRequest,
	handler func(*ChatCompletionStreamResponse) error,
) error {
	resp, err := c.doRequest(ctx, "POST", "/v1/chat/completions", streamingRequest(req))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return c.handleError(resp)
	}

	return readChatStream(ctx, resp.Body, handler)
}

func streamingRequest(req *ChatCompletionRequest) *ChatCompletionRequest {
	streamReq := *req
	stream := true
	streamReq.Stream = &stream
	return &streamReq
}

func newStreamScanner(body io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(
		make([]byte, 0, streamScannerInitialBufSize),
		streamScannerMaxTokenBufSize,
	)
	return scanner
}

func readChatStream(
	ctx context.Context,
	body io.Reader,
	handler func(*ChatCompletionStreamResponse) error,
) error {
	scanner := newStreamScanner(body)
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}

		chunk, done := parseStreamLine(scanner.Text())
		if done {
			return nil
		}
		if chunk == nil {
			continue
		}
		if err := handler(chunk); err != nil {
			return err
		}
		if streamFinished(chunk) {
			return nil
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read stream: %w", err)
	}

	return nil
}

func parseStreamLine(line string) (*ChatCompletionStreamResponse, bool) {
	line = strings.TrimSpace(line)
	if line == "" || !strings.HasPrefix(line, "data:") {
		return nil, false
	}

	chunk, err := ParseSSEStream(line)
	if err != nil {
		return nil, errors.Is(err, ErrStreamEnd)
	}

	return chunk, false
}

func streamFinished(chunk *ChatCompletionStreamResponse) bool {
	return len(chunk.Choices) > 0 && chunk.Choices[0].FinishReason != ""
}

func (c *Client) ChatSimple(ctx context.Context, model, message string) (*ChatCompletionResponse, error) {
	req := &ChatCompletionRequest{
		Model: model,
		Messages: []ChatMessage{
			NewUserMessage(message),
		},
	}
	return c.Chat(ctx, req)
}

func (c *Client) ListModels(ctx context.Context) (*ModelList, error) {
	resp, doErr := c.doRequest(ctx, "GET", "/v1/models", nil)
	if doErr != nil {
		return nil, doErr
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, c.handleError(resp)
	}

	var result ModelList
	decodeErr := json.NewDecoder(resp.Body).Decode(&result)
	if decodeErr != nil {
		return nil, fmt.Errorf("decode response: %w", decodeErr)
	}

	return &result, nil
}

func (c *Client) GetModel(ctx context.Context, modelID string) (*Model, error) {
	resp, doErr := c.doRequest(ctx, "GET", "/v1/models/"+modelID, nil)
	if doErr != nil {
		return nil, doErr
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, c.handleError(resp)
	}

	var result Model
	decodeErr := json.NewDecoder(resp.Body).Decode(&result)
	if decodeErr != nil {
		return nil, fmt.Errorf("decode response: %w", decodeErr)
	}

	return &result, nil
}

func (c *Client) doRequest(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var bodyReader io.Reader
	if body != nil {
		data, marshalErr := json.Marshal(body)
		if marshalErr != nil {
			return nil, fmt.Errorf("marshal request: %w", marshalErr)
		}
		bodyReader = bytes.NewReader(data)
	}

	url := c.Endpoint() + path
	req, reqErr := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if reqErr != nil {
		return nil, fmt.Errorf("create request: %w", reqErr)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	return c.HTTPClient.Do(req)
}

func (c *Client) handleError(resp *http.Response) error {
	body, _ := io.ReadAll(resp.Body)

	var apiErr APIError
	if json.Unmarshal(body, &apiErr) == nil && apiErr.Message != "" {
		return &apiErr
	}

	return fmt.Errorf("API error (%d): %s", resp.StatusCode, string(body))
}

func NewSystemMessage(content string) SystemMessage {
	return SystemMessage{
		Content: content,
		Role:    RoleSystem,
	}
}

func NewUserMessage(content string) UserMessage {
	return UserMessage{
		Content: content,
		Role:    RoleUser,
	}
}

func NewAssistantMessage(content string) AssistantMessage {
	return AssistantMessage{
		Content: content,
		Role:    RoleAssistant,
	}
}

func NewToolMessage(content, toolCallID string) ToolMessage {
	return ToolMessage{
		Content:    content,
		Role:       RoleTool,
		ToolCallID: toolCallID,
	}
}

func NewDeveloperMessage(content string) DeveloperMessage {
	return DeveloperMessage{
		Content: content,
		Role:    RoleDeveloper,
	}
}

func NewFunctionTool(name, description string, parameters any) Tool {
	return Tool{
		Type: "function",
		Function: &FunctionObject{
			Name:        name,
			Description: description,
			Parameters:  parameters,
		},
	}
}

func ParseToolArguments[T any](tc ToolCall) (*T, error) {
	var args T
	if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
		return nil, fmt.Errorf("parse tool arguments: %w", err)
	}
	return &args, nil
}

type StreamHandler func(*ChatCompletionStreamResponse) error

func ParseSSEStream(data string) (*ChatCompletionStreamResponse, error) {
	line := strings.TrimSpace(data)
	if !strings.HasPrefix(line, "data:") {
		return nil, fmt.Errorf("parse SSE: invalid event %q", data)
	}

	payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
	if payload == "[DONE]" {
		return nil, ErrStreamEnd
	}

	var chunk ChatCompletionStreamResponse
	if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
		return nil, fmt.Errorf("parse SSE: %w", err)
	}

	return &chunk, nil
}

func (c *Client) HandleError(resp *http.Response) error {
	return c.handleError(resp)
}
