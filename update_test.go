package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestCheckForUpdate(t *testing.T) {
	// Mock Server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		release := GitHubRelease{
			TagName: "v0.3.0",
			HTMLURL: "http://example.com/release",
		}
		json.NewEncoder(w).Encode(release)
	}))
	defer server.Close()

	os.Setenv("OIL_UPDATE_TEST_URL", server.URL)
	defer os.Unsetenv("OIL_UPDATE_TEST_URL")

	msg, err := checkForUpdate("0.2.0")
	if err != nil {
		t.Fatalf("checkForUpdate failed: %v", err)
	}

	if msg == "" {
		t.Error("Expected update message, got empty")
	}
}

func TestCheckForUpdate_NoUpdate(t *testing.T) {
	// Mock Server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		release := GitHubRelease{
			TagName: "v0.2.0",
			HTMLURL: "http://example.com/release",
		}
		json.NewEncoder(w).Encode(release)
	}))
	defer server.Close()

	os.Setenv("OIL_UPDATE_TEST_URL", server.URL)
	defer os.Unsetenv("OIL_UPDATE_TEST_URL")

	msg, err := checkForUpdate("0.2.0")
	if err != nil {
		t.Fatalf("checkForUpdate failed: %v", err)
	}

	if msg != "" {
		t.Errorf("Expected no update message, got: %s", msg)
	}
}
