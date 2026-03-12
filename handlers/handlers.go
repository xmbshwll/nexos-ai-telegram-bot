package handlers

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"telegram-bot/contextstrategy"
	nexosapi "telegram-bot/nexosapi"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

const (
	defaultMessageUpdateInterval = 250 * time.Millisecond
	telegramMessageMaxLength     = 4096
	modelMenuMaxAge              = 30 * time.Minute
	modelMenuMaxSize             = 1000
)

type BotHandlers struct {
	store                 Store
	sender                MessageSender
	nexosFactory          NexosClientFactory
	contextStrategy       contextstrategy.Strategy
	messageUpdateInterval time.Duration
	modelMenus            map[string]modelMenuEntry
	modelMenusMu          sync.RWMutex
}

type modelMenuEntry struct {
	models    []string
	createdAt time.Time
}

type streamMessage struct {
	id   int
	text string
}

func NewBotHandlers(store Store, opts ...BotOption) *BotHandlers {
	h := &BotHandlers{
		store:                 store,
		contextStrategy:       contextstrategy.NewLastUserMessages(contextstrategy.DefaultLastUserMessages),
		messageUpdateInterval: defaultMessageUpdateInterval,
		modelMenus:            make(map[string]modelMenuEntry),
	}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

type BotOption func(*BotHandlers)

func WithNexosClient(client *nexosapi.Client) BotOption {
	return func(h *BotHandlers) {
		if client == nil {
			h.nexosFactory = nil
			return
		}

		endpoint := client.Endpoint()
		h.nexosFactory = func(apiKey string) NexosClient {
			opts := []nexosapi.Option{nexosapi.WithBaseURL(endpoint)}
			if client.HTTPClient != nil {
				opts = append(opts, nexosapi.WithHTTPClient(client.HTTPClient))
			}
			return nexosapi.NewClient(apiKey, opts...)
		}
	}
}

func WithNexosClientFactory(factory NexosClientFactory) BotOption {
	return func(h *BotHandlers) {
		h.nexosFactory = factory
	}
}

func WithMessageUpdateInterval(interval time.Duration) BotOption {
	return func(h *BotHandlers) {
		h.messageUpdateInterval = interval
	}
}

// WithContextStrategy overrides how chat context is built for each user message.
func WithContextStrategy(strategy contextstrategy.Strategy) BotOption {
	return func(h *BotHandlers) {
		if strategy == nil {
			return
		}
		h.contextStrategy = strategy
	}
}

func (h *BotHandlers) SetSender(sender MessageSender) {
	h.sender = sender
}

func (h *BotHandlers) getSender(b *bot.Bot) MessageSender {
	if h.sender != nil {
		return h.sender
	}
	return b
}

func (h *BotHandlers) sendMessage(ctx context.Context, sender MessageSender, chatID int64, text string) {
	h.sendMessageWithMarkup(ctx, sender, chatID, text, nil)
}

func (h *BotHandlers) sendMessageWithMarkup(
	ctx context.Context,
	sender MessageSender,
	chatID int64,
	text string,
	markup models.ReplyMarkup,
) {
	_, err := sender.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:      chatID,
		Text:        text,
		ReplyMarkup: markup,
	})
	if err != nil {
		slog.ErrorContext(ctx, "Error sending message", "error", err)
	}
}

func (h *BotHandlers) newNexosClient(apiKey string) NexosClient {
	if h.nexosFactory == nil {
		return nil
	}
	return h.nexosFactory(apiKey)
}

func modelMenuKey(chatID int64, messageID int) string {
	return fmt.Sprintf("%d:%d", chatID, messageID)
}

func (h *BotHandlers) rememberModelMenu(chatID int64, messageID int, models []string) {
	copied := append([]string(nil), models...)
	now := time.Now()

	h.modelMenusMu.Lock()
	defer h.modelMenusMu.Unlock()

	for key, entry := range h.modelMenus {
		if now.Sub(entry.createdAt) > modelMenuMaxAge {
			delete(h.modelMenus, key)
		}
	}

	if len(h.modelMenus) >= modelMenuMaxSize {
		for key := range h.modelMenus {
			delete(h.modelMenus, key)
			break
		}
	}

	h.modelMenus[modelMenuKey(chatID, messageID)] = modelMenuEntry{
		models:    copied,
		createdAt: now,
	}
}

