package logger_test

import (
	"path/filepath"
	"testing"
	"time"

	"workspace/pkg/logger"
)

func TestLoggerReadAndWrite(t *testing.T) {
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, ".workspace.log")

	l := logger.New(logPath)

	entry1 := logger.LogEntry{
		Timestamp:  time.Now(),
		Operation:  "switch",
		Project:    "app-1",
		Archived:   "app-0",
		Status:     "success",
		DurationMS: 150,
		Message:    "activated app-1",
	}

	if err := l.Log(entry1); err != nil {
		t.Fatalf("failed writing log entry: %v", err)
	}

	entries, err := l.ReadLogs(10)
	if err != nil {
		t.Fatalf("failed reading log entries: %v", err)
	}

	if len(entries) != 1 {
		t.Fatalf("expected 1 log entry, got %d", len(entries))
	}

	if entries[0].Project != "app-1" {
		t.Errorf("expected project app-1, got %s", entries[0].Project)
	}
}
