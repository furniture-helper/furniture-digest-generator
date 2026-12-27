package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"
)

func TestInitFromEnv(t *testing.T) {
	tests := []struct {
		name      string
		value     string
		wantDebug bool
		wantInfo  bool
		wantError bool
	}{
		{name: "default", value: "", wantInfo: true, wantError: true},
		{name: "debug", value: "DEBUG", wantDebug: true, wantInfo: true, wantError: true},
		{name: "info", value: "INFO", wantInfo: true, wantError: true},
		{name: "error", value: "ERROR", wantError: true},
		{name: "case insensitive", value: "debug", wantDebug: true, wantInfo: true, wantError: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("LOG_LEVEL", test.value)
			if err := InitFromEnv(); err != nil {
				t.Fatalf("InitFromEnv() error = %v", err)
			}

			logger := Get()
			for _, level := range []struct {
				level slog.Level
				want  bool
			}{
				{level: slog.LevelDebug, want: test.wantDebug},
				{level: slog.LevelInfo, want: test.wantInfo},
				{level: slog.LevelError, want: test.wantError},
			} {
				if got := logger.Enabled(context.Background(), level.level); got != level.want {
					t.Errorf("logger.Enabled(%s) = %t, want %t", level.level, got, level.want)
				}
			}
		})
	}
}

func TestInitFromEnvRejectsUnsupportedLevel(t *testing.T) {
	t.Setenv("LOG_LEVEL", "WARN")

	if err := InitFromEnv(); err == nil {
		t.Fatal("InitFromEnv() error = nil, want unsupported-level error")
	}
}

func TestNewLoggerWritesJSON(t *testing.T) {
	var output bytes.Buffer
	newLogger(&output, slog.LevelDebug).Info("query complete", "count", 3)

	var entry map[string]any
	if err := json.Unmarshal(output.Bytes(), &entry); err != nil {
		t.Fatalf("log output is not valid JSON: %v", err)
	}
	if entry["level"] != "INFO" || entry["msg"] != "query complete" || entry["count"] != float64(3) {
		t.Fatalf("log entry = %v, want INFO JSON entry with message and count", entry)
	}
}
