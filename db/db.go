package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database"
	"github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	_ "github.com/go-sql-driver/mysql" // register MySQL driver
	_ "github.com/lib/pq"              // register PostgreSQL driver
	_ "modernc.org/sqlite"             // register SQLite driver
)

//go:embed migrations/*/*.sql
var migrationFiles embed.FS

type Message struct {
	Role      string
	Content   string
	CreatedAt time.Time
}

const (
	driverSQLite      = "sqlite"
	driverPostgres    = "postgres"
	driverPostgresAlt = "postgresql"
	driverMySQL       = "mysql"
)

type Config struct {
	Driver   string
	Host     string
	Port     string
	Database string
	User     string
	Password string
	SSLMode  string
	Path     string
}

func LoadConfig() *Config {
	return &Config{
		Driver:   getEnv("DB_DRIVER", driverSQLite),
		Host:     getEnv("DB_HOST", "localhost"),
		Port:     getEnv("DB_PORT", ""),
		Database: getEnv("DB_NAME", "bot"),
		User:     getEnv("DB_USER", ""),
		Password: getEnv("DB_PASSWORD", ""),
		SSLMode:  getEnv("DB_SSL_MODE", "disable"),
		Path:     getEnv("DB_PATH", "bot.db"),
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func NewConnection(cfg *Config) (*sql.DB, error) {
	var dsn string

	switch cfg.Driver {
	case driverSQLite:
		dsn = cfg.Path
	case driverPostgres, driverPostgresAlt:
		dsn = fmt.Sprintf("host=%s user=%s password=%s dbname=%s sslmode=%s",
			cfg.Host, cfg.User, cfg.Password, cfg.Database, cfg.SSLMode)
		if cfg.Port != "" {
			dsn = fmt.Sprintf("%s port=%s", dsn, cfg.Port)
		}
	case driverMySQL:
		dsn = fmt.Sprintf("%s:%s@tcp(%s:%s)/%s",
			cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.Database)
	default:
		return nil, fmt.Errorf("unsupported database driver: %s", cfg.Driver)
	}

	db, err := sql.Open(cfg.Driver, dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	if pingErr := db.PingContext(context.Background()); pingErr != nil {
		return nil, fmt.Errorf("failed to ping database: %w", pingErr)
	}

	slog.Info("Connected to database", "driver", cfg.Driver)
	return db, nil
}

func RunMigrations(db *sql.DB, driver string) error {
	driverName, err := normalizeDriverName(driver)
	if err != nil {
		return fmt.Errorf("unsupported driver for migrations: %w", err)
	}

	migrator, migratorErr := createMigrator(db, driverName)
	if migratorErr != nil {
		return fmt.Errorf("failed to create migrator: %w", migratorErr)
	}

	upErr := migrator.Up()
	if upErr != nil && !errors.Is(upErr, migrate.ErrNoChange) {
		return fmt.Errorf("migration failed: %w", upErr)
	}

	slog.Info("Database migrations completed", "driver", driver)
	return nil
}

func createMigrator(db *sql.DB, driver string) (*migrate.Migrate, error) {
	instance, err := databaseInstance(db, driver)
	if err != nil {
		return nil, err
	}

	sourceDriver, err := iofs.New(migrationFiles, "migrations/"+driver)
	if err != nil {
		return nil, fmt.Errorf("failed to load embedded migrations: %w", err)
	}

	return migrate.NewWithInstance("iofs", sourceDriver, driver, instance)
}

func databaseInstance(db *sql.DB, driver string) (database.Driver, error) {
	switch driver {
	case driverSQLite:
		return sqlite.WithInstance(db, &sqlite.Config{})
	case driverPostgres:
		return postgres.WithInstance(db, &postgres.Config{})
	case driverMySQL:
		return mysql.WithInstance(db, &mysql.Config{})
	default:
		return nil, fmt.Errorf("unsupported driver: %s", driver)
	}
}

func normalizeDriverName(driver string) (string, error) {
	switch driver {
	case driverSQLite:
		return driverSQLite, nil
	case driverPostgres, driverPostgresAlt:
		return driverPostgres, nil
	case driverMySQL:
		return driverMySQL, nil
	default:
		return "", fmt.Errorf("unknown driver: %s", driver)
	}
}

type Encryptor interface {
	Encrypt(plaintext string) (string, error)
	Decrypt(ciphertext string) (string, error)
}

type Store struct {
	db        *sql.DB
	driver    string
	encryptor Encryptor
}

func NewStore(db *sql.DB, driver string, opts ...StoreOption) *Store {
	s := &Store{db: db, driver: driver}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

type StoreOption func(*Store)

func WithEncryptor(enc Encryptor) StoreOption {
	return func(s *Store) {
		s.encryptor = enc
	}
}

func (s *Store) SaveAPIKey(ctx context.Context, chatID int64, apiKey string) error {
	storedKey := apiKey
	if s.encryptor != nil && apiKey != "" {
		encrypted, err := s.encryptor.Encrypt(apiKey)
		if err != nil {
			return fmt.Errorf("failed to encrypt API key: %w", err)
		}
		storedKey = encrypted
	}

	var query string

	switch s.driver {
	case driverSQLite:
		query = `
			INSERT INTO api_keys (chat_id, api_key) VALUES (?, ?)
			ON CONFLICT(chat_id) DO UPDATE SET
				api_key = excluded.api_key,
				updated_at = CURRENT_TIMESTAMP`
	case driverPostgres, driverPostgresAlt:
		query = `
			INSERT INTO api_keys (chat_id, api_key) VALUES ($1, $2)
			ON CONFLICT(chat_id) DO UPDATE SET
				api_key = EXCLUDED.api_key,
				updated_at = CURRENT_TIMESTAMP`
	case driverMySQL:
		query = `
			INSERT INTO api_keys (chat_id, api_key) VALUES (?, ?)
			ON DUPLICATE KEY UPDATE
				api_key = VALUES(api_key),
				updated_at = CURRENT_TIMESTAMP`
	}

	_, err := s.db.ExecContext(ctx, query, chatID, storedKey)
	if err != nil {
		return fmt.Errorf("failed to save API key: %w", err)
	}
	return nil
}

func (s *Store) GetAPIKey(ctx context.Context, chatID int64) (string, error) {
	var query string

	switch s.driver {
	case driverPostgres, driverPostgresAlt:
		query = `SELECT api_key FROM api_keys WHERE chat_id = $1`
	default:
		query = `SELECT api_key FROM api_keys WHERE chat_id = ?`
	}

	var apiKey string
	scanErr := s.db.QueryRowContext(ctx, query, chatID).Scan(&apiKey)
	if scanErr == sql.ErrNoRows {
		return "", nil
	}
	if scanErr != nil {
		return "", fmt.Errorf("failed to get API key: %w", scanErr)
	}

	if s.encryptor != nil && apiKey != "" {
		decrypted, err := s.encryptor.Decrypt(apiKey)
		if err != nil {
			return "", fmt.Errorf("failed to decrypt API key: %w", err)
		}
		return decrypted, nil
	}
	return apiKey, nil
}

func (s *Store) SaveModel(ctx context.Context, chatID int64, model string) error {
	var query string

	switch s.driver {
	case driverSQLite:
		query = `
			INSERT INTO api_keys (chat_id, api_key, model) VALUES (?, '', ?)
			ON CONFLICT(chat_id) DO UPDATE SET
				model = excluded.model,
				updated_at = CURRENT_TIMESTAMP`
	case driverPostgres, driverPostgresAlt:
		query = `
			INSERT INTO api_keys (chat_id, api_key, model) VALUES ($1, '', $2)
			ON CONFLICT(chat_id) DO UPDATE SET
				model = EXCLUDED.model,
				updated_at = CURRENT_TIMESTAMP`
	case driverMySQL:
		query = `
			INSERT INTO api_keys (chat_id, api_key, model) VALUES (?, '', ?)
			ON DUPLICATE KEY UPDATE
				model = VALUES(model),
				updated_at = CURRENT_TIMESTAMP`
	}

	_, err := s.db.ExecContext(ctx, query, chatID, model)
	if err != nil {
		return fmt.Errorf("failed to save model: %w", err)
	}
	return nil
}

func (s *Store) GetModel(ctx context.Context, chatID int64) (string, error) {
	var query string

	switch s.driver {
	case driverPostgres, driverPostgresAlt:
		query = `SELECT COALESCE(model, '') FROM api_keys WHERE chat_id = $1`
	default:
		query = `SELECT COALESCE(model, '') FROM api_keys WHERE chat_id = ?`
	}

	var model string
	scanErr := s.db.QueryRowContext(ctx, query, chatID).Scan(&model)
	if scanErr == sql.ErrNoRows {
		return "", nil
	}
	if scanErr != nil {
		return "", fmt.Errorf("failed to get model: %w", scanErr)
	}
	return model, nil
}

func (s *Store) SaveMessage(ctx context.Context, chatID int64, role, content string) error {
	var query string

	switch s.driver {
	case driverPostgres, driverPostgresAlt:
		query = `INSERT INTO messages (chat_id, role, content) VALUES ($1, $2, $3)`
	default:
		query = `INSERT INTO messages (chat_id, role, content) VALUES (?, ?, ?)`
	}

	_, err := s.db.ExecContext(ctx, query, chatID, role, content)
	if err != nil {
		return fmt.Errorf("failed to save message: %w", err)
	}
	return nil
}

func (s *Store) GetMessages(ctx context.Context, chatID int64, since time.Time) ([]Message, error) {
	var query string
	var sinceParam any

	switch s.driver {
	case driverPostgres, driverPostgresAlt:
		query = `SELECT role, content, created_at FROM messages WHERE chat_id = $1 AND created_at >= $2 ORDER BY created_at ASC`
		sinceParam = since
	case driverSQLite:
		query = `SELECT role, content, created_at FROM messages WHERE chat_id = ? AND datetime(created_at) >= datetime(?) ORDER BY created_at ASC`
		sinceParam = since.UTC().Format("2006-01-02 15:04:05")
	default:
		query = `SELECT role, content, created_at FROM messages WHERE chat_id = ? AND created_at >= ? ORDER BY created_at ASC`
		sinceParam = since
	}

	rows, err := s.db.QueryContext(ctx, query, chatID, sinceParam)
	if err != nil {
		return nil, fmt.Errorf("failed to get messages: %w", err)
	}
	defer rows.Close()

	var messages []Message
	for rows.Next() {
		var msg Message
		if s.driver == driverSQLite {
			var createdAtStr string
			if scanErr := rows.Scan(&msg.Role, &msg.Content, &createdAtStr); scanErr != nil {
				return nil, fmt.Errorf("failed to scan message: %w", scanErr)
			}
			parsed, parseErr := time.Parse(time.RFC3339, createdAtStr)
			if parseErr != nil {
				return nil, fmt.Errorf("failed to parse created_at: %w", parseErr)
			}
			msg.CreatedAt = parsed
		} else {
			if scanErr := rows.Scan(&msg.Role, &msg.Content, &msg.CreatedAt); scanErr != nil {
				return nil, fmt.Errorf("failed to scan message: %w", scanErr)
			}
		}
		messages = append(messages, msg)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("error iterating messages: %w", rowsErr)
	}
	return messages, nil
}

func (s *Store) DeleteMessages(ctx context.Context, chatID int64) error {
	var query string

	switch s.driver {
	case driverPostgres, driverPostgresAlt:
		query = `DELETE FROM messages WHERE chat_id = $1`
	default:
		query = `DELETE FROM messages WHERE chat_id = ?`
	}

	_, err := s.db.ExecContext(ctx, query, chatID)
	if err != nil {
		return fmt.Errorf("failed to delete messages: %w", err)
	}
	return nil
}

func (s *Store) Close() error {
	if err := s.db.Close(); err != nil {
		return fmt.Errorf("failed to close database: %w", err)
	}
	return nil
}
