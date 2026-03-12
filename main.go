package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"telegram-bot/config"
	"telegram-bot/contextstrategy"
	encrypt "telegram-bot/crypto"
	"telegram-bot/db"
	"telegram-bot/handlers"
	nexosapi "telegram-bot/nexosapi"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

const (
	webhookDeleteAttempts   = 5
	webhookDeleteRetryDelay = time.Second
	startupTimeout          = 15 * time.Second
	updateTypeMessage       = "message"
	updateTypeCallback      = "callback_query"
)

type webhookManager interface {
	GetWebhookInfo(ctx context.Context) (*models.WebhookInfo, error)
	DeleteWebhook(ctx context.Context, params *bot.DeleteWebhookParams) (bool, error)
}

type commandMenuManager interface {
	SetMyCommands(ctx context.Context, params *bot.SetMyCommandsParams) (bool, error)
}

type textHandlerRegistration struct {
	pattern   string
	matchType bot.MatchType
	handler   bot.HandlerFunc
}

func safeWebhookURL(rawURL string) string {
	if rawURL == "" {
		return ""
	}

	parsedURL, err := url.Parse(rawURL)
	if err != nil || parsedURL.Host == "" {
		return "<invalid>"
	}

	if parsedURL.Scheme == "" {
		return parsedURL.Host + "/..."
	}

	return parsedURL.Scheme + "://" + parsedURL.Host + "/..."
}

func shutdownSignals() []os.Signal {
	return []os.Signal{os.Interrupt, syscall.SIGTERM}
}

func newShutdownContext(parent context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(parent, shutdownSignals()...)
}

func pollingAllowedUpdates() bot.AllowedUpdates {
	return bot.AllowedUpdates{updateTypeMessage, updateTypeCallback}
}

func botCommands() []models.BotCommand {
	return []models.BotCommand{
		{Command: "start", Description: "Start the bot"},
		{Command: "help", Description: "Show help message"},
		{Command: "apikey", Description: "Save your Nexos API key"},
		{Command: "getapikey", Description: "Show whether your API key is set"},
		{Command: "model", Description: "Set the model used for chat"},
		{Command: "getmodel", Description: "Show the current model"},
		{Command: "listmodels", Description: "List available models"},
		{Command: "clear", Description: "Clear conversation history"},
	}
}

func syncCommandMenu(ctx context.Context, manager commandMenuManager) error {
	ok, err := manager.SetMyCommands(ctx, &bot.SetMyCommandsParams{Commands: botCommands()})
	if err != nil {
		return fmt.Errorf("set bot commands: %w", err)
	}
	if !ok {
		return errors.New("set bot commands returned false")
	}
	return nil
}

func logWebhookStatus(ctx context.Context, info *models.WebhookInfo) {
	if info == nil {
		slog.InfoContext(ctx, "Telegram webhook status", "active", false)
		return
	}

	slog.InfoContext(ctx, "Telegram webhook status",
		"active", info.URL != "",
		"url", safeWebhookURL(info.URL),
		"pending_updates", info.PendingUpdateCount,
		"allowed_updates", info.AllowedUpdates,
		"last_error_message", info.LastErrorMessage,
		"last_error_date", info.LastErrorDate,
	)
}

func ensurePollingMode(ctx context.Context, manager webhookManager) error {
	return ensurePollingModeWithRetryDelay(ctx, manager, webhookDeleteRetryDelay)
}

func ensurePollingModeWithRetryDelay(ctx context.Context, manager webhookManager, retryDelay time.Duration) error {
	info, err := manager.GetWebhookInfo(ctx)
	if err != nil {
		return fmt.Errorf("get webhook info: %w", err)
	}

	logWebhookStatus(ctx, info)
	if info == nil || info.URL == "" {
		slog.InfoContext(ctx, "No active webhook configured")
		return nil
	}

	slog.WarnContext(ctx, "Active webhook detected, deleting before polling",
		"url", safeWebhookURL(info.URL),
		"pending_updates", info.PendingUpdateCount,
	)

	for attempt := 1; attempt <= webhookDeleteAttempts; attempt++ {
		deleted, deleteErr := manager.DeleteWebhook(ctx, &bot.DeleteWebhookParams{DropPendingUpdates: true})
		if deleteErr != nil {
			return fmt.Errorf("delete webhook: %w", deleteErr)
		}
		if !deleted {
			return errors.New("delete webhook returned false")
		}

		nextInfo, infoErr := manager.GetWebhookInfo(ctx)
		if infoErr != nil {
			return fmt.Errorf("verify webhook deletion: %w", infoErr)
		}
		if nextInfo == nil || nextInfo.URL == "" {
			slog.InfoContext(ctx, "Webhook deleted, polling mode enabled")
			return nil
		}
		info = nextInfo

		if attempt == webhookDeleteAttempts {
			break
		}

		slog.WarnContext(ctx, "Webhook still active after deletion attempt, retrying",
			"attempt", attempt,
			"url", safeWebhookURL(info.URL),
		)

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(retryDelay):
		}
	}

	return fmt.Errorf("webhook is still active after %d deletion attempts", webhookDeleteAttempts)
}

