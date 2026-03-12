package contextstrategy

import (
	"context"
	"time"

	"telegram-bot/db"
	nexosapi "telegram-bot/nexosapi"
)

// NewLastUserMessages builds context from the last n user messages, including
// the current message. Messages previously sent by the bot are mapped to system
// messages in the resulting chat context.
func NewLastUserMessages(n int) Strategy {
	if n < 1 {
		n = DefaultLastUserMessages
	}

	return lastUserMessages{count: n}
}

type lastUserMessages struct {
	count int
}

func (s lastUserMessages) Build(
	ctx context.Context,
	store Store,
	chatID int64,
	currentUserMessage string,
) ([]nexosapi.ChatMessage, error) {
	if s.count <= 1 {
		return buildMessages(nil, currentUserMessage), nil
	}

	history, err := store.GetMessages(ctx, chatID, time.Time{})
	if err != nil {
		return nil, err
	}

	start := historyStartForLastUserMessages(history, s.count-1)
	return buildMessages(history[start:], currentUserMessage), nil
}

func historyStartForLastUserMessages(history []db.Message, previousUserCount int) int {
	if len(history) == 0 || previousUserCount <= 0 {
		return len(history)
	}

	found := 0
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role != nexosapi.RoleUser {
			continue
		}

		found++
		if found == previousUserCount {
			return i
		}
	}

	return 0
}
