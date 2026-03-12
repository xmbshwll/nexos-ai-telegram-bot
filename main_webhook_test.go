package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type webhookInfoResult struct {
	info *models.WebhookInfo
	err  error
}

type deleteWebhookResult struct {
	ok  bool
	err error
}

type setMyCommandsResult struct {
	ok  bool
	err error
}

type mockWebhookManager struct {
	webhookInfoResults   []webhookInfoResult
	deleteWebhookResults []deleteWebhookResult

	getWebhookInfoCalls int
	deleteWebhookCalls  int
	deleteWebhookParams []*bot.DeleteWebhookParams
}

type mockCommandMenuManager struct {
	results []setMyCommandsResult

	calls  int
	params []*bot.SetMyCommandsParams
}

func (m *mockWebhookManager) GetWebhookInfo(_ context.Context) (*models.WebhookInfo, error) {
	result := lastWebhookInfoResult(m.webhookInfoResults, m.getWebhookInfoCalls)
	m.getWebhookInfoCalls++
	return result.info, result.err
}

func (m *mockWebhookManager) DeleteWebhook(_ context.Context, params *bot.DeleteWebhookParams) (bool, error) {
	result := lastDeleteWebhookResult(m.deleteWebhookResults, m.deleteWebhookCalls)
	m.deleteWebhookCalls++
	m.deleteWebhookParams = append(m.deleteWebhookParams, params)
	return result.ok, result.err
}

func lastWebhookInfoResult(results []webhookInfoResult, index int) webhookInfoResult {
	if len(results) == 0 {
		return webhookInfoResult{info: &models.WebhookInfo{}}
	}
	if index >= len(results) {
		return results[len(results)-1]
	}
	return results[index]
}

func lastDeleteWebhookResult(results []deleteWebhookResult, index int) deleteWebhookResult {
	if len(results) == 0 {
		return deleteWebhookResult{ok: true}
	}
	if index >= len(results) {
		return results[len(results)-1]
	}
	return results[index]
}

func (m *mockCommandMenuManager) SetMyCommands(_ context.Context, params *bot.SetMyCommandsParams) (bool, error) {
	result := setMyCommandsResult{ok: true}
	if len(m.results) > 0 {
		if m.calls >= len(m.results) {
			result = m.results[len(m.results)-1]
		} else {
			result = m.results[m.calls]
		}
	}

	m.calls++
	m.params = append(m.params, params)
	return result.ok, result.err
}