func (h *BotHandlers) modelFromMenu(chatID int64, messageID int, index int) (string, bool) {
	h.modelMenusMu.RLock()
	defer h.modelMenusMu.RUnlock()

	entry := h.modelMenus[modelMenuKey(chatID, messageID)]
	if index < 0 || index >= len(entry.models) {
		return "", false
	}
	return entry.models[index], true
}

func (h *BotHandlers) editMessage(
	ctx context.Context,
	sender MessageSender,
	chatID int64,
	messageID int,
	text string,
) error {
	_, err := sender.EditMessageText(ctx, &bot.EditMessageTextParams{
		ChatID:    chatID,
		MessageID: messageID,
		Text:      text,
	})
	if err != nil {
		slog.WarnContext(ctx, "Failed to edit message", "chat_id", chatID, "message_id", messageID, "error", err)
	}
	return err
}

func (h *BotHandlers) answerCallback(ctx context.Context, sender MessageSender, callbackID, text string) {
	_, err := sender.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{
		CallbackQueryID: callbackID,
		Text:            text,
	})
	if err != nil {
		slog.WarnContext(ctx, "Failed to answer callback query", "callback_id", callbackID, "error", err)
	}
}

func callbackChatID(update *models.Update) (int64, bool) {
	if update == nil || update.CallbackQuery == nil {
		return 0, false
	}
	if update.CallbackQuery.Message.Message != nil {
		return update.CallbackQuery.Message.Message.Chat.ID, true
	}
	if update.CallbackQuery.From.ID != 0 {
		return update.CallbackQuery.From.ID, true
	}
	return 0, false
}

func callbackMessageID(update *models.Update) (int, bool) {
	if update == nil || update.CallbackQuery == nil || update.CallbackQuery.Message.Message == nil {
		return 0, false
	}
	return update.CallbackQuery.Message.Message.ID, true
}

func streamChunkText(chunk *nexosapi.ChatCompletionStreamResponse) string {
	if chunk == nil || len(chunk.Choices) == 0 || chunk.Choices[0].Delta.Content == nil {
		return ""
	}
	return *chunk.Choices[0].Delta.Content
}

func splitTelegramMessage(text string) []string {
	if text == "" {
		return nil
	}

	runes := []rune(text)
	parts := make([]string, 0, (len(runes)+telegramMessageMaxLength-1)/telegramMessageMaxLength)
	for start := 0; start < len(runes); start += telegramMessageMaxLength {
		end := min(start+telegramMessageMaxLength, len(runes))
		parts = append(parts, string(runes[start:end]))
	}

	return parts
}

func modelNames(modelList *nexosapi.ModelList) []string {
	if modelList == nil {
		return nil
	}

	names := make([]string, 0, len(modelList.Data))
	for _, model := range modelList.Data {
		names = append(names, model.ID)
	}
	return names
}

type messageCtx struct {
	sender MessageSender
	chatID int64
	text   string
}

func (h *BotHandlers) messageFromUpdate(b *bot.Bot, update *models.Update) *messageCtx {
	if update == nil || update.Message == nil {
		return nil
	}

	message := update.Message
	return &messageCtx{
		sender: h.getSender(b),
		chatID: message.Chat.ID,
		text:   message.Text,
	}
}

func (h *BotHandlers) requireNexosClient(
	ctx context.Context,
	mc *messageCtx,
	errMsg string,
) NexosClient {
	if h.nexosFactory == nil {
		h.sendMessage(ctx, mc.sender, mc.chatID, MsgChatNotConfigured)
		return nil
	}

	apiKey, err := h.store.GetAPIKey(ctx, mc.chatID)
	if err != nil {
		slog.ErrorContext(ctx, "Error retrieving API key", "chat_id", mc.chatID, "error", err)
		h.sendMessage(ctx, mc.sender, mc.chatID, errMsg)
		return nil
	}

	if apiKey == "" {
		h.sendMessage(ctx, mc.sender, mc.chatID, MsgChatNoAPIKey)
		return nil
	}

	client := h.newNexosClient(apiKey)
	if client == nil {
		h.sendMessage(ctx, mc.sender, mc.chatID, MsgChatNotConfigured)
		return nil
	}

	return client
}

