package config_test

import (
	"errors"
	"log/slog"
	"testing"
	"time"

	"telegram-bot/config"
	"telegram-bot/contextstrategy"
)

type stringFieldExpectation struct {
	field string
	got   string
	want  string
}

func unsetConfigEnv(t *testing.T) {
	t.Helper()

	for _, key := range []string{
		"LOG_LEVEL",
		"TELEGRAM_BOT_TOKEN",
		"MESSAGE_UPDATE_INTERVAL",
		"CONTEXT_STRATEGY",
		"CONTEXT_LAST_USER_MESSAGES",
		"CONTEXT_TIME_WINDOW",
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

func assertStringFields(t *testing.T, tests []stringFieldExpectation) {
	t.Helper()

	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s = %q, want %q", tt.field, tt.got, tt.want)
		}
	}
}

func requireValidationField(t *testing.T, err error, wantField string) {
	t.Helper()

	if err == nil {
		t.Fatalf("expected validation error for %s, got nil", wantField)
	}

	var verr *config.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("expected ValidationError, got %T", err)
	}
	if verr.Field != wantField {
		t.Fatalf("Field = %q, want %q", verr.Field, wantField)
	}
}

func validConfig(modify func(*config.Config)) *config.Config {
	cfg := &config.Config{
		BotToken:              "valid_token",
		MessageUpdateInterval: config.MessageUpdateIntervalDefault.String(),
	}
	if modify != nil {
		modify(cfg)
	}
	return cfg
}

func TestLoad_Defaults(t *testing.T) {
	unsetConfigEnv(t)

	cfg := config.Load()
	if cfg.DB == nil {
		t.Fatal("DB should not be nil")
	}

	assertStringFields(t, []stringFieldExpectation{
		{field: "LogLevel", got: cfg.LogLevel, want: config.LogLevelDefault},
		{field: "BotToken", got: cfg.BotToken, want: ""},
		{
			field: "MessageUpdateInterval",
			got:   cfg.MessageUpdateInterval,
			want:  config.MessageUpdateIntervalDefault.String(),
		},
		{field: "ContextStrategy", got: cfg.ContextStrategy, want: contextstrategy.DefaultStrategy},
		{field: "ContextLastUserMessages", got: cfg.ContextLastUserMessages, want: "1"},
		{
			field: "ContextTimeWindow",
			got:   cfg.ContextTimeWindow,
			want:  contextstrategy.DefaultTimeWindow.String(),
		},
		{field: "DB.Driver", got: cfg.DB.Driver, want: "sqlite"},
	})
}

func TestLoad_EnvOverrides(t *testing.T) {
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("TELEGRAM_BOT_TOKEN", "test_token_123")
	t.Setenv("MESSAGE_UPDATE_INTERVAL", "750ms")
	t.Setenv("CONTEXT_STRATEGY", contextstrategy.StrategyTimeWindow)
	t.Setenv("CONTEXT_LAST_USER_MESSAGES", "3")
	t.Setenv("CONTEXT_TIME_WINDOW", "45m")
	t.Setenv("DB_DRIVER", "postgres")
	t.Setenv("DB_HOST", "dbhost")
	t.Setenv("DB_PORT", "5432")
	t.Setenv("DB_NAME", "testdb")
	t.Setenv("DB_USER", "testuser")
	t.Setenv("DB_PASSWORD", "testpass")
	t.Setenv("DB_SSL_MODE", "require")

	cfg := config.Load()
	if cfg.DB == nil {
		t.Fatal("DB should not be nil")
	}

	assertStringFields(t, []stringFieldExpectation{
		{field: "LogLevel", got: cfg.LogLevel, want: "debug"},
		{field: "BotToken", got: cfg.BotToken, want: "test_token_123"},
		{field: "MessageUpdateInterval", got: cfg.MessageUpdateInterval, want: "750ms"},
		{field: "ContextStrategy", got: cfg.ContextStrategy, want: contextstrategy.StrategyTimeWindow},
		{field: "ContextLastUserMessages", got: cfg.ContextLastUserMessages, want: "3"},
		{field: "ContextTimeWindow", got: cfg.ContextTimeWindow, want: "45m"},
		{field: "DB.Driver", got: cfg.DB.Driver, want: "postgres"},
		{field: "DB.Host", got: cfg.DB.Host, want: "dbhost"},
		{field: "DB.Port", got: cfg.DB.Port, want: "5432"},
		{field: "DB.Database", got: cfg.DB.Database, want: "testdb"},
		{field: "DB.User", got: cfg.DB.User, want: "testuser"},
		{field: "DB.Password", got: cfg.DB.Password, want: "testpass"},
		{field: "DB.SSLMode", got: cfg.DB.SSLMode, want: "require"},
	})
}