func TestSafeWebhookURL(t *testing.T) {
	tests := []struct {
		name   string
		rawURL string
		want   string
	}{
		{name: "empty", rawURL: "", want: ""},
		{name: "valid https url", rawURL: "https://example.com/bot/secret-token", want: "https://example.com/..."},
		{name: "invalid url", rawURL: "://bad url", want: "<invalid>"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := safeWebhookURL(tt.rawURL); got != tt.want {
				t.Errorf("safeWebhookURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestShutdownSignals(t *testing.T) {
	got := shutdownSignals()
	want := []os.Signal{os.Interrupt, syscall.SIGTERM}

	if len(got) != len(want) {
		t.Fatalf("len(shutdownSignals()) = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("shutdownSignals()[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestPollingAllowedUpdates(t *testing.T) {
	got := pollingAllowedUpdates()
	want := bot.AllowedUpdates{updateTypeMessage, updateTypeCallback}

	if len(got) != len(want) {
		t.Fatalf("len(pollingAllowedUpdates()) = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("pollingAllowedUpdates()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestBotCommands(t *testing.T) {
	got := botCommands()
	want := []models.BotCommand{
		{Command: "start", Description: "Start the bot"},
		{Command: "help", Description: "Show help message"},
		{Command: "apikey", Description: "Save your Nexos API key"},
		{Command: "getapikey", Description: "Show whether your API key is set"},
		{Command: "model", Description: "Set the model used for chat"},
		{Command: "getmodel", Description: "Show the current model"},
		{Command: "listmodels", Description: "List available models"},
		{Command: "clear", Description: "Clear conversation history"},
	}

	if len(got) != len(want) {
		t.Fatalf("len(botCommands()) = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("botCommands()[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func assertBotCommandsEqual(t *testing.T, got []models.BotCommand) {
	t.Helper()

	want := botCommands()
	if len(got) != len(want) {
		t.Fatalf("len(SetMyCommands Commands) = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("SetMyCommands Commands[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestSyncCommandMenu_Success(t *testing.T) {
	manager := &mockCommandMenuManager{}

	if err := syncCommandMenu(context.Background(), manager); err != nil {
		t.Fatalf("syncCommandMenu() error = %v", err)
	}
	if manager.calls != 1 {
		t.Fatalf("SetMyCommands() calls = %d, want 1", manager.calls)
	}
	if len(manager.params) != 1 {
		t.Fatalf("len(SetMyCommands params) = %d, want 1", len(manager.params))
	}

	assertBotCommandsEqual(t, manager.params[0].Commands)
}

func TestSyncCommandMenu_ReturnsAPIError(t *testing.T) {
	manager := &mockCommandMenuManager{results: []setMyCommandsResult{{err: errors.New("telegram error")}}}

	err := syncCommandMenu(context.Background(), manager)
	if err == nil {
		t.Fatal("syncCommandMenu() expected error")
	}
	if !strings.Contains(err.Error(), "set bot commands") {
		t.Errorf("error = %v, want containing %q", err, "set bot commands")
	}
}

func TestSyncCommandMenu_ReturnsFalseResult(t *testing.T) {
	manager := &mockCommandMenuManager{results: []setMyCommandsResult{{ok: false}}}

	err := syncCommandMenu(context.Background(), manager)
	if err == nil {
		t.Fatal("syncCommandMenu() expected error")
	}
	if !strings.Contains(err.Error(), "returned false") {
		t.Errorf("error = %v, want containing %q", err, "returned false")
	}
}

func TestEnsurePollingMode_NoWebhookConfigured(t *testing.T) {
	manager := &mockWebhookManager{
		webhookInfoResults: []webhookInfoResult{{info: &models.WebhookInfo{}}},
	}

	if err := ensurePollingMode(context.Background(), manager); err != nil {
		t.Fatalf("ensurePollingMode() error = %v", err)
	}
	if manager.deleteWebhookCalls != 0 {
		t.Errorf("DeleteWebhook() calls = %d, want 0", manager.deleteWebhookCalls)
	}
}

func TestEnsurePollingMode_DeletesActiveWebhook(t *testing.T) {
	manager := &mockWebhookManager{
		webhookInfoResults: []webhookInfoResult{
			{info: &models.WebhookInfo{URL: "https://example.com/webhook", PendingUpdateCount: 3}},
			{info: &models.WebhookInfo{}},
		},
		deleteWebhookResults: []deleteWebhookResult{{ok: true}},
	}

	if err := ensurePollingMode(context.Background(), manager); err != nil {
		t.Fatalf("ensurePollingMode() error = %v", err)
	}
	if manager.deleteWebhookCalls != 1 {
		t.Errorf("DeleteWebhook() calls = %d, want 1", manager.deleteWebhookCalls)
	}
	if len(manager.deleteWebhookParams) != 1 || !manager.deleteWebhookParams[0].DropPendingUpdates {
		t.Fatal("DeleteWebhook() should be called with DropPendingUpdates=true")
	}
}

func TestEnsurePollingMode_RetriesUntilWebhookRemoved(t *testing.T) {
	manager := &mockWebhookManager{
		webhookInfoResults: []webhookInfoResult{
			{info: &models.WebhookInfo{URL: "https://example.com/webhook"}},
			{info: &models.WebhookInfo{URL: "https://example.com/webhook"}},
			{info: &models.WebhookInfo{}},
		},
		deleteWebhookResults: []deleteWebhookResult{{ok: true}, {ok: true}},
	}

	if err := ensurePollingModeWithRetryDelay(context.Background(), manager, 0); err != nil {
		t.Fatalf("ensurePollingModeWithRetryDelay() error = %v", err)
	}
	if manager.deleteWebhookCalls != 2 {
		t.Errorf("DeleteWebhook() calls = %d, want 2", manager.deleteWebhookCalls)
	}
}

func TestEnsurePollingMode_DeleteWebhookError(t *testing.T) {
	manager := &mockWebhookManager{
		webhookInfoResults:   []webhookInfoResult{{info: &models.WebhookInfo{URL: "https://example.com/webhook"}}},
		deleteWebhookResults: []deleteWebhookResult{{err: errors.New("telegram error")}},
	}

	err := ensurePollingMode(context.Background(), manager)
	if err == nil {
		t.Fatal("ensurePollingMode() expected error")
	}
	if !strings.Contains(err.Error(), "delete webhook") {
		t.Errorf("error = %v, want containing %q", err, "delete webhook")
	}
}

func TestEnsurePollingMode_FailsWhenWebhookStaysActive(t *testing.T) {
	manager := &mockWebhookManager{
		webhookInfoResults:   []webhookInfoResult{{info: &models.WebhookInfo{URL: "https://example.com/webhook"}}},
		deleteWebhookResults: []deleteWebhookResult{{ok: true}},
	}

	err := ensurePollingModeWithRetryDelay(context.Background(), manager, 0)
	if err == nil {
		t.Fatal("ensurePollingModeWithRetryDelay() expected error")
	}
	if !strings.Contains(err.Error(), "still active") {
		t.Errorf("error = %v, want containing %q", err, "still active")
	}
	if manager.deleteWebhookCalls != webhookDeleteAttempts {
		t.Errorf("DeleteWebhook() calls = %d, want %d", manager.deleteWebhookCalls, webhookDeleteAttempts)
	}
}
