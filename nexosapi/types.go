package nexosapi

import "time"

type ChatCompletionRequest struct {
	Model               string               `json:"model"`
	Messages            []ChatMessage        `json:"messages"`
	Store               *bool                `json:"store,omitempty"`
	Metadata            map[string]string    `json:"metadata,omitempty"`
	FrequencyPenalty    *float64             `json:"frequency_penalty,omitempty"`
	LogitBias           map[string]int       `json:"logit_bias,omitempty"`
	LogProbs            *bool                `json:"logprobs,omitempty"`
	TopLogProbs         *int                 `json:"top_logprobs,omitempty"`
	MaxTokens           *int                 `json:"max_tokens,omitempty"`
	MaxCompletionTokens *int                 `json:"max_completion_tokens,omitempty"`
	N                   *int                 `json:"n,omitempty"`
	Modalities          []string             `json:"modalities,omitempty"`
	Prediction          *PredictionContent   `json:"prediction,omitempty"`
	Audio               *AudioParams         `json:"audio,omitempty"`
	PresencePenalty     *float64             `json:"presence_penalty,omitempty"`
	ResponseFormat      *ResponseFormat      `json:"response_format,omitempty"`
	Seed                *int64               `json:"seed,omitempty"`
	ServiceTier         *string              `json:"service_tier,omitempty"`
	Stop                any                  `json:"stop,omitempty"`
	Stream              *bool                `json:"stream,omitempty"`
	StreamOptions       *StreamOptions       `json:"stream_options,omitempty"`
	Temperature         *float64             `json:"temperature,omitempty"`
	TopP                *float64             `json:"top_p,omitempty"`
	Tools               []Tool               `json:"tools,omitempty"`
	ToolChoice          any                  `json:"tool_choice,omitempty"`
	ParallelToolCalls   *bool                `json:"parallel_tool_calls,omitempty"`
	FunctionCall        any                  `json:"function_call,omitempty"`
	Functions           []FunctionDefinition `json:"functions,omitempty"`
	Thinking            *ThinkingConfig      `json:"thinking,omitempty"`
	ReasoningEffort     *string              `json:"reasoning_effort,omitempty"`
	Verbosity           *string              `json:"verbosity,omitempty"`
}

type ChatMessage interface {
	GetRole() string
}

const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"
	RoleDeveloper = "developer"
	RoleFunction  = "function"
)

type SystemMessage struct {
	Content string  `json:"content"`
	Role    string  `json:"role"`
	Name    *string `json:"name,omitempty"`
}

func (m SystemMessage) GetRole() string { return m.Role }

type DeveloperMessage struct {
	Content string  `json:"content"`
	Role    string  `json:"role"`
	Name    *string `json:"name,omitempty"`
}

func (m DeveloperMessage) GetRole() string { return m.Role }

type UserMessage struct {
	Content any     `json:"content"`
	Role    string  `json:"role"`
	Name    *string `json:"name,omitempty"`
}

func (m UserMessage) GetRole() string { return m.Role }

type AssistantMessage struct {
	Content      any            `json:"content,omitempty"`
	Refusal      *string        `json:"refusal,omitempty"`
	Role         string         `json:"role"`
	Name         *string        `json:"name,omitempty"`
	Audio        *AudioResponse `json:"audio,omitempty"`
	ToolCalls    []ToolCall     `json:"tool_calls,omitempty"`
	FunctionCall *FunctionCall  `json:"function_call,omitempty"`
}

func (m AssistantMessage) GetRole() string { return m.Role }

type ToolMessage struct {
	Content    any    `json:"content"`
	Role       string `json:"role"`
	ToolCallID string `json:"tool_call_id"`
}

func (m ToolMessage) GetRole() string { return m.Role }

type FunctionMessage struct {
	Content any    `json:"content"`
	Role    string `json:"role"`
	Name    string `json:"name"`
}

func (m FunctionMessage) GetRole() string { return m.Role }

type ContentPart interface {
	GetPartType() string
}

type TextContentPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func (p TextContentPart) GetPartType() string { return p.Type }

type ImageContentPart struct {
	Type     string    `json:"type"`
	ImageURL *ImageURL `json:"image_url,omitempty"`
}

func (p ImageContentPart) GetPartType() string { return p.Type }

