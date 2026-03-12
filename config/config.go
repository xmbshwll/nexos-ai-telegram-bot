package config

import (
	"errors"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"telegram-bot/contextstrategy"
	"telegram-bot/db"
)

const (
	LogLevelDefault              = "info"
	MessageUpdateIntervalDefault = 250 * time.Millisecond
)

type Config struct {
	DB                      *db.Config
	LogLevel                string
	BotToken                string
	EncryptionKey           string
	MessageUpdateInterval   string
	ContextStrategy         string
	ContextLastUserMessages string
	ContextTimeWindow       string
}

func Load() *Config {
	return &Config{
		DB:            db.LoadConfig(),
		LogLevel:      getEnv("LOG_LEVEL", LogLevelDefault),
		BotToken:      os.Getenv("TELEGRAM_BOT_TOKEN"),
		EncryptionKey: os.Getenv("ENCRYPTION_KEY"),
		MessageUpdateInterval: getEnv(
			"MESSAGE_UPDATE_INTERVAL",
			MessageUpdateIntervalDefault.String(),
		),
		ContextStrategy: getEnv(
			"CONTEXT_STRATEGY",
			contextstrategy.DefaultStrategy,
		),
		ContextLastUserMessages: getEnv(
			"CONTEXT_LAST_USER_MESSAGES",
			strconv.Itoa(contextstrategy.DefaultLastUserMessages),
		),
		ContextTimeWindow: getEnv(
			"CONTEXT_TIME_WINDOW",
			contextstrategy.DefaultTimeWindow.String(),
		),
	}
}

func (c *Config) Validate() error {
	if c.BotToken == "" {
		return &ValidationError{
			Field:   "BotToken",
			Message: "TELEGRAM_BOT_TOKEN environment variable is required",
		}
	}
	if _, err := c.MessageUpdateIntervalDuration(); err != nil {
		return &ValidationError{
			Field:   "MessageUpdateInterval",
			Message: "MESSAGE_UPDATE_INTERVAL must be a valid non-negative duration",
		}
	}

	return c.validateContextStrategy()
}

type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Field + ": " + e.Message
}

func (c *Config) validateContextStrategy() error {
	strategyName, err := c.ContextStrategyName()
	if err != nil {
		return &ValidationError{
			Field:   "ContextStrategy",
			Message: "CONTEXT_STRATEGY must be one of: last_user_messages, time_window",
		}
	}

	switch strategyName {
	case contextstrategy.StrategyLastUserMessages:
		if _, countErr := c.ContextLastUserMessagesCount(); countErr != nil {
			return &ValidationError{
				Field:   "ContextLastUserMessages",
				Message: "CONTEXT_LAST_USER_MESSAGES must be a valid positive integer",
			}
		}
	case contextstrategy.StrategyTimeWindow:
		if _, windowErr := c.ContextTimeWindowDuration(); windowErr != nil {
			return &ValidationError{
				Field:   "ContextTimeWindow",
				Message: "CONTEXT_TIME_WINDOW must be a valid non-negative duration",
			}
		}
	}

	return nil
}

func (c *Config) MessageUpdateIntervalDuration() (time.Duration, error) {
	return parseNonNegativeDuration(c.MessageUpdateInterval, MessageUpdateIntervalDefault)
}

// ContextStrategyName parses the configured context strategy name.
func (c *Config) ContextStrategyName() (string, error) {
	return contextstrategy.NormalizeName(c.ContextStrategy)
}

// ContextLastUserMessagesCount parses the configured number of user messages
// to include in chat context.
func (c *Config) ContextLastUserMessagesCount() (int, error) {
	return parsePositiveInt(
		c.ContextLastUserMessages,
		contextstrategy.DefaultLastUserMessages,
	)
}

// ContextTimeWindowDuration parses the configured time window used by the
// time-based context strategy.
func (c *Config) ContextTimeWindowDuration() (time.Duration, error) {
	return parseNonNegativeDuration(
		c.ContextTimeWindow,
		contextstrategy.DefaultTimeWindow,
	)
}

// ContextStrategyConfig parses the configured context strategy and its relevant
// settings.
func (c *Config) ContextStrategyConfig() (contextstrategy.Config, error) {
	name, err := c.ContextStrategyName()
	if err != nil {
		return contextstrategy.Config{}, err
	}

	switch name {
	case contextstrategy.StrategyLastUserMessages:
		count, countErr := c.ContextLastUserMessagesCount()
		if countErr != nil {
			return contextstrategy.Config{}, countErr
		}
		return contextstrategy.Config{
			Name:             name,
			LastUserMessages: count,
		}, nil
	case contextstrategy.StrategyTimeWindow:
		window, windowErr := c.ContextTimeWindowDuration()
		if windowErr != nil {
			return contextstrategy.Config{}, windowErr
		}
		return contextstrategy.Config{
			Name:       name,
			TimeWindow: window,
		}, nil
	default:
		return contextstrategy.Config{}, errors.New("unknown context strategy")
	}
}

func parseNonNegativeDuration(value string, defaultValue time.Duration) (time.Duration, error) {
	if value == "" {
		return defaultValue, nil
	}

	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, err
	}
	if duration < 0 {
		return 0, errors.New("duration must be non-negative")
	}

	return duration, nil
}

func parsePositiveInt(value string, defaultValue int) (int, error) {
	if value == "" {
		return defaultValue, nil
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, err
	}
	if parsed < 1 {
		return 0, errors.New("count must be positive")
	}

	return parsed, nil
}

func ConfigureLogging(levelStr string) {
	levelStr = strings.ToLower(levelStr)
	var level slog.Level
	switch levelStr {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn", "warning":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	slog.SetDefault(slog.New(
		slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}),
	))
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
