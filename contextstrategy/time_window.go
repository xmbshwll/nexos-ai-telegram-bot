package contextstrategy

import (
	"context"
	"time"

	nexosapi "telegram-bot/nexosapi"
)

// NewTimeWindow builds context from messages stored within the provided time
// window. Messages previously sent by the bot are mapped to system messages in
// the resulting chat context.
func NewTimeWindow(window time.Duration) Strategy {
	if window < 0 {
		window = 0
	}

	return timeWindow{
		window: window,
		now:    time.Now,
	}
}

type timeWindow struct {
	window time.Duration
	now    func() time.Time
}

func (s timeWindow) Build(
	ctx context.Context,
	store Store,
	chatID int64,
	currentUserMessage string,
) ([]nexosapi.ChatMessage, error) {
	history, err := store.GetMessages(ctx, chatID, s.now().Add(-s.window))
	if err != nil {
		return nil, err
	}

	return buildMessages(history, currentUserMessage), nil
}