func storeOptions(encryptionKey string) ([]db.StoreOption, error) {
	if encryptionKey == "" {
		slog.Warn("ENCRYPTION_KEY not set, API keys will be stored in plain text")
		return nil, nil
	}

	enc, err := encrypt.NewEncryptor(encryptionKey)
	if err != nil {
		return nil, fmt.Errorf("initialize encryption: %w", err)
	}

	slog.Info("API key encryption enabled")
	return []db.StoreOption{db.WithEncryptor(enc)}, nil
}

func initializeStore(cfg *config.Config) (*db.Store, func(), error) {
	dbConn, err := db.NewConnection(cfg.DB)
	if err != nil {
		return nil, nil, fmt.Errorf("connect to database: %w", err)
	}

	cleanup := func() {
		if closeErr := dbConn.Close(); closeErr != nil {
			slog.Error("Error closing database", "error", closeErr)
		}
	}

	if migrationErr := db.RunMigrations(dbConn, cfg.DB.Driver); migrationErr != nil {
		cleanup()
		return nil, nil, fmt.Errorf("initialize schema: %w", migrationErr)
	}

	storeOpts, storeErr := storeOptions(cfg.EncryptionKey)
	if storeErr != nil {
		cleanup()
		return nil, nil, storeErr
	}

	return db.NewStore(dbConn, cfg.DB.Driver, storeOpts...), cleanup, nil
}

func newContextStrategy(cfg *config.Config) (contextstrategy.Strategy, error) {
	contextConfig, err := cfg.ContextStrategyConfig()
	if err != nil {
		return nil, fmt.Errorf("parse context strategy config: %w", err)
	}

	strategy, err := contextstrategy.New(contextConfig)
	if err != nil {
		return nil, fmt.Errorf("create context strategy: %w", err)
	}

	return strategy, nil
}

func newBotHandlers(cfg *config.Config, store *db.Store) (*handlers.BotHandlers, error) {
	messageUpdateInterval, err := cfg.MessageUpdateIntervalDuration()
	if err != nil {
		return nil, fmt.Errorf("parse message update interval: %w", err)
	}

	strategy, err := newContextStrategy(cfg)
	if err != nil {
		return nil, err
	}

	return handlers.NewBotHandlers(
		store,
		handlers.WithNexosClient(nexosapi.NewClient("")),
		handlers.WithContextStrategy(strategy),
		handlers.WithMessageUpdateInterval(messageUpdateInterval),
	), nil
}

func newBotInstance(token string, botHandlers *handlers.BotHandlers) (*bot.Bot, error) {
	return bot.New(
		token,
		bot.WithDefaultHandler(botHandlers.DefaultHandler),
		bot.WithAllowedUpdates(pollingAllowedUpdates()),
	)
}

func runStartupChecks(ctx context.Context, b *bot.Bot) error {
	startupCtx, startupCancel := context.WithTimeout(ctx, startupTimeout)
	defer startupCancel()

	if pollingErr := ensurePollingMode(startupCtx, b); pollingErr != nil {
		return pollingErr
	}

	if menuErr := syncCommandMenu(startupCtx, b); menuErr != nil {
		slog.WarnContext(startupCtx, "Failed to sync bot command menu", "error", menuErr)
	} else {
		slog.InfoContext(startupCtx, "Bot command menu synced", "commands", botCommands())
	}

	slog.InfoContext(startupCtx, "Polling allowed updates configured", "allowed_updates", pollingAllowedUpdates())
	return nil
}