type ImageURL struct {
	URL    string `json:"url"`
	Detail string `json:"detail,omitempty"`
}

type AudioContentPart struct {
	Type       string      `json:"type"`
	InputAudio *InputAudio `json:"input_audio,omitempty"`
}

func (p AudioContentPart) GetPartType() string { return p.Type }

type InputAudio struct {
	Data   string `json:"data"`
	Format string `json:"format"`
}

type AudioParams struct {
	Voice  string `json:"voice"`
	Format string `json:"format"`
}

type AudioResponse struct {
	ID         string `json:"id"`
	ExpiresAt  int64  `json:"expires_at"`
	Data       string `json:"data"`
	Transcript string `json:"transcript"`
}

type PredictionContent struct {
	Type    string `json:"type"`
	Content any    `json:"content"`
}

type ResponseFormat struct {
	Type       string            `json:"type"`
	JSONSchema *JSONSchemaConfig `json:"json_schema,omitempty"`
}

type JSONSchemaConfig struct {
	Description string `json:"description,omitempty"`
	Name        string `json:"name"`
	Schema      any    `json:"schema,omitempty"`
	Strict      *bool  `json:"strict,omitempty"`
}

type StreamOptions struct {
	IncludeUsage bool `json:"include_usage,omitempty"`
}

type Tool struct {
	Type      string           `json:"type"`
	Function  *FunctionObject  `json:"function,omitempty"`
	WebSearch *WebSearchConfig `json:"web_search,omitempty"`
	RAG       *RAGConfig       `json:"rag,omitempty"`
	TikaOCR   *OCRConfig       `json:"tika_ocr,omitempty"`
}

type FunctionObject struct {
	Description string `json:"description,omitempty"`
	Name        string `json:"name"`
	Parameters  any    `json:"parameters,omitempty"`
	Strict      *bool  `json:"strict,omitempty"`
}

type FunctionDefinition struct {
	Description string `json:"description,omitempty"`
	Name        string `json:"name"`
	Parameters  any    `json:"parameters,omitempty"`
}

type ToolChoice struct {
	Type     string         `json:"type"`
	Function FunctionChoice `json:"function"`
}

type FunctionChoice struct {
	Name string `json:"name"`
}

type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

type ToolFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type WebSearchConfig struct {
	SearchContextSize string        `json:"search_context_size,omitempty"`
	UserLocation      *UserLocation `json:"user_location,omitempty"`
	MCP               *WebSearchMCP `json:"mcp,omitempty"`
}

type UserLocation struct {
	Type     string `json:"type"`
	City     string `json:"city,omitempty"`
	Country  string `json:"country,omitempty"`
	Region   string `json:"region,omitempty"`
	Timezone string `json:"timezone,omitempty"`
}

type WebSearchMCP struct {
	Type    string `json:"type"`
	Options any    `json:"options,omitempty"`
}

type RAGConfig struct {
	MCP *RAGMCP `json:"mcp,omitempty"`
}

type RAGMCP struct {
	CollectionUUID string   `json:"collection_uuid"`
	Query          string   `json:"query,omitempty"`
	Threshold      *float64 `json:"threshold,omitempty"`
	TopN           *int     `json:"top_n,omitempty"`
	ModelUUID      string   `json:"model_uuid,omitempty"`
}

type OCRConfig struct {
	FileID string `json:"file_id"`
}

type ThinkingConfig struct {
	Type         string `json:"type,omitempty"`
	BudgetTokens *int   `json:"budget_tokens,omitempty"`
}

type ChatCompletionResponse struct {
	ID                string   `json:"id"`
	Choices           []Choice `json:"choices"`
	Created           int64    `json:"created"`
	Model             string   `json:"model"`
	ServiceTier       *string  `json:"service_tier,omitempty"`
	SystemFingerprint string   `json:"system_fingerprint,omitempty"`
	Object            string   `json:"object"`
	Usage             Usage    `json:"usage"`
}

type Choice struct {
	FinishReason FinishReason    `json:"finish_reason"`
	Index        int             `json:"index"`
	Message      ResponseMessage `json:"message"`
	LogProbs     *LogProbs       `json:"logprobs,omitempty"`
}

type FinishReason string

