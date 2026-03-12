package db_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	encrypt "telegram-bot/crypto"
	"telegram-bot/db"
)

const (
	testDriver              = "sqlite"
	testChatID        int64 = 123456789
	testEncryptionKey       = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

func setupTestStore(t *testing.T, filename string, opts ...db.StoreOption) (*db.Store, *sql.DB, func()) {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), filename)
	cfg := &db.Config{
		Driver: testDriver,
		Path:   dbPath,
	}

	dbConn, err := db.NewConnection(cfg)
	if err != nil {
		t.Fatalf("Failed to create test database: %v", err)
	}

	if migrationErr := db.RunMigrations(dbConn, cfg.Driver); migrationErr != nil {
		t.Fatalf("Failed to initialize test schema: %v", migrationErr)
	}

	store := db.NewStore(dbConn, cfg.Driver, opts...)
	cleanup := func() {
		if closeErr := store.Close(); closeErr != nil {
			t.Logf("Warning: failed to close test database: %v", closeErr)
		}
		if removeErr := os.Remove(dbPath); removeErr != nil {
			t.Logf("Warning: failed to remove test database: %v", removeErr)
		}
	}

	return store, dbConn, cleanup
}

func newTestStore(t *testing.T, opts ...db.StoreOption) (*db.Store, func()) {
	t.Helper()

	store, _, cleanup := setupTestStore(t, "test.db", opts...)
	return store, cleanup
}

func newEncryptedTestStore(t *testing.T) (*db.Store, func()) {
	t.Helper()
	return newTestStore(t, db.WithEncryptor(newTestEncryptor(t)))
}

func newTestEncryptor(t *testing.T) *encrypt.Encryptor {
	t.Helper()

	enc, err := encrypt.NewEncryptor(testEncryptionKey)
	if err != nil {
		t.Fatalf("Failed to create encryptor: %v", err)
	}
	return enc
}

func unsetDBEnv(t *testing.T) {
	t.Helper()

	for _, key := range []string{
		"DB_DRIVER",
		"DB_HOST",
		"DB_PORT",
		"DB_NAME",
		"DB_USER",
		"DB_PASSWORD",
		"DB_SSL_MODE",
		"DB_PATH",
	} {
		t.Setenv(key, "")
	}
}

func TestRunMigrations_UsesEmbeddedMigrations(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "embedded.db")
	isolatedDir := filepath.Join(tempDir, "isolated")

	if err := os.Mkdir(isolatedDir, 0o755); err != nil {
		t.Fatalf("Failed to create isolated directory: %v", err)
	}

	t.Chdir(isolatedDir)

	cfg := &db.Config{
		Driver: testDriver,
		Path:   dbPath,
	}

	dbConn, err := db.NewConnection(cfg)
	if err != nil {
		t.Fatalf("Failed to create database connection: %v", err)
	}
	defer dbConn.Close()

	if migrationErr := db.RunMigrations(dbConn, cfg.Driver); migrationErr != nil {
		t.Fatalf("RunMigrations() error = %v", migrationErr)
	}

	var tableName string
	err = dbConn.QueryRowContext(
		context.Background(),
		"SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'api_keys'",
	).Scan(&tableName)
	if err != nil {
		t.Fatalf("Failed to verify migrated table: %v", err)
	}
	if tableName != "api_keys" {
		t.Errorf("Migrated table = %q, want %q", tableName, "api_keys")
	}
}

func assertStoredAPIKey(ctx context.Context, t *testing.T, store *db.Store, chatID int64, want string) {
	t.Helper()

	got, err := store.GetAPIKey(ctx, chatID)
	if err != nil {
		t.Fatalf("GetAPIKey() error = %v", err)
	}
	if got != want {
		t.Errorf("GetAPIKey() = %q, want %q", got, want)
	}
}

func mustSaveMessage(ctx context.Context, t *testing.T, store *db.Store, chatID int64, role, content string) {
	t.Helper()

	if err := store.SaveMessage(ctx, chatID, role, content); err != nil {
		t.Fatalf("SaveMessage() error = %v", err)
	}
}

func mustGetMessages(ctx context.Context, t *testing.T, store *db.Store, chatID int64, since time.Time) []db.Message {
	t.Helper()

	messages, err := store.GetMessages(ctx, chatID, since)
	if err != nil {
		t.Fatalf("GetMessages() error = %v", err)
	}
	return messages
}

func TestSaveAPIKey_NewKey(t *testing.T) {
	store, cleanup := newTestStore(t)
	defer cleanup()

	ctx := context.Background()
	const apiKey = "test-api-key-12345"

	if err := store.SaveAPIKey(ctx, testChatID, apiKey); err != nil {
		t.Fatalf("SaveAPIKey() error = %v, want nil", err)
	}

	assertStoredAPIKey(ctx, t, store, testChatID, apiKey)
}

