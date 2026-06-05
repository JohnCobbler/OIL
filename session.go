package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gofrs/flock"
)

// SessionData holds the conversation context for a session.
type SessionData struct {
	Context []int `json:"context"`
}

// Global variable to store the current session name.
// Defaults to "default" if not set.
var currentSessionName = "default"

// SetSessionName sets the name of the session to use.
func SetSessionName(name string) {
	if name != "" {
		currentSessionName = name
	}
}

// getSessionCacheDir returns the directory where sessions are stored.
func getSessionCacheDir() (string, error) {
	cacheHome := os.Getenv("XDG_CACHE_HOME")
	if cacheHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		cacheHome = filepath.Join(home, ".cache")
	}
	return filepath.Join(cacheHome, "oil"), nil
}

// getSessionFilePath returns the path to the session file.
func getSessionFilePath() (string, error) {
	dir, err := getSessionCacheDir()
	if err != nil {
		return "", err
	}

	// Use the session name in the filename.
	// e.g. session_default.json, session_project1.json
	filename := fmt.Sprintf("session_%s.json", currentSessionName)
	return filepath.Join(dir, filename), nil
}

// saveSession saves the given session context to the session file.
// It uses a file lock to prevent race conditions.
func saveSession(context []int) error {
	path, err := getSessionFilePath()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	// We use a separate lock file to avoid locking the data file itself while writing
	lockPath := path + ".lock"
	fileLock := flock.New(lockPath)
	if err := fileLock.Lock(); err != nil {
		return err
	}
	defer fileLock.Unlock()

	data := SessionData{Context: context}
	bytes, err := json.Marshal(data)
	if err != nil {
		return err
	}

	return os.WriteFile(path, bytes, 0644)
}

// loadSession loads the session context from the session file.
// It returns an empty context if the file doesn't exist.
func loadSession() ([]int, error) {
	path, err := getSessionFilePath()
	if err != nil {
		return nil, err
	}

	if _, err := os.Stat(path); os.IsNotExist(err) {
		return []int{}, nil // No session file, return empty context
	}

	lockPath := path + ".lock"
	fileLock := flock.New(lockPath)
	if err := fileLock.Lock(); err != nil {
		return nil, err
	}
	defer fileLock.Unlock()

	bytes, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var data SessionData
	if err := json.Unmarshal(bytes, &data); err != nil {
		return nil, err
	}

	return data.Context, nil
}

// clearSession removes the session file.
func clearSession() error {
	path, err := getSessionFilePath()
	if err != nil {
		return err
	}

	// If the file doesn't exist, there's nothing to do.
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}

	return os.Remove(path)
}

// ListSessions returns a list of all available session names.
func ListSessions() ([]string, error) {
	dir, err := getSessionCacheDir()
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}

	var sessions []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		// Check for session_ prefix and .json suffix
		if strings.HasPrefix(name, "session_") && strings.HasSuffix(name, ".json") {
			// Extract session name: remove "session_" and ".json"
			sessionName := strings.TrimSuffix(strings.TrimPrefix(name, "session_"), ".json")
			sessions = append(sessions, sessionName)
		}
	}
	return sessions, nil
}

// DeleteSession deletes the specified session and its lock file.
func DeleteSession(name string) error {
	dir, err := getSessionCacheDir()
	if err != nil {
		return err
	}

	filename := fmt.Sprintf("session_%s.json", name)
	path := filepath.Join(dir, filename)

	// Remove the session file
	if err := os.Remove(path); err != nil {
		return err
	}

	// Also remove the lock file if it exists
	lockPath := path + ".lock"
	_ = os.Remove(lockPath)

	return nil
}