const (
	FinishReasonStop          FinishReason = "stop"
	FinishReasonLength        FinishReason = "length"
	FinishReasonToolCalls     FinishReason = "tool_calls"
	FinishReasonContentFilter FinishReason = "content_filter"
	FinishReasonFunctionCall  FinishReason = "function_call"
)

type ResponseMessage struct {
	Content      any            `json:"content,omitempty"`
	Refusal      *string        `json:"refusal,omitempty"`
	Role         string         `json:"role"`
	FunctionCall *FunctionCall  `json:"function_call,omitempty"`
	Audio        *AudioResponse `json:"audio,omitempty"`
	ToolCalls    []ToolCall     `json:"tool_calls,omitempty"`
	Annotations  []Annotation   `json:"annotations,omitempty"`
}

type Annotation struct {
	Type        string       `json:"type"`
	URLCitation *URLCitation `json:"url_citation,omitempty"`
}

type URLCitation struct {
	EndIndex   int    `json:"end_index"`
	StartIndex int    `json:"start_index"`
	Title      string `json:"title"`
	URL        string `json:"url"`
}

type LogProbs struct {
	Content []TokenLogProb `json:"content,omitempty"`
	Refusal []TokenLogProb `json:"refusal,omitempty"`
}

type TokenLogProb struct {
	Token       string       `json:"token"`
	LogProb     float64      `json:"logprob"`
	Bytes       []int        `json:"bytes,omitempty"`
	TopLogProbs []TopLogProb `json:"top_logprobs"`
}

type TopLogProb struct {
	Token   string  `json:"token"`
	LogProb float64 `json:"logprob"`
	Bytes   []int   `json:"bytes,omitempty"`
}

type Usage struct {
	PromptTokens      int                `json:"prompt_tokens"`
	CompletionTokens  int                `json:"completion_tokens"`
	TotalTokens       int                `json:"total_tokens"`
	CompletionDetails *CompletionDetails `json:"completion_tokens_details,omitempty"`
	PromptDetails     *PromptDetails     `json:"prompt_tokens_details,omitempty"`
}

type CompletionDetails struct {
	AcceptedPredictionTokens *int `json:"accepted_prediction_tokens,omitempty"`
	AudioTokens              *int `json:"audio_tokens,omitempty"`
	ReasoningTokens          *int `json:"reasoning_tokens,omitempty"`
	RejectedPredictionTokens *int `json:"rejected_prediction_tokens,omitempty"`
}

type PromptDetails struct {
	AudioTokens  *int `json:"audio_tokens,omitempty"`
	CachedTokens *int `json:"cached_tokens,omitempty"`
}

type ChatCompletionStreamResponse struct {
	ID                string         `json:"id"`
	Choices           []StreamChoice `json:"choices"`
	Created           int64          `json:"created"`
	Model             string         `json:"model"`
	ServiceTier       *string        `json:"service_tier,omitempty"`
	SystemFingerprint string         `json:"system_fingerprint,omitempty"`
	Object            string         `json:"object"`
	Usage             *Usage         `json:"usage,omitempty"`
}

type StreamChoice struct {
	FinishReason FinishReason `json:"finish_reason,omitempty"`
	Index        int          `json:"index"`
	Delta        StreamDelta  `json:"delta"`
	LogProbs     *LogProbs    `json:"logprobs,omitempty"`
}

type StreamDelta struct {
	Content      *string       `json:"content,omitempty"`
	Refusal      *string       `json:"refusal,omitempty"`
	Role         *string       `json:"role,omitempty"`
	FunctionCall *FunctionCall `json:"function_call,omitempty"`
	ToolCalls    []ToolCall    `json:"tool_calls,omitempty"`
}

func (r *ChatCompletionResponse) CreatedTime() time.Time {
	return time.Unix(r.Created, 0)
}

type APIError struct {
	Code    int    `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
	Type    string `json:"type,omitempty"`
}

func (e *APIError) Error() string {
	return e.Message
}

type Model struct {
	ID         string  `json:"id"`
	Object     string  `json:"object"`
	Created    int64   `json:"created"`
	OwnedBy    string  `json:"owned_by"`
	Permission []any   `json:"permission,omitempty"`
	Root       string  `json:"root,omitempty"`
	Parent     *string `json:"parent,omitempty"`
}

type ModelList struct {
	Object string  `json:"object"`
	Data   []Model `json:"data"`
}