func (h *BotHandlers) requireModel(ctx context.Context, mc *messageCtx) (string, bool) {
	model, err := h.store.GetModel(ctx, mc.chatID)
	if err != nil {
		slog.ErrorContext(ctx, "Error retrieving model", "chat_id", mc.chatID, "error", err)
		h.sendMessage(ctx, mc.sender, mc.chatID, MsgModelGetError)
		return "", false
	}

	if model == "" {
		h.sendMessage(ctx, mc.sender, mc.chatID, MsgModelNotSet)
		return "", false
	}

	return model, true
}

func (h *BotHandlers) sendTyping(ctx context.Context, sender MessageSender, chatID int64) {
	if _, err := sender.SendChatAction(ctx, &bot.SendChatActionParams{
		ChatID: chatID,
		Action: "typing",
	}); err != nil {
		slog.WarnContext(ctx, "Failed to send typing action", "error", err)
	}
}

func (h *BotHandlers) buildContextMessages(
	ctx context.Context,
	chatID int64,
	currentUserMessage string,
) []nexosapi.ChatMessage {
	messages, err := h.contextStrategy.Build(ctx, h.store, chatID, currentUserMessage)
	if err != nil {
		slog.WarnContext(ctx, "Failed to build chat context", "chat_id", chatID, "error", err)
		return []nexosapi.ChatMessage{nexosapi.NewUserMessage(currentUserMessage)}
	}

	return messages
}

func (h *BotHandlers) sendStreamingPlaceholder(
	ctx context.Context,
	sender MessageSender,
	chatID int64,
) (*models.Message, bool) {
	message, err := sender.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: chatID,
		Text:   MsgChatStreaming,
	})
	if err != nil {
		slog.ErrorContext(ctx, "Failed to send streaming placeholder message", "error", err)
		return nil, false
	}

	return message, true
}

func (h *BotHandlers) saveConversation(ctx context.Context, chatID int64, userText, assistantText string) {
	if err := h.store.SaveMessage(ctx, chatID, nexosapi.RoleUser, userText); err != nil {
		slog.WarnContext(ctx, "Failed to save user message", "error", err)
	}
	if err := h.store.SaveMessage(ctx, chatID, nexosapi.RoleAssistant, assistantText); err != nil {
		slog.WarnContext(ctx, "Failed to save assistant message", "error", err)
	}
}

func (h *BotHandlers) DefaultHandler(_ context.Context, _ *bot.Bot, _ *models.Update) {
}

func (h *BotHandlers) StartHandler(ctx context.Context, b *bot.Bot, update *models.Update) {
	mc := h.messageFromUpdate(b, update)
	if mc == nil {
		return
	}

	h.sendMessageWithMarkup(ctx, mc.sender, mc.chatID, MsgWelcome, commandKeyboard())
}

func (h *BotHandlers) HelpHandler(ctx context.Context, b *bot.Bot, update *models.Update) {
	mc := h.messageFromUpdate(b, update)
	if mc == nil {
		return
	}

	h.sendMessageWithMarkup(ctx, mc.sender, mc.chatID, MsgHelp, commandKeyboard())
}

func (h *BotHandlers) APIKeyHandler(ctx context.Context, b *bot.Bot, update *models.Update) {
	mc := h.messageFromUpdate(b, update)
	if mc == nil {
		return
	}

	apiKey, isEmpty := ParseAPIKeyFromMessage(mc.text)

	if isEmpty {
		h.sendMessage(ctx, mc.sender, mc.chatID, MsgAPIKeyMissingArg)
		return
	}

	if !ValidateAPIKey(apiKey) {
		h.sendMessage(ctx, mc.sender, mc.chatID, MsgAPIKeyInvalid)
		return
	}

	if err := h.store.SaveAPIKey(ctx, mc.chatID, apiKey); err != nil {
		slog.ErrorContext(ctx, "Failed to save API key", "error", err)
		h.sendMessage(ctx, mc.sender, mc.chatID, MsgAPIKeySaveError)
		return
	}

	h.sendMessage(ctx, mc.sender, mc.chatID, MsgAPIKeySaved)
}