func registerTextHandlers(b *bot.Bot, registrations []textHandlerRegistration) {
	for _, registration := range registrations {
		b.RegisterHandler(
			bot.HandlerTypeMessageText,
			registration.pattern,
			registration.matchType,
			registration.handler,
		)
	}
}

func registerBotHandlers(b *bot.Bot, botHandlers *handlers.BotHandlers) {
	registerTextHandlers(b, []textHandlerRegistration{
		{pattern: "/start", matchType: bot.MatchTypeExact, handler: botHandlers.StartHandler},
		{pattern: "/help", matchType: bot.MatchTypeExact, handler: botHandlers.HelpHandler},
		{pattern: "/apikey", matchType: bot.MatchTypePrefix, handler: botHandlers.APIKeyHandler},
		{pattern: "/getapikey", matchType: bot.MatchTypeExact, handler: botHandlers.GetAPIKeyHandler},
		{pattern: "/model", matchType: bot.MatchTypePrefix, handler: botHandlers.ModelHandler},
		{pattern: "/getmodel", matchType: bot.MatchTypeExact, handler: botHandlers.GetModelHandler},
		{pattern: "/clear", matchType: bot.MatchTypeExact, handler: botHandlers.ClearHandler},
		{pattern: "/listmodels", matchType: bot.MatchTypeExact, handler: botHandlers.ListModelsHandler},
		{pattern: "/models", matchType: bot.MatchTypeExact, handler: botHandlers.ListModelsHandler},
	})

	registerTextHandlers(b, []textHandlerRegistration{
		{pattern: handlers.MenuButtonHelp, matchType: bot.MatchTypeExact, handler: botHandlers.HelpHandler},
		{pattern: handlers.MenuButtonSetAPIKey, matchType: bot.MatchTypeExact, handler: botHandlers.APIKeyHandler},
		{pattern: handlers.MenuButtonGetAPIKey, matchType: bot.MatchTypeExact, handler: botHandlers.GetAPIKeyHandler},
		{pattern: handlers.MenuButtonSetModel, matchType: bot.MatchTypeExact, handler: botHandlers.ModelHandler},
		{pattern: handlers.MenuButtonGetModel, matchType: bot.MatchTypeExact, handler: botHandlers.GetModelHandler},
		{pattern: handlers.MenuButtonClear, matchType: bot.MatchTypeExact, handler: botHandlers.ClearHandler},
		{pattern: handlers.MenuButtonListModels, matchType: bot.MatchTypeExact, handler: botHandlers.ListModelsHandler},
	})

	b.RegisterHandler(
		bot.HandlerTypeCallbackQueryData,
		handlers.ModelCallbackPrefix,
		bot.MatchTypePrefix,
		botHandlers.SelectModelHandler,
	)
	b.RegisterHandler(bot.HandlerTypeMessageText, "", bot.MatchTypeContains, botHandlers.ChatHandler)
}

func logBotShutdown(ctx context.Context) {
	if ctx.Err() != nil {
		slog.InfoContext(ctx, "Bot stopped gracefully", "reason", ctx.Err())
		return
	}

	slog.InfoContext(ctx, "Bot stopped")
}

func runBot(ctx context.Context, cfg *config.Config) error {
	store, cleanup, err := initializeStore(cfg)
	if err != nil {
		return fmt.Errorf("initialize store: %w", err)
	}
	defer cleanup()

	botHandlers, err := newBotHandlers(cfg, store)
	if err != nil {
		return fmt.Errorf("initialize handlers: %w", err)
	}

	b, err := newBotInstance(cfg.BotToken, botHandlers)
	if err != nil {
		return fmt.Errorf("create bot: %w", err)
	}

	if startupErr := runStartupChecks(ctx, b); startupErr != nil {
		return fmt.Errorf("run startup checks: %w", startupErr)
	}

	registerBotHandlers(b, botHandlers)

	slog.InfoContext(ctx, "Bot started")
	b.Start(ctx)
	logBotShutdown(ctx)
	return nil
}

func main() {
	cfg := config.Load()
	config.ConfigureLogging(cfg.LogLevel)

	if validationErr := cfg.Validate(); validationErr != nil {
		slog.Error("Configuration error", "error", validationErr)
		return
	}

	ctx, stopSignals := newShutdownContext(context.Background())
	defer stopSignals()

	if err := runBot(ctx, cfg); err != nil {
		slog.Error("Failed to run bot", "error", err)
	}
}
