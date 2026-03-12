package handlers_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"telegram-bot/contextstrategy"
	"telegram-bot/db"
	"telegram-bot/handlers"
	"telegram-bot/nexosapi"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

const testChatID int64 = 12345

type MockStore struct {
	mock.Mock
}

func (m *MockStore) SaveAPIKey(ctx context.Context, chatID int64, apiKey string) error {
	args := m.Called(ctx, chatID, apiKey)
	return args.Error(0)
}

func (m *MockStore) GetAPIKey(ctx context.Context, chatID int64) (string, error) {
	args := m.Called(ctx, chatID)
	return args.String(0), args.Error(1)
}

func (m *MockStore) SaveModel(ctx context.Context, chatID int64, model string) error {
	args := m.Called(ctx, chatID, model)
	return args.Error(0)
}

func (m *MockStore) GetModel(ctx context.Context, chatID int64) (string, error) {
	args := m.Called(ctx, chatID)
	return args.String(0), args.Error(1)
}

func (m *MockStore) SaveMessage(ctx context.Context, chatID int64, role, content string) error {
	args := m.Called(ctx, chatID, role, content)
	return args.Error(0)
}

func (m *MockStore) GetMessages(ctx context.Context, chatID int64, since time.Time) ([]db.Message, error) {
	args := m.Called(ctx, chatID, since)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]db.Message), args.Error(1)
}

func (m *MockStore) DeleteMessages(ctx context.Context, chatID int64) error {
	args := m.Called(ctx, chatID)
	return args.Error(0)
}

type MockSender struct {
	mock.Mock
}

func (m *MockSender) SendMessage(ctx context.Context, params *bot.SendMessageParams) (*models.Message, error) {
	args := m.Called(ctx, params)
	return args.Get(0).(*models.Message), args.Error(1)
}

func (m *MockSender) SendChatAction(ctx context.Context, params *bot.SendChatActionParams) (bool, error) {
	args := m.Called(ctx, params)
	return args.Bool(0), args.Error(1)
}

func (m *MockSender) EditMessageText(ctx context.Context, params *bot.EditMessageTextParams) (*models.Message, error) {
	args := m.Called(ctx, params)
	return args.Get(0).(*models.Message), args.Error(1)
}

func (m *MockSender) AnswerCallbackQuery(ctx context.Context, params *bot.AnswerCallbackQueryParams) (bool, error) {
	args := m.Called(ctx, params)
	return args.Bool(0), args.Error(1)
}

type StubNexosClient struct {
	chatStreamFunc func(
		ctx context.Context,
		req *nexosapi.ChatCompletionRequest,
		handler func(*nexosapi.ChatCompletionStreamResponse) error,
	) error
	listModelsFunc func(ctx context.Context) (*nexosapi.ModelList, error)
}

func (c *StubNexosClient) ChatStream(
	ctx context.Context,
	req *nexosapi.ChatCompletionRequest,
	handler func(*nexosapi.ChatCompletionStreamResponse) error,
) error {
	if c.chatStreamFunc == nil {
		return errors.New("unexpected ChatStream call")
	}
	return c.chatStreamFunc(ctx, req, handler)
}

func (c *StubNexosClient) ListModels(ctx context.Context) (*nexosapi.ModelList, error) {
	if c.listModelsFunc == nil {
		return nil, errors.New("unexpected ListModels call")
	}
	return c.listModelsFunc(ctx)
}

func newTestHandler(opts ...handlers.BotOption) (*handlers.BotHandlers, *MockStore, *MockSender) {
	store := new(MockStore)
	sender := new(MockSender)
	h := handlers.NewBotHandlers(store, opts...)
	h.SetSender(sender)
	return h, store, sender
}

func newUpdate(text string) *models.Update {
	return &models.Update{
		Message: &models.Message{
			Chat: models.Chat{ID: testChatID},
			Text: text,
		},
	}
}

func newCallbackUpdate(callbackID, data string, messageID int, text string, modelList []string) *models.Update {
	var replyMarkup *models.InlineKeyboardMarkup
	if len(modelList) > 0 {
		keyboard := make([][]models.InlineKeyboardButton, 0, len(modelList))
		for i, model := range modelList {
			keyboard = append(keyboard, []models.InlineKeyboardButton{{
				Text:         model,
				CallbackData: handlers.ModelCallbackPrefix + strconv.Itoa(i),
			}})
		}
		replyMarkup = &models.InlineKeyboardMarkup{InlineKeyboard: keyboard}
	}

	return &models.Update{
		CallbackQuery: &models.CallbackQuery{
			ID:   callbackID,
			Data: data,
			From: models.User{ID: testChatID},
			Message: models.MaybeInaccessibleMessage{
				Type: models.MaybeInaccessibleMessageTypeMessage,
				Message: &models.Message{
					ID:          messageID,
					Chat:        models.Chat{ID: testChatID},
					Text:        text,
					ReplyMarkup: replyMarkup,
				},
			},
		},
	}
}

func nilMessageUpdate() *models.Update {
	return &models.Update{Message: nil}
}

func expectSendMessage(ctx context.Context, sender *MockSender, text string) {
	expectSendMessageMatching(ctx, sender, func(params *bot.SendMessageParams) bool {
		return params.ChatID == testChatID && params.Text == text
	})
}

func expectSendMessageMatching(
	ctx context.Context,
	sender *MockSender,
	match func(*bot.SendMessageParams) bool,
) *mock.Call {
	return sender.On("SendMessage", ctx, mock.MatchedBy(match)).Return(&models.Message{}, nil).Once()
}