func (h *BotHandlers) GetAPIKeyHandler(ctx context.Context, b *bot.Bot, update *models.Update) {
	mc := h.messageFromUpdate(b, update)
	if mc == nil {
		return
	}

	apiKey, err := h.store.GetAPIKey(ctx, mc.chatID)
	if err != nil {
		slog.ErrorContext(ctx, "Error retrieving API key", "error", err)
		h.sendMessage(ctx, mc.sender, mc.chatID, MsgAPIKeyGetError)
		return
	}

	h.sendMessage(ctx, mc.sender, mc.chatID, FormatGetAPIKeyResponse(apiKey))
}

func (h *BotHandlers) ModelHandler(ctx context.Context, b *bot.Bot, update *models.Update) {
	mc := h.messageFromUpdate(b, update)
	if mc == nil {
		return
	}

	model, isEmpty := ParseModelFromMessage(mc.text)

	if isEmpty {
		h.sendMessage(ctx, mc.sender, mc.chatID, MsgModelMissingArg)
		return
	}

	if err := h.store.SaveModel(ctx, mc.chatID, model); err != nil {
		slog.ErrorContext(ctx, "Failed to save model", "error", err)
		h.sendMessage(ctx, mc.sender, mc.chatID, MsgModelSaveError)
		return
	}

	h.sendMessage(ctx, mc.sender, mc.chatID, MsgModelSaved+model)
}

func (h *BotHandlers) SelectModelHandler(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil || update.CallbackQuery == nil {
		return
	}

	sender := h.getSender(b)
	chatID, ok := callbackChatID(update)
	if !ok {
		slog.WarnContext(ctx, "Callback query missing chat context")
		h.answerCallback(ctx, sender, update.CallbackQuery.ID, MsgModelSaveError)
		return
	}

	index, ok := parseModelCallbackIndex(update.CallbackQuery.Data)
	if !ok {
		slog.WarnContext(ctx, "Invalid model callback data", "data", update.CallbackQuery.Data)
		h.answerCallback(ctx, sender, update.CallbackQuery.ID, MsgModelSaveError)
		return
	}

	messageID, ok := callbackMessageID(update)
	if !ok {
		slog.WarnContext(ctx, "Callback query missing message id")
		h.answerCallback(ctx, sender, update.CallbackQuery.ID, MsgModelSaveError)
		return
	}

	model, ok := h.modelFromMenu(chatID, messageID, index)
	if !ok {
		slog.WarnContext(ctx, "Model menu expired or bot was restarted",
			"chat_id", chatID, "message_id", messageID, "index", index)
		h.answerCallback(ctx, sender, update.CallbackQuery.ID, MsgModelsExpired)
		h.sendMessage(ctx, sender, chatID, MsgModelsExpired)
		return
	}

	if err := h.store.SaveModel(ctx, chatID, model); err != nil {
		slog.ErrorContext(ctx, "Failed to save model from callback", "error", err)
		h.answerCallback(ctx, sender, update.CallbackQuery.ID, MsgModelSaveError)
		h.sendMessage(ctx, sender, chatID, MsgModelSaveError)
		return
	}

	h.answerCallback(ctx, sender, update.CallbackQuery.ID, MsgModelSelected+model)
	h.sendMessage(ctx, sender, chatID, MsgModelSaved+model)
}

func (h *BotHandlers) GetModelHandler(ctx context.Context, b *bot.Bot, update *models.Update) {
	mc := h.messageFromUpdate(b, update)
	if mc == nil {
		return
	}

	model, err := h.store.GetModel(ctx, mc.chatID)
	if err != nil {
		slog.ErrorContext(ctx, "Error retrieving model", "error", err)
		h.sendMessage(ctx, mc.sender, mc.chatID, MsgModelGetError)
		return
	}

	h.sendMessage(ctx, mc.sender, mc.chatID, FormatGetModelResponse(model))
}

func (h *BotHandlers) syncStreamingMessages(
	ctx context.Context,
	sender MessageSender,
	chatID int64,
	messages []streamMessage,
	content string,
) []streamMessage {
	parts := splitTelegramMessage(content)
	if len(parts) == 0 {
		return messages
	}

	for i, part := range parts {
		if i < len(messages) {
			if messages[i].text == part {
				continue
			}
			if err := h.editMessage(ctx, sender, chatID, messages[i].id, part); err != nil {
				continue
			}
			messages[i].text = part
			continue
		}

		message, err := sender.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID,
			Text:   part,
		})
		if err != nil {
			slog.ErrorContext(ctx, "Failed to send overflow streaming message", "chat_id", chatID, "error", err)
			break
		}

		messages = append(messages, streamMessage{id: message.ID, text: part})
	}

	return messages
}

