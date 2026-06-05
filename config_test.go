package main

import (
	"flag"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfig_Default(t *testing.T) {
	// Reset flags
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	os.Args = []string{"cmd"}

	cfg := LoadConfig()

	if cfg.Model != "" {
		t.Errorf("Expected empty Model, got %s", cfg.Model)
	}
	if cfg.Cmd {
		t.Errorf("Expected Cmd false, got true")
	}
}

func TestLoadConfig_Flags(t *testing.T) {
	// Reset flags
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	os.Args = []string{"cmd", "-model", "llama3", "-cmd", "-q"}

	cfg := LoadConfig()

	if cfg.Model != "llama3" {
		t.Errorf("Expected Model 'llama3', got %s", cfg.Model)
	}
	if !cfg.Cmd {
		t.Errorf("Expected Cmd true, got false")
	}
	if !cfg.Quiet {
		t.Errorf("Expected Quiet true, got false")
	}
}

func TestLoadConfig_EnvVars(t *testing.T) {
	// Reset flags
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	os.Args = []string{"cmd"}

	os.Setenv("OIL_MODEL", "mistral")
	os.Setenv("OLLAMA_HOST", "http://test:11434")
	defer os.Unsetenv("OIL_MODEL")
	defer os.Unsetenv("OLLAMA_HOST")

	cfg := LoadConfig()

	if cfg.Model != "mistral" {
		t.Errorf("Expected Model 'mistral', got %s", cfg.Model)
	}
	if cfg.OllamaHost != "http://test:11434" {
		t.Errorf("Expected OllamaHost 'http://test:11434', got %s", cfg.OllamaHost)
	}
}

func TestLoadConfig_Precedence(t *testing.T) {
	// Reset flags
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	os.Args = []string{"cmd", "-model", "llama3"}

	os.Setenv("OIL_MODEL", "mistral")
	defer os.Unsetenv("OIL_MODEL")

	cfg := LoadConfig()

	if cfg.Model != "llama3" {
		t.Errorf("Expected Model 'llama3' (flag), got %s", cfg.Model)
	}
}

func TestLoadConfig_Args(t *testing.T) {
	// Reset flags
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	os.Args = []string{"cmd", "hello", "world"}

	cfg := LoadConfig()

	if cfg.Prompt != "hello world" {
		t.Errorf("Expected Prompt 'hello world', got '%s'", cfg.Prompt)
	}
}

func TestExpandMacros(t *testing.T) {
	macros := map[string]string{
		"@debug": "Fix the following code:",
		"todo":   "Create a todo list for:",
	}

	tests := []struct {
		name     string
		prompt   string
		expected string
	}{
		{"Empty prompt", "", ""},
		{"No macro match", "hello world", "hello world"},
		{"Exact macro match", "@debug", "Fix the following code:"},
		{"Macro with args", "@debug main.go", "Fix the following code: main.go"},
		{"Macro with leading spaces", "  @debug", "  Fix the following code:"},
		{"Macro with args and spaces", "  @debug  file.go", "  Fix the following code:  file.go"},
		{"Another macro", "todo project", "Create a todo list for: project"},
		{"Partial match (prefix) - should not expand", "@debugmode", "@debugmode"},
		{"Partial match (suffix) - should not expand", "x@debug", "x@debug"},
		{"Macro in middle - should not expand", "please @debug", "please @debug"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := expandMacros(tt.prompt, macros)
			if result != tt.expected {
				t.Errorf("expandMacros(%q) = %q, want %q", tt.prompt, result, tt.expected)
			}
		})
	}
}

// TestLoadConfig_ConfigFileHostUsed verifies that host: in the YAML config sets cfg.OllamaHost,
// and that passing it to NewOllamaClient (when OLLAMA_HOST env is absent) uses it.
// Regression: BUG #2 — NewOllamaClient() previously ignored cfg.OllamaHost entirely.
func TestLoadConfig_ConfigFileHostUsed(t *testing.T) {
	os.Unsetenv("OLLAMA_HOST")

	configDir := t.TempDir()
	oilDir := filepath.Join(configDir, "oil")
	os.MkdirAll(oilDir, 0755)
	configFile := filepath.Join(oilDir, "config.yaml")
	os.WriteFile(configFile, []byte("host: http://configfile-host:9999\n"), 0644)

	t.Setenv("XDG_CONFIG_HOME", configDir)
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	os.Args = []string{"cmd"}

	cfg := LoadConfig()

	if cfg.OllamaHost != "http://configfile-host:9999" {
		t.Errorf("expected OllamaHost 'http://configfile-host:9999', got '%s'", cfg.OllamaHost)
	}

	// Passing to NewOllamaClient must use the config file host (no env var set)
	client, err := NewOllamaClient(cfg.OllamaHost)
	if err != nil {
		t.Fatalf("NewOllamaClient failed: %v", err)
	}
	if client.BaseURL != "http://configfile-host:9999" {
		t.Errorf("expected client BaseURL 'http://configfile-host:9999', got '%s'", client.BaseURL)
	}
}

// TestLoadConfig_EnvVarOverridesConfigHost verifies OLLAMA_HOST env beats config file host:.
func TestLoadConfig_EnvVarOverridesConfigHost(t *testing.T) {
	t.Setenv("OLLAMA_HOST", "http://envvar-host:1111")

	configDir := t.TempDir()
	oilDir := filepath.Join(configDir, "oil")
	os.MkdirAll(oilDir, 0755)
	configFile := filepath.Join(oilDir, "config.yaml")
	os.WriteFile(configFile, []byte("host: http://configfile-host:9999\n"), 0644)

	t.Setenv("XDG_CONFIG_HOME", configDir)
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	os.Args = []string{"cmd"}

	cfg := LoadConfig()

	// Env var wins for the client
	client, err := NewOllamaClient(cfg.OllamaHost)
	if err != nil {
		t.Fatalf("NewOllamaClient failed: %v", err)
	}
	if client.BaseURL != "http://envvar-host:1111" {
		t.Errorf("expected env var host 'http://envvar-host:1111', got '%s'", client.BaseURL)
	}
}