func TestLoad_LogLevelVariants(t *testing.T) {
	tests := []struct {
		name     string
		envValue string
		want     string
	}{
		{name: "lowercase debug", envValue: "debug", want: "debug"},
		{name: "uppercase DEBUG", envValue: "DEBUG", want: "DEBUG"},
		{name: "mixed case Debug", envValue: "Debug", want: "Debug"},
		{name: "lowercase info", envValue: "info", want: "info"},
		{name: "uppercase INFO", envValue: "INFO", want: "INFO"},
		{name: "lowercase warn", envValue: "warn", want: "warn"},
		{name: "uppercase WARN", envValue: "WARN", want: "WARN"},
		{name: "warning", envValue: "warning", want: "warning"},
		{name: "lowercase error", envValue: "error", want: "error"},
		{name: "uppercase ERROR", envValue: "ERROR", want: "ERROR"},
		{name: "empty defaults to info", envValue: "", want: "info"},
		{name: "invalid stores as-is", envValue: "invalid", want: "invalid"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("LOG_LEVEL", tt.envValue)

			cfg := config.Load()
			if cfg.LogLevel != tt.want {
				t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, tt.want)
			}
		})
	}
}

func TestValidate_InvalidConfig(t *testing.T) {
	tests := []struct {
		name      string
		cfg       *config.Config
		wantField string
	}{
		{name: "missing bot token", cfg: &config.Config{}, wantField: "BotToken"},
		{
			name: "invalid message update interval",
			cfg: validConfig(func(cfg *config.Config) {
				cfg.MessageUpdateInterval = "not-a-duration"
			}),
			wantField: "MessageUpdateInterval",
		},
		{
			name: "invalid context strategy",
			cfg: validConfig(func(cfg *config.Config) {
				cfg.ContextStrategy = "unsupported"
			}),
			wantField: "ContextStrategy",
		},
		{
			name: "invalid context last user messages",
			cfg: validConfig(func(cfg *config.Config) {
				cfg.ContextStrategy = contextstrategy.StrategyLastUserMessages
				cfg.ContextLastUserMessages = "0"
			}),
			wantField: "ContextLastUserMessages",
		},
		{
			name: "invalid context time window",
			cfg: validConfig(func(cfg *config.Config) {
				cfg.ContextStrategy = contextstrategy.StrategyTimeWindow
				cfg.ContextTimeWindow = "not-a-duration"
			}),
			wantField: "ContextTimeWindow",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireValidationField(t, tt.cfg.Validate(), tt.wantField)
		})
	}
}

func TestValidate_IgnoresUnusedStrategySpecificSettings(t *testing.T) {
	tests := []struct {
		name string
		cfg  *config.Config
	}{
		{
			name: "last user messages ignores time window",
			cfg: validConfig(func(cfg *config.Config) {
				cfg.ContextStrategy = contextstrategy.StrategyLastUserMessages
				cfg.ContextLastUserMessages = "2"
				cfg.ContextTimeWindow = "not-a-duration"
			}),
		},
		{
			name: "time window ignores last user messages",
			cfg: validConfig(func(cfg *config.Config) {
				cfg.ContextStrategy = contextstrategy.StrategyTimeWindow
				cfg.ContextLastUserMessages = "0"
				cfg.ContextTimeWindow = "15m"
			}),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.cfg.Validate(); err != nil {
				t.Errorf("expected nil error, got %v", err)
			}
		})
	}
}

