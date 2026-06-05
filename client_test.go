package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestBuildPrompt(t *testing.T) {
	tests := []struct {
		prompt string
		stdin  string
		files  string
		want   string
	}{
		{"", "", "", ""},
		{"Hello", "", "", "Hello"},
		{"", "Context", "", "Context"},
		{"Summarize", "Content", "", "Content\n\nSummarize"},
		{"Summarize", "", "Files", "Files\n\nSummarize"},
		{"Summarize", "Content", "Files", "Files\n\nContent\n\nSummarize"},
	}

	for _, tt := range tests {
		got := buildPrompt(tt.prompt, tt.stdin, tt.files)
		if got != tt.want {
			t.Errorf("buildPrompt(%q, %q, %q) = %q, want %q", tt.prompt, tt.stdin, tt.files, got, tt.want)
		}
	}
}

func TestNewOllamaClient(t *testing.T) {
	os.Setenv("OLLAMA_HOST", "http://custom:1234")
	defer os.Unsetenv("OLLAMA_HOST")

	client, err := NewOllamaClient()
	if err != nil {
		t.Fatalf("NewOllamaClient failed: %v", err)
	}

	if client.BaseURL != "http://custom:1234" {
		t.Errorf("Expected BaseURL 'http://custom:1234', got %s", client.BaseURL)
	}
}

func TestNewOllamaClient_Default(t *testing.T) {
	os.Unsetenv("OLLAMA_HOST")

	client, err := NewOllamaClient()
	if err != nil {
		t.Fatalf("NewOllamaClient failed: %v", err)
	}

	if client.BaseURL != "http://localhost:11434" {
		t.Errorf("Expected BaseURL 'http://localhost:11434', got %s", client.BaseURL)
	}
}

// TestNewOllamaClient_WithExplicitHost verifies variadic host arg is used when env var is absent.
// Regression: BUG #2 — config file host: field was previously dead code.
func TestNewOllamaClient_WithExplicitHost(t *testing.T) {
	os.Unsetenv("OLLAMA_HOST")
	client, err := NewOllamaClient("http://confighost:9999")
	if err != nil {
		t.Fatalf("NewOllamaClient failed: %v", err)
	}
	if client.BaseURL != "http://confighost:9999" {
		t.Errorf("expected BaseURL 'http://confighost:9999', got %s", client.BaseURL)
	}
}

// TestNewOllamaClient_EnvVarBeatsConfigHost verifies OLLAMA_HOST env var wins over config host arg.
func TestNewOllamaClient_EnvVarBeatsConfigHost(t *testing.T) {
	t.Setenv("OLLAMA_HOST", "http://envhost:1111")
	client, err := NewOllamaClient("http://confighost:9999")
	if err != nil {
		t.Fatalf("NewOllamaClient failed: %v", err)
	}
	if client.BaseURL != "http://envhost:1111" {
		t.Errorf("expected env var host 'http://envhost:1111', got %s", client.BaseURL)
	}
}