func mainMenuRows() [][]string {
	return [][]string{
		{handlers.MenuButtonHelp},
		{handlers.MenuButtonSetAPIKey, handlers.MenuButtonGetAPIKey},
		{handlers.MenuButtonSetModel, handlers.MenuButtonGetModel, handlers.MenuButtonListModels},
	}
}

func hasKeyboardRows(markup models.ReplyMarkup, rows [][]string) bool {
	keyboard, ok := markup.(*models.ReplyKeyboardMarkup)
	if !ok || keyboard == nil || len(keyboard.Keyboard) != len(rows) {
		return false
	}

	for rowIndex, wantRow := range rows {
		gotRow := keyboard.Keyboard[rowIndex]
		if len(gotRow) != len(wantRow) {
			return false
		}

		for buttonIndex, wantText := range wantRow {
			if gotRow[buttonIndex].Text != wantText {
				return false
			}
		}
	}

	return true
}

func hasInlineButton(markup models.ReplyMarkup, text, callbackData string) bool {
	keyboard, ok := markup.(*models.InlineKeyboardMarkup)
	if !ok || keyboard == nil {
		return false
	}

	for _, row := range keyboard.InlineKeyboard {
		for _, button := range row {
			if button.Text == text && button.CallbackData == callbackData {
				return true
			}
		}
	}

	return false
}

func expectChatAction(ctx context.Context, sender *MockSender) {
	sender.On("SendChatAction", ctx, mock.MatchedBy(func(params *bot.SendChatActionParams) bool {
		return params.ChatID == testChatID && params.Action == "typing"
	})).Return(true, nil).Once()
}

func expectEditMessage(ctx context.Context, sender *MockSender, messageID int, text string) {
	sender.On("EditMessageText", ctx, mock.MatchedBy(func(params *bot.EditMessageTextParams) bool {
		return params.ChatID == testChatID && params.MessageID == messageID && params.Text == text
	})).Return(&models.Message{ID: messageID}, nil).Once()
}

func expectAnswerCallback(ctx context.Context, sender *MockSender, callbackID, text string) {
	sender.On("AnswerCallbackQuery", ctx, mock.MatchedBy(func(params *bot.AnswerCallbackQueryParams) bool {
		return params.CallbackQueryID == callbackID && params.Text == text
	})).Return(true, nil).Once()
}

func chatMessageContent(t *testing.T, message nexosapi.ChatMessage) string {
	t.Helper()

	switch msg := message.(type) {
	case nexosapi.UserMessage:
		content, ok := msg.Content.(string)
		if !ok {
			t.Fatalf("UserMessage content type = %T, want string", msg.Content)
		}
		return content
	case nexosapi.SystemMessage:
		return msg.Content
	case nexosapi.AssistantMessage:
		content, ok := msg.Content.(string)
		if !ok {
			t.Fatalf("AssistantMessage content type = %T, want string", msg.Content)
		}
		return content
	default:
		t.Fatalf("unexpected chat message type %T", message)
		return ""
	}
}

func TestMaskAPIKey(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "short key", input: "abc", want: "abc***abc"},
		{name: "exactly 8 characters", input: "abcdefgh", want: "abcdefgh"},
		{name: "9 characters", input: "abcdefghi", want: "abcd*fghi"},
		{name: "long key", input: "my-super-secret-api-key-12345", want: "my-s*********************2345"},
		{name: "16 character key", input: "1234567890abcdef", want: "1234********cdef"},
		{name: "empty string", input: "", want: "***"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, handlers.MaskAPIKey(tt.input))
		})
	}
}

func TestParseAPIKeyFromMessage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		message   string
		wantKey   string
		wantEmpty bool
	}{
		{name: "valid key", message: "/apikey sk-12345", wantKey: "sk-12345"},
		{name: "trailing spaces", message: "/apikey sk-12345 ", wantKey: "sk-12345"},
		{name: "no key", message: "/apikey", wantEmpty: true},
		{name: "only spaces", message: "/apikey ", wantEmpty: true},
		{name: "multiple spaces", message: "/apikey  nexos-test123", wantKey: "nexos-test123"},
		{name: "special chars", message: "/apikey nexos-test_123", wantKey: "nexos-test_123"},
		{name: "button label", message: handlers.MenuButtonSetAPIKey, wantEmpty: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			key, isEmpty := handlers.ParseAPIKeyFromMessage(tt.message)
			assert.Equal(t, tt.wantEmpty, isEmpty)
			assert.Equal(t, tt.wantKey, key)
		})
	}
}

func TestParseModelFromMessage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		message   string
		wantModel string
		wantEmpty bool
	}{
		{name: "valid model", message: "/model GPT 5.1", wantModel: "GPT 5.1"},
		{name: "trailing spaces", message: "/model GPT 5.1 ", wantModel: "GPT 5.1"},
		{name: "no model", message: "/model", wantEmpty: true},
		{name: "only spaces", message: "/model ", wantEmpty: true},
		{name: "button label", message: handlers.MenuButtonSetModel, wantEmpty: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			model, isEmpty := handlers.ParseModelFromMessage(tt.message)
			assert.Equal(t, tt.wantEmpty, isEmpty)
			assert.Equal(t, tt.wantModel, model)
		})
	}
}