func (h *BotHandlers) streamChatCompletion(
	ctx context.Context,
	sender MessageSender,
	chatID int64,
	messageID int,
	client NexosClient,
	req *nexosapi.ChatCompletionRequest,
) (string, error) {
	var content strings.Builder
	lastFlush := time.Time{}
	messages := []streamMessage{{id: messageID}}

	flush := func(force bool) {
		current := content.String()
		if current == "" {
			return
		}
		if !force && h.messageUpdateInterval > 0 && !lastFlush.IsZero() &&
			time.Since(lastFlush) < h.messageUpdateInterval {
			return
		}

		messages = h.syncStreamingMessages(ctx, sender, chatID, messages, current)
		lastFlush = time.Now()
	}

	err := client.ChatStream(ctx, req, func(chunk *nexosapi.ChatCompletionStreamResponse) error {
		text := streamChunkText(chunk)
		if text == "" {
			return nil
		}

		content.WriteString(text)
		flush(false)
		return nil
	})
	flush(true)

	return content.String(), err
}

func (h *BotHandlers) ChatHandler(ctx context.Context, b *bot.Bot, update *models.Update) {
	mc := h.messageFromUpdate(b, update)
	if mc == nil {
		return
	}

	if strings.HasPrefix(mc.text, "/") {
		return
	}

	client := h.requireNexosClient(ctx, mc, MsgAPIKeyGetError)
	if client == nil {
		return
	}

	model, ok := h.requireModel(ctx, mc)
	if !ok {
		return
	}

	h.sendTyping(ctx, mc.sender, mc.chatID)

	contextMessages := h.buildContextMessages(ctx, mc.chatID, mc.text)
	placeholder, ok := h.sendStreamingPlaceholder(ctx, mc.sender, mc.chatID)
	if !ok {
		return
	}

	content, err := h.streamChatCompletion(
		ctx, mc.sender, mc.chatID, placeholder.ID, client,
		&nexosapi.ChatCompletionRequest{
			Model:    model,
			Messages: contextMessages,
		},
	)
	if err != nil {
		slog.ErrorContext(ctx, "Error calling Nexos streaming API", "error", err)
		if content == "" {
			_ = h.editMessage(ctx, mc.sender, mc.chatID, placeholder.ID, MsgChatAPIError)
		}
		return
	}

	if content == "" {
		_ = h.editMessage(ctx, mc.sender, mc.chatID, placeholder.ID, MsgChatEmptyResponse)
		return
	}

	h.saveConversation(ctx, mc.chatID, mc.text, content)
}

func (h *BotHandlers) ClearHandler(ctx context.Context, b *bot.Bot, update *models.Update) {
	mc := h.messageFromUpdate(b, update)
	if mc == nil {
		return
	}

	if err := h.store.DeleteMessages(ctx, mc.chatID); err != nil {
		slog.ErrorContext(ctx, "Failed to clear messages", "error", err)
		h.sendMessage(ctx, mc.sender, mc.chatID, MsgClearError)
		return
	}

	h.sendMessage(ctx, mc.sender, mc.chatID, MsgCleared)
}

func (h *BotHandlers) ListModelsHandler(ctx context.Context, b *bot.Bot, update *models.Update) {
	mc := h.messageFromUpdate(b, update)
	if mc == nil {
		return
	}

	client := h.requireNexosClient(ctx, mc, MsgModelsError)
	if client == nil {
		return
	}

	h.sendMessage(ctx, mc.sender, mc.chatID, MsgModelsLoading)

	modelList, err := client.ListModels(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Error fetching models from Nexos API", "error", err)
		h.sendMessage(ctx, mc.sender, mc.chatID, MsgModelsError)
		return
	}

	if modelList == nil || len(modelList.Data) == 0 {
		h.sendMessage(ctx, mc.sender, mc.chatID, MsgModelsEmpty)
		return
	}

	models := modelNames(modelList)
	response, err := mc.sender.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:      mc.chatID,
		Text:        MsgModelsPrompt,
		ReplyMarkup: modelListKeyboard(models),
	})
	if err != nil {
		slog.ErrorContext(ctx, "Error sending model list", "error", err)
		return
	}

	h.rememberModelMenu(mc.chatID, response.ID, models)
}