func TestSaveAPIKey_UpdateExisting(t *testing.T) {
	store, cleanup := newTestStore(t)
	defer cleanup()

	ctx := context.Background()
	const firstKey = "first-api-key-12345"
	const secondKey = "second-api-key-67890"

	if err := store.SaveAPIKey(ctx, testChatID, firstKey); err != nil {
		t.Fatalf("First SaveAPIKey() error = %v", err)
	}
	if err := store.SaveAPIKey(ctx, testChatID, secondKey); err != nil {
		t.Fatalf("Second SaveAPIKey() error = %v", err)
	}

	assertStoredAPIKey(ctx, t, store, testChatID, secondKey)
}

func TestGetAPIKey_NotFound(t *testing.T) {
	store, cleanup := newTestStore(t)
	defer cleanup()

	ctx := context.Background()
	apiKey, err := store.GetAPIKey(ctx, 999999999)
	if err != nil {
		t.Fatalf("GetAPIKey() error = %v, want nil", err)
	}
	if apiKey != "" {
		t.Errorf("GetAPIKey() = %q, want empty string", apiKey)
	}
}

func TestGetAPIKey_MultipleUsers(t *testing.T) {
	store, cleanup := newTestStore(t)
	defer cleanup()

	ctx := context.Background()
	testCases := []struct {
		chatID int64
		apiKey string
	}{
		{chatID: 111111111, apiKey: "user1-api-key"},
		{chatID: 222222222, apiKey: "user2-api-key"},
		{chatID: 333333333, apiKey: "user3-api-key"},
	}

	for _, tc := range testCases {
		if err := store.SaveAPIKey(ctx, tc.chatID, tc.apiKey); err != nil {
			t.Fatalf("SaveAPIKey(%d) error = %v", tc.chatID, err)
		}
	}

	for _, tc := range testCases {
		assertStoredAPIKey(ctx, t, store, tc.chatID, tc.apiKey)
	}
}

func TestSaveAPIKey_EmptyKey(t *testing.T) {
	store, cleanup := newTestStore(t)
	defer cleanup()

	ctx := context.Background()
	const emptyKey = ""

	if err := store.SaveAPIKey(ctx, testChatID, emptyKey); err != nil {
		t.Fatalf("SaveAPIKey() with empty key error = %v, want nil", err)
	}

	assertStoredAPIKey(ctx, t, store, testChatID, emptyKey)
}

func TestSaveAPIKey_LongKey(t *testing.T) {
	store, cleanup := newTestStore(t)
	defer cleanup()

	ctx := context.Background()
	longKey := "sk-" + string(make([]byte, 1000))

	if err := store.SaveAPIKey(ctx, testChatID, longKey); err != nil {
		t.Fatalf("SaveAPIKey() with long key error = %v, want nil", err)
	}

	assertStoredAPIKey(ctx, t, store, testChatID, longKey)
}

func TestLoadConfig_Defaults(t *testing.T) {
	unsetDBEnv(t)

	cfg := db.LoadConfig()
	tests := []struct {
		field string
		got   string
		want  string
	}{
		{field: "Driver", got: cfg.Driver, want: "sqlite"},
		{field: "Host", got: cfg.Host, want: "localhost"},
		{field: "Database", got: cfg.Database, want: "bot"},
		{field: "Path", got: cfg.Path, want: "bot.db"},
	}

	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s = %q, want %q", tt.field, tt.got, tt.want)
		}
	}
}

func TestLoadConfig_EnvOverrides(t *testing.T) {
	t.Setenv("DB_DRIVER", "postgres")
	t.Setenv("DB_HOST", "testhost")
	t.Setenv("DB_PORT", "5432")
	t.Setenv("DB_NAME", "testdb")
	t.Setenv("DB_USER", "testuser")
	t.Setenv("DB_PASSWORD", "testpass")
	t.Setenv("DB_PATH", "custom.db")

	cfg := db.LoadConfig()
	tests := []struct {
		field string
		got   string
		want  string
	}{
		{field: "Driver", got: cfg.Driver, want: "postgres"},
		{field: "Host", got: cfg.Host, want: "testhost"},
		{field: "Port", got: cfg.Port, want: "5432"},
		{field: "Database", got: cfg.Database, want: "testdb"},
		{field: "User", got: cfg.User, want: "testuser"},
		{field: "Password", got: cfg.Password, want: "testpass"},
		{field: "Path", got: cfg.Path, want: "custom.db"},
	}

	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s = %q, want %q", tt.field, tt.got, tt.want)
		}
	}
}

