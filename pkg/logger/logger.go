package logger

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type LogEntry struct {
	Timestamp  time.Time `json:"timestamp"`
	Operation  string    `json:"operation"`
	Project    string    `json:"project,omitempty"`
	Archived   string    `json:"archived,omitempty"`
	Status     string    `json:"status"` // "success", "failure", "abort"
	DurationMS int64     `json:"duration_ms"`
	Message    string    `json:"message,omitempty"`
}

type Logger struct {
	logFilePath string
}

func New(logFilePath string) *Logger {
	return &Logger{logFilePath: logFilePath}
}

// Log append-only writes a LogEntry to the JSON lines log file
func (l *Logger) Log(entry LogEntry) error {
	if l.logFilePath == "" {
		return nil
	}

	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now()
	}

	dir := filepath.Dir(l.logFilePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	data, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("failed to marshal log entry: %w", err)
	}

	f, err := os.OpenFile(l.logFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("failed to open log file %s: %w", l.logFilePath, err)
	}
	defer f.Close()

	_, err = fmt.Fprintf(f, "%s\n", data)
	return err
}

// ReadLogs reads and parses all entries from the log file
func (l *Logger) ReadLogs(limit int) ([]LogEntry, error) {
	if _, err := os.Stat(l.logFilePath); os.IsNotExist(err) {
		return nil, nil
	}

	file, err := os.Open(l.logFilePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open log file: %w", err)
	}
	defer file.Close()

	var entries []LogEntry
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var entry LogEntry
		if err := json.Unmarshal(line, &entry); err == nil {
			entries = append(entries, entry)
		}
	}

	if limit > 0 && len(entries) > limit {
		entries = entries[len(entries)-limit:]
	}

	return entries, nil
}