func TestValidate_ValidConfig(t *testing.T) {
	cfg := validConfig(func(cfg *config.Config) {
		cfg.ContextStrategy = contextstrategy.StrategyLastUserMessages
		cfg.ContextLastUserMessages = "2"
		cfg.ContextTimeWindow = "15m"
	})

	if err := cfg.Validate(); err != nil {
		t.Errorf("expected nil error, got %v", err)
	}
}

func TestMessageUpdateIntervalDuration(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    time.Duration
		wantErr bool
	}{
		{name: "configured value", value: "750ms", want: 750 * time.Millisecond},
		{name: "default value", value: "", want: config.MessageUpdateIntervalDefault},
		{name: "invalid value", value: "not-a-duration", wantErr: true},
		{name: "negative value", value: "-1s", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (&config.Config{MessageUpdateInterval: tt.value}).MessageUpdateIntervalDuration()
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("MessageUpdateIntervalDuration() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("MessageUpdateIntervalDuration() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestContextStrategyName(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    string
		wantErr bool
	}{
		{name: "default", value: "", want: contextstrategy.DefaultStrategy},
		{
			name:  "explicit time window",
			value: contextstrategy.StrategyTimeWindow,
			want:  contextstrategy.StrategyTimeWindow,
		},
		{name: "invalid", value: "unknown", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (&config.Config{ContextStrategy: tt.value}).ContextStrategyName()
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("ContextStrategyName() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("ContextStrategyName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestContextLastUserMessagesCount(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    int
		wantErr bool
	}{
		{name: "configured value", value: "3", want: 3},
		{name: "default value", value: "", want: contextstrategy.DefaultLastUserMessages},
		{name: "zero", value: "0", wantErr: true},
		{name: "invalid", value: "three", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (&config.Config{ContextLastUserMessages: tt.value}).ContextLastUserMessagesCount()
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("ContextLastUserMessagesCount() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("ContextLastUserMessagesCount() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestContextTimeWindowDuration(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    time.Duration
		wantErr bool
	}{
		{name: "configured value", value: "45m", want: 45 * time.Minute},
		{name: "default value", value: "", want: contextstrategy.DefaultTimeWindow},
		{name: "invalid", value: "not-a-duration", wantErr: true},
		{name: "negative", value: "-1m", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (&config.Config{ContextTimeWindow: tt.value}).ContextTimeWindowDuration()
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("ContextTimeWindowDuration() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("ContextTimeWindowDuration() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestContextStrategyConfig(t *testing.T) {
	tests := []struct {
		name    string
		cfg     *config.Config
		want    contextstrategy.Config
		wantErr bool
	}{
		{
			name: "default",
			cfg:  &config.Config{},
			want: contextstrategy.Config{
				Name:             contextstrategy.DefaultStrategy,
				LastUserMessages: contextstrategy.DefaultLastUserMessages,
			},
		},
		{
			name: "last user messages",
			cfg: &config.Config{
				ContextStrategy:         contextstrategy.StrategyLastUserMessages,
				ContextLastUserMessages: "3",
				ContextTimeWindow:       "45m",
			},
			want: contextstrategy.Config{
				Name:             contextstrategy.StrategyLastUserMessages,
				LastUserMessages: 3,
			},
		},
		{
			name: "time window",
			cfg: &config.Config{
				ContextStrategy:   contextstrategy.StrategyTimeWindow,
				ContextTimeWindow: "45m",
			},
			want: contextstrategy.Config{
				Name:       contextstrategy.StrategyTimeWindow,
				TimeWindow: 45 * time.Minute,
			},
		},
		{
			name:    "invalid strategy",
			cfg:     &config.Config{ContextStrategy: "unknown"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.cfg.ContextStrategyConfig()
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("ContextStrategyConfig() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("ContextStrategyConfig() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestConfigureLogging(t *testing.T) {
	for _, level := range []string{"debug", "warning", "invalid"} {
		t.Run(level, func(t *testing.T) {
			config.ConfigureLogging(level)
			if slog.Default() == nil {
				t.Fatal("default logger should not be nil")
			}
		})
	}
}

func TestValidationError_Error(t *testing.T) {
	err := &config.ValidationError{
		Field:   "TestField",
		Message: "test error message",
	}

	const want = "TestField: test error message"
	if err.Error() != want {
		t.Errorf("Error() = %q, want %q", err.Error(), want)
	}
}
