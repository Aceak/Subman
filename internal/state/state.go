package state

import (
	"encoding/json"
	"os"
	"time"
)

// DaemonState holds daemon runtime metadata.
type DaemonState struct {
	PID       int    `json:"pid"`
	StartedAt string `json:"started_at"`
	Version   string `json:"version"`
}

// Write writes daemon state to the given path.
func Write(path string, pid int, version string) error {
	s := DaemonState{
		PID:       pid,
		StartedAt: time.Now().Format(time.RFC3339),
		Version:   version,
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// Read reads daemon state from the given path.
func Read(path string) (*DaemonState, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s DaemonState
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	return &s, nil
}