func TestFormatGetAPIKeyResponse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		apiKey string
		want   string
	}{
		{name: "empty", apiKey: "", want: "You haven't set an API key yet. Use /apikey <your_key> to set one."},
		{name: "set", apiKey: "sk-1234567890abcdef", want: "Your API key is set: sk-1***********cdef"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, handlers.FormatGetAPIKeyResponse(tt.apiKey))
		})
	}
}

func TestNewBotHandlers(t *testing.T) {
	t.Parallel()

	assert.NotNil(t, handlers.NewBotHandlers(new(MockStore)))
}

func TestBotHandlers_DefaultHandler(t *testing.T) {
	t.Parallel()

	t.Run("no-op for text messages", func(t *testing.T) {
		t.Parallel()

		h, _, _ := newTestHandler()
		h.DefaultHandler(context.Background(), nil, newUpdate("hello"))
	})

	t.Run("handles nil message", func(t *testing.T) {
		t.Parallel()

		h := handlers.NewBotHandlers(new(MockStore))
		h.DefaultHandler(context.Background(), nil, nilMessageUpdate())
	})
}

func TestBotHandlers_StartHandler(t *testing.T) {
	t.Parallel()

	t.Run("sends welcome", func(t *testing.T) {
		t.Parallel()

		h, _, sender := newTestHandler()
		ctx := context.Background()

		expectSendMessageMatching(ctx, sender, func(params *bot.SendMessageParams) bool {
			return params.ChatID == testChatID &&
				params.Text == handlers.MsgWelcome &&
				hasKeyboardRows(params.ReplyMarkup, mainMenuRows())
		})

		h.StartHandler(ctx, nil, newUpdate(""))
		sender.AssertExpectations(t)
	})

	t.Run("handles nil", func(t *testing.T) {
		t.Parallel()

		h := handlers.NewBotHandlers(new(MockStore))
		h.StartHandler(context.Background(), nil, nilMessageUpdate())
	})
}

func TestBotHandlers_HelpHandler(t *testing.T) {
	t.Parallel()

	t.Run("sends help", func(t *testing.T) {
		t.Parallel()

		h, _, sender := newTestHandler()
		ctx := context.Background()

		expectSendMessageMatching(ctx, sender, func(params *bot.SendMessageParams) bool {
			return params.ChatID == testChatID &&
				params.Text == handlers.MsgHelp &&
				hasKeyboardRows(params.ReplyMarkup, mainMenuRows())
		})

		h.HelpHandler(ctx, nil, newUpdate(""))
		sender.AssertExpectations(t)
	})

	t.Run("handles nil", func(t *testing.T) {
		t.Parallel()

		h := handlers.NewBotHandlers(new(MockStore))
		h.HelpHandler(context.Background(), nil, nilMessageUpdate())
	})
}

