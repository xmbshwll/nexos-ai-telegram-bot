package contextstrategy_test

import (
	"context"
	"testing"
	"time"

	"telegram-bot/contextstrategy"
	"telegram-bot/db"
	nexosapi "telegram-bot/nexosapi"
)

type stubStore struct {
	messages []db.Message
	err      error
	calls    int
	since    time.Time
}

type expectedMessage struct {
	role    string
	content string
}

func (s *stubStore) GetMessages(_ context.Context, _ int64, since time.Time) ([]db.Message, error) {
	s.calls++
	s.since = since
	return s.messages, s.err
}

func roleOf(message nexosapi.ChatMessage) string {
	return message.GetRole()
}

func contentOf(t *testing.T, message nexosapi.ChatMessage) string {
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
	default:
		t.Fatalf("unexpected message type %T", message)
		return ""
	}
}

func assertMessages(t *testing.T, messages []nexosapi.ChatMessage, want []expectedMessage) {
	t.Helper()

	if len(messages) != len(want) {
		t.Fatalf("len(messages) = %d, want %d", len(messages), len(want))
	}

	for i, wantMessage := range want {
		if role := roleOf(messages[i]); role != wantMessage.role {
			t.Fatalf("messages[%d] role = %q, want %q", i, role, wantMessage.role)
		}
		if content := contentOf(t, messages[i]); content != wantMessage.content {
			t.Fatalf("messages[%d] content = %q, want %q", i, content, wantMessage.content)
		}
	}
}

func TestLastUserMessages_UsesOnlyCurrentMessageByDefault(t *testing.T) {
	strategy := contextstrategy.NewLastUserMessages(1)
	store := &stubStore{messages: []db.Message{{Role: nexosapi.RoleUser, Content: "older"}}}

	messages, err := strategy.Build(context.Background(), store, 123, "current")
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if store.calls != 0 {
		t.Fatalf("GetMessages() calls = %d, want 0", store.calls)
	}

	assertMessages(t, messages, []expectedMessage{{role: nexosapi.RoleUser, content: "current"}})
}

func TestLastUserMessages_IncludesPreviousUserAndBotResponses(t *testing.T) {
	strategy := contextstrategy.NewLastUserMessages(2)
	store := &stubStore{messages: []db.Message{
		{Role: nexosapi.RoleUser, Content: "u1"},
		{Role: nexosapi.RoleAssistant, Content: "a1"},
		{Role: nexosapi.RoleUser, Content: "u2"},
		{Role: nexosapi.RoleAssistant, Content: "a2"},
	}}

	messages, err := strategy.Build(context.Background(), store, 123, "u3")
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if store.calls != 1 {
		t.Fatalf("GetMessages() calls = %d, want 1", store.calls)
	}

	assertMessages(t, messages, []expectedMessage{
		{role: nexosapi.RoleUser, content: "u2"},
		{role: nexosapi.RoleSystem, content: "a2"},
		{role: nexosapi.RoleUser, content: "u3"},
	})
}

func TestLastUserMessages_UsesAllAvailableHistoryWhenFewerUsersExist(t *testing.T) {
	strategy := contextstrategy.NewLastUserMessages(4)
	store := &stubStore{messages: []db.Message{
		{Role: nexosapi.RoleUser, Content: "u1"},
		{Role: nexosapi.RoleAssistant, Content: "a1"},
		{Role: nexosapi.RoleUser, Content: "u2"},
		{Role: nexosapi.RoleAssistant, Content: "a2"},
	}}

	messages, err := strategy.Build(context.Background(), store, 123, "u3")
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	assertMessages(t, messages, []expectedMessage{
		{role: nexosapi.RoleUser, content: "u1"},
		{role: nexosapi.RoleSystem, content: "a1"},
		{role: nexosapi.RoleUser, content: "u2"},
		{role: nexosapi.RoleSystem, content: "a2"},
		{role: nexosapi.RoleUser, content: "u3"},
	})
}

func TestTimeWindow_MapsBotMessagesToSystem(t *testing.T) {
	strategy := contextstrategy.NewTimeWindow(time.Minute)
	store := &stubStore{messages: []db.Message{
		{Role: nexosapi.RoleUser, Content: "u1"},
		{Role: nexosapi.RoleAssistant, Content: "a1"},
	}}

	messages, err := strategy.Build(context.Background(), store, 123, "u2")
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if store.calls != 1 {
		t.Fatalf("GetMessages() calls = %d, want 1", store.calls)
	}
	if store.since.IsZero() {
		t.Fatal("GetMessages() since should not be zero")
	}

	assertMessages(t, messages, []expectedMessage{
		{role: nexosapi.RoleUser, content: "u1"},
		{role: nexosapi.RoleSystem, content: "a1"},
		{role: nexosapi.RoleUser, content: "u2"},
	})
}

func TestNormalizeName(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "default", input: "", want: contextstrategy.DefaultStrategy},
		{
			name:  "last user messages",
			input: contextstrategy.StrategyLastUserMessages,
			want:  contextstrategy.StrategyLastUserMessages,
		},
		{
			name:  "time window",
			input: contextstrategy.StrategyTimeWindow,
			want:  contextstrategy.StrategyTimeWindow,
		},
		{name: "invalid", input: "unknown", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := contextstrategy.NormalizeName(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizeName() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("NormalizeName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNew_SelectsConfiguredStrategy(t *testing.T) {
	t.Run("last user messages", func(t *testing.T) {
		strategy, err := contextstrategy.New(contextstrategy.Config{
			Name:             contextstrategy.StrategyLastUserMessages,
			LastUserMessages: 2,
		})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}

		store := &stubStore{messages: []db.Message{
			{Role: nexosapi.RoleUser, Content: "u1"},
			{Role: nexosapi.RoleAssistant, Content: "a1"},
		}}
		messages, buildErr := strategy.Build(context.Background(), store, 123, "u2")
		if buildErr != nil {
			t.Fatalf("Build() error = %v", buildErr)
		}

		assertMessages(t, messages, []expectedMessage{
			{role: nexosapi.RoleUser, content: "u1"},
			{role: nexosapi.RoleSystem, content: "a1"},
			{role: nexosapi.RoleUser, content: "u2"},
		})
	})

	t.Run("time window", func(t *testing.T) {
		strategy, err := contextstrategy.New(contextstrategy.Config{
			Name:       contextstrategy.StrategyTimeWindow,
			TimeWindow: time.Minute,
		})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}

		store := &stubStore{messages: []db.Message{{Role: nexosapi.RoleUser, Content: "u1"}}}
		messages, buildErr := strategy.Build(context.Background(), store, 123, "u2")
		if buildErr != nil {
			t.Fatalf("Build() error = %v", buildErr)
		}
		if store.calls != 1 {
			t.Fatalf("GetMessages() calls = %d, want 1", store.calls)
		}
		if store.since.IsZero() {
			t.Fatal("GetMessages() since should not be zero")
		}

		assertMessages(t, messages, []expectedMessage{
			{role: nexosapi.RoleUser, content: "u1"},
			{role: nexosapi.RoleUser, content: "u2"},
		})
	})
}

func TestNew_RejectsUnknownStrategy(t *testing.T) {
	_, err := contextstrategy.New(contextstrategy.Config{Name: "unknown"})
	if err == nil {
		t.Fatal("expected error for unknown strategy, got nil")
	}
}
