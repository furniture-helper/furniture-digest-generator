package logger

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
)

var (
	mu       sync.RWMutex
	instance = newLogger(os.Stderr, slog.LevelInfo)
)

func InitFromEnv() error {
	value := strings.TrimSpace(os.Getenv("LOG_LEVEL"))
	if value == "" {
		value = "INFO"
	}

	level, err := parseLevel(value)
	if err != nil {
		return err
	}

	configured := newLogger(os.Stderr, level)
	mu.Lock()
	instance = configured
	mu.Unlock()
	slog.SetDefault(configured)
	return nil
}

func newLogger(output io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(output, &slog.HandlerOptions{Level: level}))
}

func Get() *slog.Logger {
	mu.RLock()
	defer mu.RUnlock()
	return instance
}

func parseLevel(value string) (slog.Level, error) {
	switch strings.ToUpper(value) {
	case "DEBUG":
		return slog.LevelDebug, nil
	case "INFO":
		return slog.LevelInfo, nil
	case "ERROR":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("LOG_LEVEL must be DEBUG, INFO, or ERROR; got %q", value)
	}
}