// TestShow_UsesConfiguredHTTPClient verifies Show() routes through c.HTTPClient, not http.DefaultClient.
// Regression: BUG #1 — Show() previously used http.DefaultClient.Do(), ignoring configured transport.
func TestShow_UsesConfiguredHTTPClient(t *testing.T) {
	var called bool
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.URL.Path != "/api/show" {
			t.Errorf("expected /api/show, got %s", r.URL.Path)
		}
		resp := ShowResponse{
			ModelInfo: map[string]interface{}{"llama.context_length": float64(4096)},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer ts.Close()

	client := &OllamaClient{
		BaseURL:    ts.URL,
		HTTPClient: ts.Client(),
		host:       ts.URL,
	}

	_, err := client.Show("testmodel")
	if err != nil {
		t.Fatalf("Show() failed: %v", err)
	}
	if !called {
		t.Error("mock server was not called — Show() is not using c.HTTPClient")
	}
}

// TestGetContextLimit_UnknownArchKey verifies the suffix-scan fallback finds non-hardcoded keys.
// Regression: BUG #5 — GetContextLimit only checked 4 hardcoded keys; most real models were missed.
func TestGetContextLimit_UnknownArchKey(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := ShowResponse{
			ModelInfo: map[string]interface{}{
				"myarch.context_length": float64(8192),
			},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer ts.Close()

	client := &OllamaClient{
		BaseURL:    ts.URL,
		HTTPClient: ts.Client(),
		host:       ts.URL,
	}

	limit, err := client.GetContextLimit("mymodel")
	if err != nil {
		t.Fatalf("GetContextLimit failed: %v", err)
	}
	if limit != 8192 {
		t.Errorf("expected 8192 from suffix scan, got %d (suffix scan not working)", limit)
	}
}

// TestGetContextLimit_FallsBackTo4096 verifies the safe default when no context_length key exists.
func TestGetContextLimit_FallsBackTo4096(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := ShowResponse{
			ModelInfo: map[string]interface{}{
				"general.architecture": "llama",
			},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer ts.Close()

	client := &OllamaClient{
		BaseURL:    ts.URL,
		HTTPClient: ts.Client(),
		host:       ts.URL,
	}

	limit, err := client.GetContextLimit("mymodel")
	if err != nil {
		t.Fatalf("GetContextLimit failed: %v", err)
	}
	if limit != 4096 {
		t.Errorf("expected default 4096, got %d", limit)
	}
}

// TestGetContextLimit_EmptyModelName verifies GetContextLimit("") doesn't panic and returns 4096.
// Regression: BUG #4 — context limit check was skipped when cfg.Model == "".
func TestGetContextLimit_EmptyModelName(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer ts.Close()

	client := &OllamaClient{
		BaseURL:    ts.URL,
		HTTPClient: ts.Client(),
		host:       ts.URL,
	}

	limit, _ := client.GetContextLimit("")
	if limit != 4096 {
		t.Errorf("expected safe default 4096 for empty model, got %d", limit)
	}
}

// TestStreamRawResponse_OptionsPassthrough verifies temperature, num_ctx, system, keep_alive
// are all included in the request body sent to Ollama.
func TestStreamRawResponse_OptionsPassthrough(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req GenerateRequest
		json.Unmarshal(body, &req)

		if req.System != "test-system" {
			t.Errorf("system: expected 'test-system', got '%s'", req.System)
		}
		if req.KeepAlive != "5m" {
			t.Errorf("keep_alive: expected '5m', got '%s'", req.KeepAlive)
		}
		temp, _ := req.Options["temperature"].(float64)
		if temp != 0.7 {
			t.Errorf("temperature: expected 0.7, got %v", req.Options["temperature"])
		}
		numCtx, _ := req.Options["num_ctx"].(float64)
		if numCtx != 2048 {
			t.Errorf("num_ctx: expected 2048, got %v", req.Options["num_ctx"])
		}

		w.Header().Set("Content-Type", "application/x-ndjson")
		json.NewEncoder(w).Encode(GenerateResponse{Response: "ok", Done: true})
	}))
	defer ts.Close()

	t.Setenv("OLLAMA_HOST", ts.URL)
	client, _ := NewOllamaClient()

	opts := GenerateOptions{
		Model:     "model",
		Prompt:    "hello",
		System:    "test-system",
		KeepAlive: "5m",
		Options: map[string]interface{}{
			"temperature": 0.7,
			"num_ctx":     2048,
		},
	}
	if err := client.streamRawResponse(opts, io.Discard); err != nil {
		t.Fatalf("streamRawResponse failed: %v", err)
	}
}

// TestStreamRawResponse_NonOKStatus verifies that a 404 response with a JSON error body
// is surfaced as a non-nil error (not silently swallowed).
func TestStreamRawResponse_NonOKStatus(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"model not found"}`))
	}))
	defer ts.Close()

	t.Setenv("OLLAMA_HOST", ts.URL)
	client, _ := NewOllamaClient()

	err := client.streamRawResponse(GenerateOptions{Model: "no-model", Prompt: "hi"}, io.Discard)
	if err == nil {
		t.Fatal("expected non-nil error for 404 response, got nil")
	}
	if !strings.Contains(err.Error(), "404") && !strings.Contains(err.Error(), "server error") {
		t.Errorf("expected error to mention 404 or server error, got: %v", err)
	}
}

func TestGenerateRequestMarshaling(t *testing.T) {
	req := GenerateRequest{
		Model:     "llama3",
		Prompt:    "Hello",
		System:    "You are a test",
		KeepAlive: "5m",
		Options: map[string]interface{}{
			"temperature": 0.5,
			"num_ctx":     2048,
		},
	}

	data, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("Failed to marshal GenerateRequest: %v", err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatalf("Failed to unmarshal JSON: %v", err)
	}

	if result["system"] != "You are a test" {
		t.Errorf("Expected system 'You are a test', got %v", result["system"])
	}
	if result["keep_alive"] != "5m" {
		t.Errorf("Expected keep_alive '5m', got %v", result["keep_alive"])
	}
	options, ok := result["options"].(map[string]interface{})
	if !ok {
		t.Fatalf("Expected options to be map, got %T", result["options"])
	}
	if options["temperature"] != 0.5 {
		t.Errorf("Expected temperature 0.5, got %v", options["temperature"])
	}
	if options["num_ctx"] != 2048.0 { // JSON numbers are floats
		t.Errorf("Expected num_ctx 2048, got %v", options["num_ctx"])
	}
}
