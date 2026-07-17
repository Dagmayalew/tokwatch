package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// sessionState is small scratch data hooks need between invocations
// within the same Claude Code session (hooks are separate process
// invocations, so this can't just live in memory).
type sessionState struct {
	StartedAt time.Time       `json:"started_at"`
	Project   string          `json:"project"`
	ReadFiles map[string]bool `json:"read_files"`
}

func stateDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".tokwatch", "state")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func statePath(sessionID string) (string, error) {
	dir, err := stateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, sessionID+".json"), nil
}

func loadState(sessionID string) (*sessionState, error) {
	path, err := statePath(sessionID)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return &sessionState{ReadFiles: map[string]bool{}}, nil
	}
	if err != nil {
		return nil, err
	}
	var s sessionState
	if err := json.Unmarshal(data, &s); err != nil {
		return &sessionState{ReadFiles: map[string]bool{}}, nil
	}
	if s.ReadFiles == nil {
		s.ReadFiles = map[string]bool{}
	}
	return &s, nil
}

func saveState(sessionID string, s *sessionState) error {
	path, err := statePath(sessionID)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func removeState(sessionID string) {
	if path, err := statePath(sessionID); err == nil {
		os.Remove(path)
	}
}
