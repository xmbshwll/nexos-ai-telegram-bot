package contextstrategy

import (
	"context"
	"fmt"
	"time"

	"telegram-bot/db"
	nexosapi "telegram-bot/nexosapi"
)

const (
	StrategyLastUserMessages = "last_user_messages"
	StrategyTimeWindow       = "time_window"
	DefaultStrategy          = StrategyLastUserMessages
	DefaultLastUserMessages  = 1
	DefaultTimeWindow        = 30 * time.Minute
)

// Config describes which context strategy to use and the settings required by it.
type Config struct {
	Name             string
	LastUserMessages int
	TimeWindow       time.Duration
}

// Store provides the message-history access needed by context strategies.
type Store interface {
	GetMessages(ctx context.Context, chatID int64, since time.Time) ([]db.Message, error)
}

// Strategy builds the chat context for the current user message.
type Strategy interface {
	Build(ctx context.Context, store Store, chatID int64, currentUserMessage string) ([]nexosapi.ChatMessage, error)
}

// NormalizeName resolves the configured strategy name and applies the default when unset.
func NormalizeName(name string) (string, error) {
	if name == "" {
		return DefaultStrategy, nil
	}

	switch name {
	case StrategyLastUserMessages, StrategyTimeWindow:
		return name, nil
	default:
		return "", fmt.Errorf("unknown context strategy %q", name)
	}
}

// New creates a context strategy from the provided configuration.
func New(cfg Config) (Strategy, error) {
	name, err := NormalizeName(cfg.Name)
	if err != nil {
		return nil, err
	}

	if name == StrategyTimeWindow {
		return NewTimeWindow(cfg.TimeWindow), nil
	}

	return NewLastUserMessages(cfg.LastUserMessages), nil
}

func buildMessages(history []db.Message, currentUserMessage string) []nexosapi.ChatMessage {
	messages := make([]nexosapi.ChatMessage, 0, len(history)+1)
	for _, message := range history {
		mapped, ok := mapStoredMessage(message)
		if !ok {
			continue
		}
		messages = append(messages, mapped)
	}

	return append(messages, nexosapi.NewUserMessage(currentUserMessage))
}

func mapStoredMessage(message db.Message) (nexosapi.ChatMessage, bool) {
	switch message.Role {
	case nexosapi.RoleUser:
		return nexosapi.NewUserMessage(message.Content), true
	case nexosapi.RoleAssistant, nexosapi.RoleSystem, nexosapi.RoleDeveloper:
		return nexosapi.NewSystemMessage(message.Content), true
	default:
		return nil, false
	}
}
