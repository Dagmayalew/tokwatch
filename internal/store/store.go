// Package store persists session and tool-call records to append-only
// JSONL files under ~/.tokwatch/data/. This is deliberately not SQLite:
// no cgo, no external module, works the same on every platform go build
// targets. For the data volumes a single dev's sessions produce
// (thousands, not millions, of rows), linear JSONL scans are plenty
// fast; revisit only if that stops being true.
package store

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type SessionRecord struct {
	SessionID    string    `json:"session_id"`
	Project      string    `json:"project"`
	Model        string    `json:"model"`
	StartedAt    time.Time `json:"started_at"`
	EndedAt      time.Time `json:"ended_at"`
	InputTokens  int64     `json:"input_tokens"`
	OutputTokens int64     `json:"output_tokens"`
	CacheRead    int64     `json:"cache_read_tokens"`
	CacheWrite   int64     `json:"cache_write_tokens"`
	CostUSD      float64   `json:"cost_usd"`
}

type ToolCallRecord struct {
	SessionID   string    `json:"session_id"`
	ToolName    string    `json:"tool_name"`
	InputChars  int       `json:"input_chars"`
	ResultChars int       `json:"result_chars"`
	Timestamp   time.Time `json:"timestamp"`
	Wasteful    *bool     `json:"wasteful,omitempty"` // set by heuristic labeler
	Source      string    `json:"source,omitempty"`   // "heuristic" | "user_feedback"
}

func Dir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".tokwatch", "data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func appendJSONL(filename string, v interface{}) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, filename), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	return enc.Encode(v)
}

func AppendSession(r SessionRecord) error {
	return appendJSONL("sessions.jsonl", r)
}

func AppendToolCall(r ToolCallRecord) error {
	return appendJSONL("tool_calls.jsonl", r)
}

func loadJSONL[T any](filename string) ([]T, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	f, err := os.Open(filepath.Join(dir, filename))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var out []T
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var v T
		if err := json.Unmarshal(line, &v); err != nil {
			continue
		}
		out = append(out, v)
	}
	return out, scanner.Err()
}

type DenialRecord struct {
	SessionID string    `json:"session_id"`
	FilePath  string    `json:"file_path"`
	Reason    string    `json:"reason"` // "duplicate_read" | "oversized"
	Timestamp time.Time `json:"timestamp"`
}

func AppendDenial(r DenialRecord) error {
	return appendJSONL("denials.jsonl", r)
}

func LoadDenials() ([]DenialRecord, error) {
	return loadJSONL[DenialRecord]("denials.jsonl")
}

func LoadSessions() ([]SessionRecord, error) {
	return loadJSONL[SessionRecord]("sessions.jsonl")
}

func LoadToolCalls() ([]ToolCallRecord, error) {
	return loadJSONL[ToolCallRecord]("tool_calls.jsonl")
}
