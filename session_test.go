package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSetSessionName_Empty verifies SetSessionName("") does not overwrite the current name.
func TestSetSessionName_Empty(t *testing.T) {
	currentSessionName = "myproject"
	SetSessionName("")
	if currentSessionName != "myproject" {
		t.Errorf("SetSessionName(\"\") changed session name to %q; should have kept 'myproject'", currentSessionName)
	}
	currentSessionName = "default" // restore
}

// TestDeleteSession_NotExist verifies DeleteSession returns an error for a non-existent session.
func TestDeleteSession_NotExist(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	os.MkdirAll(filepath.Join(os.Getenv("XDG_CACHE_HOME"), "oil"), 0755)

	err := DeleteSession("does-not-exist")
	if err == nil {
		t.Error("expected error when deleting non-existent session, got nil")
	}
}

// TestSaveAndLoad_CorruptFile verifies loadSession returns an error for corrupt JSON.
func TestSaveAndLoad_CorruptFile(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", tmpDir)
	SetSessionName("corrupt-test")

	// Create the session directory and write corrupt data
	dir := filepath.Join(tmpDir, "oil")
	os.MkdirAll(dir, 0755)
	path := filepath.Join(dir, "session_corrupt-test.json")
	os.WriteFile(path, []byte("this is not valid json {{{"), 0644)

	_, err := loadSession()
	if err == nil {
		t.Error("expected error when loading corrupt session file, got nil")
	}
	currentSessionName = "default" // restore
}

func TestSaveAndLoadSession(t *testing.T) {
	// Setup temporary XDG_CACHE_HOME
	tmpDir, err := os.MkdirTemp("", "oil-test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	os.Setenv("XDG_CACHE_HOME", tmpDir)
	defer os.Unsetenv("XDG_CACHE_HOME")

	// Reset global state
	SetSessionName("default")

	context := []int{1, 2, 3, 4, 5}

	if err := saveSession(context); err != nil {
		t.Fatalf("saveSession failed: %v", err)
	}

	loadedContext, err := loadSession()
	if err != nil {
		t.Fatalf("loadSession failed: %v", err)
	}

	if len(loadedContext) != len(context) {
		t.Fatalf("Expected context length %d, got %d", len(context), len(loadedContext))
	}
	for i, v := range context {
		if loadedContext[i] != v {
			t.Errorf("Expected context[%d] = %d, got %d", i, v, loadedContext[i])
		}
	}
}

func TestClearSession(t *testing.T) {
	// Setup temporary XDG_CACHE_HOME
	tmpDir, err := os.MkdirTemp("", "oil-test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	os.Setenv("XDG_CACHE_HOME", tmpDir)
	defer os.Unsetenv("XDG_CACHE_HOME")

	// Reset global state
	SetSessionName("default")

	context := []int{1, 2, 3}
	if err := saveSession(context); err != nil {
		t.Fatal(err)
	}

	if err := clearSession(); err != nil {
		t.Fatalf("clearSession failed: %v", err)
	}

	// Verify file is gone
	path := filepath.Join(tmpDir, "oil", "session_default.json")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("Session file still exists at %s", path)
	}

	// Loading cleared session should return empty
	loadedContext, err := loadSession()
	if err != nil {
		t.Fatalf("loadSession after clear failed: %v", err)
	}
	if len(loadedContext) != 0 {
		t.Errorf("Expected empty context after clear, got %v", loadedContext)
	}
}

func TestLoadSession_NoFile(t *testing.T) {
	// Setup temporary XDG_CACHE_HOME
	tmpDir, err := os.MkdirTemp("", "oil-test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	os.Setenv("XDG_CACHE_HOME", tmpDir)
	defer os.Unsetenv("XDG_CACHE_HOME")

	// Reset global state
	SetSessionName("default")

	// Ensure no file exists
	path := filepath.Join(tmpDir, "oil", "session_default.json")
	os.Remove(path)

	loadedContext, err := loadSession()
	if err != nil {
		t.Fatalf("loadSession with no file failed: %v", err)
	}
	if len(loadedContext) != 0 {
		t.Errorf("Expected empty context, got %v", loadedContext)
	}
}

func TestListSessions(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "oil-test-list")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	os.Setenv("XDG_CACHE_HOME", tmpDir)
	defer os.Unsetenv("XDG_CACHE_HOME")

	// Create dummy sessions
	sessions := []string{"alpha", "beta", "gamma"}
	for _, s := range sessions {
		SetSessionName(s)
		if err := saveSession([]int{1}); err != nil {
			t.Fatalf("Failed to save session %s: %v", s, err)
		}
	}

	list, err := ListSessions()
	if err != nil {
		t.Fatalf("ListSessions failed: %v", err)
	}

	if len(list) != len(sessions) {
		t.Errorf("Expected %d sessions, got %d", len(sessions), len(list))
	}

	// Verify all sessions are present
	for _, s := range sessions {
		found := false
		for _, item := range list {
			if item == s {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Session %s not found in list", s)
		}
	}
}

func TestDeleteSession(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "oil-test-delete")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	os.Setenv("XDG_CACHE_HOME", tmpDir)
	defer os.Unsetenv("XDG_CACHE_HOME")

	sessionName := "to-be-deleted"
	SetSessionName(sessionName)
	if err := saveSession([]int{1, 2, 3}); err != nil {
		t.Fatal(err)
	}

	// Verify it exists
	list, err := ListSessions()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range list {
		if s == sessionName {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Session was not created properly")
	}

	// Delete it
	if err := DeleteSession(sessionName); err != nil {
		t.Fatalf("DeleteSession failed: %v", err)
	}

	// Verify it is gone
	list, err = ListSessions()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		if s == sessionName {
			t.Errorf("Session %s still exists after deletion", sessionName)
		}
	}

	// Check files are gone
	path := filepath.Join(tmpDir, "oil", "session_"+sessionName+".json")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("File %s still exists", path)
	}
}