func TestBotHandlers_APIKeyHandler(t *testing.T) {
	t.Parallel()

	t.Run("saves successfully", func(t *testing.T) {
		t.Parallel()

		h, store, sender := newTestHandler()
		ctx := context.Background()
		apiKey := "nexos-test123"

		store.On("SaveAPIKey", ctx, testChatID, apiKey).Return(nil).Once()
		expectSendMessage(ctx, sender, handlers.MsgAPIKeySaved)

		h.APIKeyHandler(ctx, nil, newUpdate("/apikey "+apiKey))
		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("missing arg", func(t *testing.T) {
		t.Parallel()

		h, _, sender := newTestHandler()
		ctx := context.Background()

		expectSendMessage(ctx, sender, handlers.MsgAPIKeyMissingArg)

		h.APIKeyHandler(ctx, nil, newUpdate("/apikey"))
		sender.AssertExpectations(t)
	})

	t.Run("menu button shows usage prompt", func(t *testing.T) {
		t.Parallel()

		h, _, sender := newTestHandler()
		ctx := context.Background()

		expectSendMessage(ctx, sender, handlers.MsgAPIKeyMissingArg)

		h.APIKeyHandler(ctx, nil, newUpdate(handlers.MenuButtonSetAPIKey))
		sender.AssertExpectations(t)
	})

	t.Run("invalid format", func(t *testing.T) {
		t.Parallel()

		h, _, sender := newTestHandler()
		ctx := context.Background()

		expectSendMessage(ctx, sender, handlers.MsgAPIKeyInvalid)

		h.APIKeyHandler(ctx, nil, newUpdate("/apikey sk-invalid-format"))
		sender.AssertExpectations(t)
	})

	t.Run("store error", func(t *testing.T) {
		t.Parallel()

		h, store, sender := newTestHandler()
		ctx := context.Background()
		apiKey := "nexos-test123"

		store.On("SaveAPIKey", ctx, testChatID, apiKey).Return(errors.New("db error")).Once()
		expectSendMessage(ctx, sender, handlers.MsgAPIKeySaveError)

		h.APIKeyHandler(ctx, nil, newUpdate("/apikey "+apiKey))
		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("handles nil", func(t *testing.T) {
		t.Parallel()

		h := handlers.NewBotHandlers(new(MockStore))
		h.APIKeyHandler(context.Background(), nil, nilMessageUpdate())
	})
}

func TestBotHandlers_ModelHandler(t *testing.T) {
	t.Parallel()

	t.Run("saves successfully", func(t *testing.T) {
		t.Parallel()

		h, store, sender := newTestHandler()
		ctx := context.Background()
		model := "GPT 5.1"

		store.On("SaveModel", ctx, testChatID, model).Return(nil).Once()
		expectSendMessage(ctx, sender, handlers.MsgModelSaved+model)

		h.ModelHandler(ctx, nil, newUpdate("/model "+model))
		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("missing arg", func(t *testing.T) {
		t.Parallel()

		h, _, sender := newTestHandler()
		ctx := context.Background()

		expectSendMessage(ctx, sender, handlers.MsgModelMissingArg)

		h.ModelHandler(ctx, nil, newUpdate("/model"))
		sender.AssertExpectations(t)
	})

	t.Run("menu button shows usage prompt", func(t *testing.T) {
		t.Parallel()

		h, _, sender := newTestHandler()
		ctx := context.Background()

		expectSendMessage(ctx, sender, handlers.MsgModelMissingArg)

		h.ModelHandler(ctx, nil, newUpdate(handlers.MenuButtonSetModel))
		sender.AssertExpectations(t)
	})

	t.Run("store error", func(t *testing.T) {
		t.Parallel()

		h, store, sender := newTestHandler()
		ctx := context.Background()
		model := "GPT 5.1"

		store.On("SaveModel", ctx, testChatID, model).Return(errors.New("db error")).Once()
		expectSendMessage(ctx, sender, handlers.MsgModelSaveError)

		h.ModelHandler(ctx, nil, newUpdate("/model "+model))
		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("handles nil", func(t *testing.T) {
		t.Parallel()

		h := handlers.NewBotHandlers(new(MockStore))
		h.ModelHandler(context.Background(), nil, nilMessageUpdate())
	})
}

func TestBotHandlers_GetAPIKeyHandler(t *testing.T) {
	t.Parallel()

	t.Run("returns masked key", func(t *testing.T) {
		t.Parallel()

		h, store, sender := newTestHandler()
		ctx := context.Background()
		apiKey := "sk-1234567890abcdef"

		store.On("GetAPIKey", ctx, testChatID).Return(apiKey, nil).Once()
		expectSendMessage(ctx, sender, handlers.FormatGetAPIKeyResponse(apiKey))

		h.GetAPIKeyHandler(ctx, nil, newUpdate(""))
		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("returns not set", func(t *testing.T) {
		t.Parallel()

		h, store, sender := newTestHandler()
		ctx := context.Background()

		store.On("GetAPIKey", ctx, testChatID).Return("", nil).Once()
		expectSendMessage(ctx, sender, handlers.FormatGetAPIKeyResponse(""))

		h.GetAPIKeyHandler(ctx, nil, newUpdate(""))
		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("store error", func(t *testing.T) {
		t.Parallel()

		h, store, sender := newTestHandler()
		ctx := context.Background()

		store.On("GetAPIKey", ctx, testChatID).Return("", errors.New("db error")).Once()
		expectSendMessage(ctx, sender, handlers.MsgAPIKeyGetError)

		h.GetAPIKeyHandler(ctx, nil, newUpdate(""))
		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("handles nil", func(t *testing.T) {
		t.Parallel()

		h := handlers.NewBotHandlers(new(MockStore))
		h.GetAPIKeyHandler(context.Background(), nil, nilMessageUpdate())
	})
}

func TestBotHandlers_GetModelHandler(t *testing.T) {
	t.Parallel()

	t.Run("returns current model", func(t *testing.T) {
		t.Parallel()

		h, store, sender := newTestHandler()
		ctx := context.Background()

		store.On("GetModel", ctx, testChatID).Return("gpt-4.1", nil).Once()
		expectSendMessage(ctx, sender, handlers.FormatGetModelResponse("gpt-4.1"))

		h.GetModelHandler(ctx, nil, newUpdate(""))
		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("returns not set", func(t *testing.T) {
		t.Parallel()

		h, store, sender := newTestHandler()
		ctx := context.Background()

		store.On("GetModel", ctx, testChatID).Return("", nil).Once()
		expectSendMessage(ctx, sender, handlers.FormatGetModelResponse(""))

		h.GetModelHandler(ctx, nil, newUpdate(""))
		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("store error", func(t *testing.T) {
		t.Parallel()

		h, store, sender := newTestHandler()
		ctx := context.Background()

		store.On("GetModel", ctx, testChatID).Return("", errors.New("db error")).Once()
		expectSendMessage(ctx, sender, handlers.MsgModelGetError)

		h.GetModelHandler(ctx, nil, newUpdate(""))
		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("handles nil", func(t *testing.T) {
		t.Parallel()

		h := handlers.NewBotHandlers(new(MockStore))
		h.GetModelHandler(context.Background(), nil, nilMessageUpdate())
	})
}

func TestBotHandlers_ClearHandler(t *testing.T) {
	t.Parallel()

	t.Run("clears successfully", func(t *testing.T) {
		t.Parallel()

		h, store, sender := newTestHandler()
		ctx := context.Background()

		store.On("DeleteMessages", ctx, testChatID).Return(nil).Once()
		expectSendMessage(ctx, sender, handlers.MsgCleared)

		h.ClearHandler(ctx, nil, newUpdate("/clear"))
		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("store error", func(t *testing.T) {
		t.Parallel()

		h, store, sender := newTestHandler()
		ctx := context.Background()

		store.On("DeleteMessages", ctx, testChatID).Return(errors.New("db error")).Once()
		expectSendMessage(ctx, sender, handlers.MsgClearError)

		h.ClearHandler(ctx, nil, newUpdate("/clear"))
		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("handles nil", func(t *testing.T) {
		t.Parallel()

		h := handlers.NewBotHandlers(new(MockStore))
		h.ClearHandler(context.Background(), nil, nilMessageUpdate())
	})
}

func TestBotHandlers_ChatHandler(t *testing.T) {
	t.Parallel()

	t.Run("streams chunks by editing a single telegram message", func(t *testing.T) {
		t.Parallel()

		ctx := context.Background()
		messageID := 987
		client := &StubNexosClient{
			chatStreamFunc: func(
				_ context.Context,
				req *nexosapi.ChatCompletionRequest,
				handler func(*nexosapi.ChatCompletionStreamResponse) error,
			) error {
				assert.Equal(t, "GPT 5.1", req.Model)
				assert.Len(t, req.Messages, 1)
				assert.Equal(t, nexosapi.RoleUser, req.Messages[0].GetRole())

				helloChunk := "Hello"
				worldChunk := " world"

				assert.NoError(t, handler(&nexosapi.ChatCompletionStreamResponse{
					Choices: []nexosapi.StreamChoice{{
						Delta: nexosapi.StreamDelta{Content: &helloChunk},
					}},
				}))
				assert.NoError(t, handler(&nexosapi.ChatCompletionStreamResponse{
					Choices: []nexosapi.StreamChoice{{
						Delta: nexosapi.StreamDelta{Content: &worldChunk},
					}},
				}))
				return nil
			},
		}

		h, store, sender := newTestHandler(
			handlers.WithMessageUpdateInterval(0),
			handlers.WithNexosClientFactory(func(apiKey string) handlers.NexosClient {
				assert.Equal(t, "nexos-user-key", apiKey)
				return client
			}),
		)

		store.On("GetAPIKey", ctx, testChatID).Return("nexos-user-key", nil).Once()
		store.On("GetModel", ctx, testChatID).Return("GPT 5.1", nil).Once()
		store.On("SaveMessage", ctx, testChatID, nexosapi.RoleUser, "hello").Return(nil).Once()
		store.On("SaveMessage", ctx, testChatID, nexosapi.RoleAssistant, "Hello world").Return(nil).Once()

		expectChatAction(ctx, sender)
		sender.On("SendMessage", ctx, mock.MatchedBy(func(params *bot.SendMessageParams) bool {
			return params.ChatID == testChatID && params.Text == handlers.MsgChatStreaming
		})).Return(&models.Message{ID: messageID}, nil).Once()
		expectEditMessage(ctx, sender, messageID, "Hello")
		expectEditMessage(ctx, sender, messageID, "Hello world")

		h.ChatHandler(ctx, nil, newUpdate("hello"))

		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("uses configured last-user-message context and maps bot replies to system", func(t *testing.T) {
		t.Parallel()

		ctx := context.Background()
		messageID := 988
		history := []db.Message{
			{Role: nexosapi.RoleUser, Content: "u1"},
			{Role: nexosapi.RoleAssistant, Content: "a1"},
			{Role: nexosapi.RoleUser, Content: "u2"},
			{Role: nexosapi.RoleAssistant, Content: "a2"},
		}
		response := "context aware"
		client := &StubNexosClient{
			chatStreamFunc: func(
				_ context.Context,
				req *nexosapi.ChatCompletionRequest,
				handler func(*nexosapi.ChatCompletionStreamResponse) error,
			) error {
				assert.Equal(t, "GPT 5.1", req.Model)
				if assert.Len(t, req.Messages, 3) {
					assert.Equal(t, nexosapi.RoleUser, req.Messages[0].GetRole())
					assert.Equal(t, "u2", chatMessageContent(t, req.Messages[0]))
					assert.Equal(t, nexosapi.RoleSystem, req.Messages[1].GetRole())
					assert.Equal(t, "a2", chatMessageContent(t, req.Messages[1]))
					assert.Equal(t, nexosapi.RoleUser, req.Messages[2].GetRole())
					assert.Equal(t, "u3", chatMessageContent(t, req.Messages[2]))
				}

				assert.NoError(t, handler(&nexosapi.ChatCompletionStreamResponse{
					Choices: []nexosapi.StreamChoice{{
						Delta: nexosapi.StreamDelta{Content: &response},
					}},
				}))
				return nil
			},
		}

		h, store, sender := newTestHandler(
			handlers.WithContextStrategy(contextstrategy.NewLastUserMessages(2)),
			handlers.WithMessageUpdateInterval(0),
			handlers.WithNexosClientFactory(func(apiKey string) handlers.NexosClient {
				assert.Equal(t, "nexos-user-key", apiKey)
				return client
			}),
		)

		store.On("GetAPIKey", ctx, testChatID).Return("nexos-user-key", nil).Once()
		store.On("GetModel", ctx, testChatID).Return("GPT 5.1", nil).Once()
		store.On("GetMessages", ctx, testChatID, mock.MatchedBy(func(since time.Time) bool {
			return since.IsZero()
		})).Return(history, nil).Once()
		store.On("SaveMessage", ctx, testChatID, nexosapi.RoleUser, "u3").Return(nil).Once()
		store.On("SaveMessage", ctx, testChatID, nexosapi.RoleAssistant, response).Return(nil).Once()

		expectChatAction(ctx, sender)
		sender.On("SendMessage", ctx, mock.MatchedBy(func(params *bot.SendMessageParams) bool {
			return params.ChatID == testChatID && params.Text == handlers.MsgChatStreaming
		})).Return(&models.Message{ID: messageID}, nil).Once()
		expectEditMessage(ctx, sender, messageID, response)

		h.ChatHandler(ctx, nil, newUpdate("u3"))

		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("handles stream errors before any chunk", func(t *testing.T) {
		t.Parallel()

		ctx := context.Background()
		messageID := 654
		client := &StubNexosClient{
			chatStreamFunc: func(
				_ context.Context,
				_ *nexosapi.ChatCompletionRequest,
				_ func(*nexosapi.ChatCompletionStreamResponse) error,
			) error {
				return errors.New("stream failed")
			},
		}

		h, store, sender := newTestHandler(
			handlers.WithMessageUpdateInterval(0),
			handlers.WithNexosClientFactory(func(apiKey string) handlers.NexosClient {
				assert.Equal(t, "nexos-user-key", apiKey)
				return client
			}),
		)

		store.On("GetAPIKey", ctx, testChatID).Return("nexos-user-key", nil).Once()
		store.On("GetModel", ctx, testChatID).Return("GPT 5.1", nil).Once()

		expectChatAction(ctx, sender)
		sender.On("SendMessage", ctx, mock.MatchedBy(func(params *bot.SendMessageParams) bool {
			return params.ChatID == testChatID && params.Text == handlers.MsgChatStreaming
		})).Return(&models.Message{ID: messageID}, nil).Once()
		expectEditMessage(ctx, sender, messageID, handlers.MsgChatAPIError)

		h.ChatHandler(ctx, nil, newUpdate("hello"))

		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("throttles message edits", func(t *testing.T) {
		t.Parallel()

		ctx := context.Background()
		messageID := 321
		client := &StubNexosClient{
			chatStreamFunc: func(
				_ context.Context,
				req *nexosapi.ChatCompletionRequest,
				handler func(*nexosapi.ChatCompletionStreamResponse) error,
			) error {
				assert.Equal(t, "GPT 5.1", req.Model)
				assert.Len(t, req.Messages, 1)
				assert.Equal(t, nexosapi.RoleUser, req.Messages[0].GetRole())

				helloChunk := "Hello"
				worldChunk := " world"

				assert.NoError(t, handler(&nexosapi.ChatCompletionStreamResponse{
					Choices: []nexosapi.StreamChoice{{
						Delta: nexosapi.StreamDelta{Content: &helloChunk},
					}},
				}))
				assert.NoError(t, handler(&nexosapi.ChatCompletionStreamResponse{
					Choices: []nexosapi.StreamChoice{{
						Delta: nexosapi.StreamDelta{Content: &worldChunk},
					}},
				}))
				return nil
			},
		}

		h, store, sender := newTestHandler(
			handlers.WithMessageUpdateInterval(time.Hour),
			handlers.WithNexosClientFactory(func(apiKey string) handlers.NexosClient {
				assert.Equal(t, "nexos-user-key", apiKey)
				return client
			}),
		)

		store.On("GetAPIKey", ctx, testChatID).Return("nexos-user-key", nil).Once()
		store.On("GetModel", ctx, testChatID).Return("GPT 5.1", nil).Once()
		store.On("SaveMessage", ctx, testChatID, nexosapi.RoleUser, "hello").Return(nil).Once()
		store.On("SaveMessage", ctx, testChatID, nexosapi.RoleAssistant, "Hello world").Return(nil).Once()

		expectChatAction(ctx, sender)
		sender.On("SendMessage", ctx, mock.MatchedBy(func(params *bot.SendMessageParams) bool {
			return params.ChatID == testChatID && params.Text == handlers.MsgChatStreaming
		})).Return(&models.Message{ID: messageID}, nil).Once()
		expectEditMessage(ctx, sender, messageID, "Hello")
		expectEditMessage(ctx, sender, messageID, "Hello world")

		h.ChatHandler(ctx, nil, newUpdate("hello"))

		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("splits streamed replies across multiple telegram messages", func(t *testing.T) {
		t.Parallel()

		ctx := context.Background()
		messageID := 432
		firstPart := strings.Repeat("a", 4096)
		secondPart := "bc"
		fullContent := firstPart + secondPart
		client := &StubNexosClient{
			chatStreamFunc: func(
				_ context.Context,
				req *nexosapi.ChatCompletionRequest,
				handler func(*nexosapi.ChatCompletionStreamResponse) error,
			) error {
				assert.Equal(t, "GPT 5.1", req.Model)
				assert.Len(t, req.Messages, 1)
				assert.Equal(t, nexosapi.RoleUser, req.Messages[0].GetRole())

				assert.NoError(t, handler(&nexosapi.ChatCompletionStreamResponse{
					Choices: []nexosapi.StreamChoice{{
						Delta: nexosapi.StreamDelta{Content: &firstPart},
					}},
				}))
				assert.NoError(t, handler(&nexosapi.ChatCompletionStreamResponse{
					Choices: []nexosapi.StreamChoice{{
						Delta: nexosapi.StreamDelta{Content: &secondPart},
					}},
				}))
				return nil
			},
		}

		h, store, sender := newTestHandler(
			handlers.WithMessageUpdateInterval(0),
			handlers.WithNexosClientFactory(func(apiKey string) handlers.NexosClient {
				assert.Equal(t, "nexos-user-key", apiKey)
				return client
			}),
		)

		store.On("GetAPIKey", ctx, testChatID).Return("nexos-user-key", nil).Once()
		store.On("GetModel", ctx, testChatID).Return("GPT 5.1", nil).Once()
		store.On("SaveMessage", ctx, testChatID, nexosapi.RoleUser, "hello").Return(nil).Once()
		store.On("SaveMessage", ctx, testChatID, nexosapi.RoleAssistant, fullContent).Return(nil).Once()

		expectChatAction(ctx, sender)
		sender.On("SendMessage", ctx, mock.MatchedBy(func(params *bot.SendMessageParams) bool {
			return params.ChatID == testChatID && params.Text == handlers.MsgChatStreaming
		})).Return(&models.Message{ID: messageID}, nil).Once()
		expectEditMessage(ctx, sender, messageID, firstPart)
		sender.On("SendMessage", ctx, mock.MatchedBy(func(params *bot.SendMessageParams) bool {
			return params.ChatID == testChatID && params.Text == secondPart
		})).Return(&models.Message{ID: messageID + 1}, nil).Once()

		h.ChatHandler(ctx, nil, newUpdate("hello"))

		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("no api key set", func(t *testing.T) {
		t.Parallel()

		h, store, sender := newTestHandler(
			handlers.WithNexosClientFactory(func(_ string) handlers.NexosClient {
				return &StubNexosClient{}
			}),
		)
		ctx := context.Background()

		store.On("GetAPIKey", ctx, testChatID).Return("", nil).Once()
		expectSendMessage(ctx, sender, handlers.MsgChatNoAPIKey)

		h.ChatHandler(ctx, nil, newUpdate("hello"))
		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("model not set", func(t *testing.T) {
		t.Parallel()

		h, store, sender := newTestHandler(
			handlers.WithNexosClientFactory(func(_ string) handlers.NexosClient {
				return &StubNexosClient{}
			}),
		)
		ctx := context.Background()

		store.On("GetAPIKey", ctx, testChatID).Return("nexos-user-key", nil).Once()
		store.On("GetModel", ctx, testChatID).Return("", nil).Once()
		expectSendMessage(ctx, sender, handlers.MsgModelNotSet)

		h.ChatHandler(ctx, nil, newUpdate("hello"))
		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("model lookup error", func(t *testing.T) {
		t.Parallel()

		h, store, sender := newTestHandler(
			handlers.WithNexosClientFactory(func(_ string) handlers.NexosClient {
				return &StubNexosClient{}
			}),
		)
		ctx := context.Background()

		store.On("GetAPIKey", ctx, testChatID).Return("nexos-user-key", nil).Once()
		store.On("GetModel", ctx, testChatID).Return("", errors.New("db error")).Once()
		expectSendMessage(ctx, sender, handlers.MsgModelGetError)

		h.ChatHandler(ctx, nil, newUpdate("hello"))
		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("not configured", func(t *testing.T) {
		t.Parallel()

		h, _, sender := newTestHandler()
		ctx := context.Background()

		expectSendMessage(ctx, sender, handlers.MsgChatNotConfigured)

		h.ChatHandler(ctx, nil, newUpdate("hello"))
		sender.AssertExpectations(t)
	})

	t.Run("skips slash commands", func(t *testing.T) {
		t.Parallel()

		h, _, _ := newTestHandler()
		h.ChatHandler(context.Background(), nil, newUpdate("/unknown"))
	})
}

func TestBotHandlers_SelectModelHandler(t *testing.T) {
	t.Parallel()

	t.Run("saves model from callback button", func(t *testing.T) {
		t.Parallel()

		ctx := context.Background()
		callbackID := "cb-123"
		messageID := 99
		modelName := "gpt-4.1"
		client := &StubNexosClient{
			listModelsFunc: func(_ context.Context) (*nexosapi.ModelList, error) {
				return &nexosapi.ModelList{Data: []nexosapi.Model{{ID: "gpt-4.1"}, {ID: "claude-3.7-sonnet"}}}, nil
			},
		}
		h, store, sender := newTestHandler(handlers.WithNexosClientFactory(func(apiKey string) handlers.NexosClient {
			assert.Equal(t, "nexos-user-key", apiKey)
			return client
		}))

		store.On("GetAPIKey", ctx, testChatID).Return("nexos-user-key", nil).Once()
		expectSendMessage(ctx, sender, handlers.MsgModelsLoading)
		expectSendMessageMatching(ctx, sender, func(params *bot.SendMessageParams) bool {
			return params.ChatID == testChatID && params.Text == handlers.MsgModelsPrompt
		}).Return(&models.Message{ID: messageID}, nil).Once()
		store.On("SaveModel", ctx, testChatID, modelName).Return(nil).Once()
		expectAnswerCallback(ctx, sender, callbackID, handlers.MsgModelSelected+modelName)
		expectSendMessage(ctx, sender, handlers.MsgModelSaved+modelName)

		h.ListModelsHandler(ctx, nil, newUpdate(""))
		h.SelectModelHandler(ctx, nil, newCallbackUpdate(
			callbackID, handlers.ModelCallbackPrefix+"0",
			messageID, handlers.MsgModelsPrompt, nil,
		))

		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("handles save error", func(t *testing.T) {
		t.Parallel()

		ctx := context.Background()
		callbackID := "cb-456"
		messageID := 99
		modelName := "gpt-4.1"
		client := &StubNexosClient{
			listModelsFunc: func(_ context.Context) (*nexosapi.ModelList, error) {
				return &nexosapi.ModelList{Data: []nexosapi.Model{{ID: "gpt-4.1"}, {ID: "claude-3.7-sonnet"}}}, nil
			},
		}
		h, store, sender := newTestHandler(handlers.WithNexosClientFactory(func(apiKey string) handlers.NexosClient {
			assert.Equal(t, "nexos-user-key", apiKey)
			return client
		}))

		store.On("GetAPIKey", ctx, testChatID).Return("nexos-user-key", nil).Once()
		expectSendMessage(ctx, sender, handlers.MsgModelsLoading)
		expectSendMessageMatching(ctx, sender, func(params *bot.SendMessageParams) bool {
			return params.ChatID == testChatID && params.Text == handlers.MsgModelsPrompt
		}).Return(&models.Message{ID: messageID}, nil).Once()
		store.On("SaveModel", ctx, testChatID, modelName).Return(errors.New("db error")).Once()
		expectAnswerCallback(ctx, sender, callbackID, handlers.MsgModelSaveError)
		expectSendMessage(ctx, sender, handlers.MsgModelSaveError)

		h.ListModelsHandler(ctx, nil, newUpdate(""))
		h.SelectModelHandler(ctx, nil, newCallbackUpdate(
			callbackID, handlers.ModelCallbackPrefix+"0",
			messageID, handlers.MsgModelsPrompt, nil,
		))

		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("expired menu sends refresh prompt", func(t *testing.T) {
		t.Parallel()

		ctx := context.Background()
		callbackID := "cb-789"
		messageID := 999

		h, _, sender := newTestHandler()

		expectAnswerCallback(ctx, sender, callbackID, handlers.MsgModelsExpired)
		expectSendMessage(ctx, sender, handlers.MsgModelsExpired)

		h.SelectModelHandler(ctx, nil, newCallbackUpdate(
			callbackID, handlers.ModelCallbackPrefix+"0",
			messageID, handlers.MsgModelsPrompt, nil,
		))

		sender.AssertExpectations(t)
	})
}

func TestValidateAPIKey(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		key  string
		want bool
	}{
		{name: "valid key", key: "nexos-abc123def456", want: true},
		{name: "valid short", key: "nexos-x", want: true},
		{name: "missing prefix", key: "sk-abc123", want: false},
		{name: "empty", key: "", want: false},
		{name: "just prefix", key: "nexos-", want: false},
		{name: "wrong prefix", key: "nxos-abc123", want: false},
		{name: "no dash", key: "nexosabc123", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, handlers.ValidateAPIKey(tt.key))
		})
	}
}

func TestBotHandlers_ListModelsHandler(t *testing.T) {
	t.Parallel()

	t.Run("handles nil", func(t *testing.T) {
		t.Parallel()

		h := handlers.NewBotHandlers(new(MockStore), handlers.WithNexosClient(nexosapi.NewClient("")))
		h.ListModelsHandler(context.Background(), nil, nilMessageUpdate())
	})

	t.Run("shows raw model id buttons", func(t *testing.T) {
		t.Parallel()

		ctx := context.Background()
		client := &StubNexosClient{
			listModelsFunc: func(_ context.Context) (*nexosapi.ModelList, error) {
				return &nexosapi.ModelList{Data: []nexosapi.Model{{ID: "gpt-4.1"}, {ID: "claude-3.7-sonnet"}}}, nil
			},
		}

		h, store, sender := newTestHandler(handlers.WithNexosClientFactory(func(apiKey string) handlers.NexosClient {
			assert.Equal(t, "nexos-user-key", apiKey)
			return client
		}))

		store.On("GetAPIKey", ctx, testChatID).Return("nexos-user-key", nil).Once()
		expectSendMessage(ctx, sender, handlers.MsgModelsLoading)
		expectSendMessageMatching(ctx, sender, func(params *bot.SendMessageParams) bool {
			return params.ChatID == testChatID &&
				params.Text == handlers.MsgModelsPrompt &&
				hasInlineButton(params.ReplyMarkup, "gpt-4.1", handlers.ModelCallbackPrefix+"0") &&
				hasInlineButton(params.ReplyMarkup, "claude-3.7-sonnet", handlers.ModelCallbackPrefix+"1")
		})

		h.ListModelsHandler(ctx, nil, newUpdate(""))
		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("no api key set", func(t *testing.T) {
		t.Parallel()

		h, store, sender := newTestHandler(handlers.WithNexosClient(nexosapi.NewClient("")))
		ctx := context.Background()

		store.On("GetAPIKey", ctx, testChatID).Return("", nil).Once()
		expectSendMessage(ctx, sender, handlers.MsgChatNoAPIKey)

		h.ListModelsHandler(ctx, nil, newUpdate(""))
		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("store error", func(t *testing.T) {
		t.Parallel()

		h, store, sender := newTestHandler(handlers.WithNexosClient(nexosapi.NewClient("")))
		ctx := context.Background()

		store.On("GetAPIKey", ctx, testChatID).Return("", errors.New("db error")).Once()
		expectSendMessage(ctx, sender, handlers.MsgModelsError)

		h.ListModelsHandler(ctx, nil, newUpdate(""))
		store.AssertExpectations(t)
		sender.AssertExpectations(t)
	})

	t.Run("no nexos client configured", func(t *testing.T) {
		t.Parallel()

		h, _, sender := newTestHandler()
		ctx := context.Background()

		expectSendMessage(ctx, sender, handlers.MsgChatNotConfigured)

		h.ListModelsHandler(ctx, nil, newUpdate(""))
		sender.AssertExpectations(t)
	})
}
