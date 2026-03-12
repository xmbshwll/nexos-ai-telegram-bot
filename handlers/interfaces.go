package handlers

import (
	"context"
	"time"

	"telegram-bot/db"
	nexosapi "telegram-bot/nexosapi"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type Store interface {
	SaveAPIKey(ctx context.Context, chatID int64, apiKey string) error
	GetAPIKey(ctx context.Context, chatID int64) (string, error)
	SaveModel(ctx context.Context, chatID int64, model string) error
	GetModel(ctx context.Context, chatID int64) (string, error)
	SaveMessage(ctx context.Context, chatID int64, role, content string) error
	GetMessages(ctx context.Context, chatID int64, since time.Time) ([]db.Message, error)
	DeleteMessages(ctx context.Context, chatID int64) error
}

type MessageSender interface {
	SendMessage(ctx context.Context, params *bot.SendMessageParams) (*models.Message, error)
	SendChatAction(ctx context.Context, params *bot.SendChatActionParams) (bool, error)
	EditMessageText(ctx context.Context, params *bot.EditMessageTextParams) (*models.Message, error)
	AnswerCallbackQuery(ctx context.Context, params *bot.AnswerCallbackQueryParams) (bool, error)
}

type NexosClient interface {
	ChatStream(
		ctx context.Context,
		req *nexosapi.ChatCompletionRequest,
		handler func(*nexosapi.ChatCompletionStreamResponse) error,
	) error
	ListModels(ctx context.Context) (*nexosapi.ModelList, error)
}

type NexosClientFactory func(apiKey string) NexosClient

var _ MessageSender = (*bot.Bot)(nil)

var _ NexosClient = (*nexosapi.Client)(nil)