func TestSaveMessage_And_GetMessages(t *testing.T) {
	store, cleanup := newTestStore(t)
	defer cleanup()

	ctx := context.Background()
	mustSaveMessage(ctx, t, store, testChatID, "user", "hello")
	mustSaveMessage(ctx, t, store, testChatID, "assistant", "hi there")

	messages := mustGetMessages(ctx, t, store, testChatID, time.Now().Add(-time.Hour))
	if len(messages) != 2 {
		t.Fatalf("GetMessages() got %d messages, want 2", len(messages))
	}
	if messages[0].Role != "user" || messages[0].Content != "hello" {
		t.Errorf("messages[0] = {%q, %q}, want {user, hello}", messages[0].Role, messages[0].Content)
	}
	if messages[1].Role != "assistant" || messages[1].Content != "hi there" {
		t.Errorf("messages[1] = {%q, %q}, want {assistant, hi there}", messages[1].Role, messages[1].Content)
	}
}

func TestGetMessages_DifferentChats(t *testing.T) {
	store, cleanup := newTestStore(t)
	defer cleanup()

	ctx := context.Background()
	chat1 := int64(111)
	chat2 := int64(222)
	mustSaveMessage(ctx, t, store, chat1, "user", "msg for chat1")
	mustSaveMessage(ctx, t, store, chat2, "user", "msg for chat2")

	messages := mustGetMessages(ctx, t, store, chat1, time.Now().Add(-time.Hour))
	if len(messages) != 1 {
		t.Fatalf("GetMessages(chat1) got %d messages, want 1", len(messages))
	}
	if messages[0].Content != "msg for chat1" {
		t.Errorf("got content %q, want %q", messages[0].Content, "msg for chat1")
	}
}

func TestGetMessages_Empty(t *testing.T) {
	store, cleanup := newTestStore(t)
	defer cleanup()

	ctx := context.Background()
	messages := mustGetMessages(ctx, t, store, 999, time.Now().Add(-time.Hour))
	if len(messages) != 0 {
		t.Errorf("GetMessages() got %d messages, want 0", len(messages))
	}
}

func TestDeleteMessages(t *testing.T) {
	store, cleanup := newTestStore(t)
	defer cleanup()

	ctx := context.Background()
	mustSaveMessage(ctx, t, store, testChatID, "user", "hello")
	mustSaveMessage(ctx, t, store, testChatID, "assistant", "hi")

	if err := store.DeleteMessages(ctx, testChatID); err != nil {
		t.Fatalf("DeleteMessages() error = %v", err)
	}

	messages := mustGetMessages(ctx, t, store, testChatID, time.Now().Add(-time.Hour))
	if len(messages) != 0 {
		t.Errorf("GetMessages() after delete got %d messages, want 0", len(messages))
	}
}

func TestDeleteMessages_OnlyAffectsTargetChat(t *testing.T) {
	store, cleanup := newTestStore(t)
	defer cleanup()

	ctx := context.Background()
	chat1 := int64(111)
	chat2 := int64(222)
	mustSaveMessage(ctx, t, store, chat1, "user", "chat1 msg")
	mustSaveMessage(ctx, t, store, chat2, "user", "chat2 msg")

	if err := store.DeleteMessages(ctx, chat1); err != nil {
		t.Fatalf("DeleteMessages() error = %v", err)
	}

	messages := mustGetMessages(ctx, t, store, chat2, time.Now().Add(-time.Hour))
	if len(messages) != 1 {
		t.Errorf("GetMessages(chat2) after deleting chat1 got %d, want 1", len(messages))
	}
}

func TestSaveAPIKey_Encrypted(t *testing.T) {
	store, cleanup := newEncryptedTestStore(t)
	defer cleanup()

	ctx := context.Background()
	const apiKey = "nexos-test-encrypted-key"

	if err := store.SaveAPIKey(ctx, testChatID, apiKey); err != nil {
		t.Fatalf("SaveAPIKey() error = %v", err)
	}

	assertStoredAPIKey(ctx, t, store, testChatID, apiKey)
}

func TestSaveAPIKey_EncryptedNotPlaintext(t *testing.T) {
	store, dbConn, cleanup := setupTestStore(t, "test_enc_raw.db", db.WithEncryptor(newTestEncryptor(t)))
	defer cleanup()

	ctx := context.Background()
	const chatID int64 = 42
	const apiKey = "nexos-secret-key-12345"

	if err := store.SaveAPIKey(ctx, chatID, apiKey); err != nil {
		t.Fatalf("SaveAPIKey() error = %v", err)
	}

	var raw string
	err := dbConn.QueryRowContext(ctx, "SELECT api_key FROM api_keys WHERE chat_id = ?", chatID).Scan(&raw)
	if err != nil {
		t.Fatalf("raw query error = %v", err)
	}
	if raw == apiKey {
		t.Error("API key stored as plaintext in database — encryption is not working")
	}
}

func TestNewConnection_UnsupportedDriver(t *testing.T) {
	cfg := &db.Config{Driver: "unsupported"}

	if _, err := db.NewConnection(cfg); err == nil {
		t.Error("NewConnection() with unsupported driver = nil, want error")
	}
}
