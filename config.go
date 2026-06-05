package main

import (
	"flag"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config holds the configuration for the oil application.
// It's populated from files, command-line flags, and environment variables.
type Config struct {
	Model         string            `yaml:"model"`  // The Ollama model to use.
	Cmd           bool              `yaml:"-"`      // --cmd flag: AI generates a shell command.
	Copy          bool              `yaml:"-"`      // --copy flag: Copy the output to the clipboard.
	Continue      bool              `yaml:"-"`      // --cont flag: Continue the previous session.
	Quiet         bool              `yaml:"-"`      // -q flag: Suppress spinners and formatting.
	NoTruncate    bool              `yaml:"-"`      // --no-truncate flag: Disable context truncation.
	Session       string            `yaml:"-"`      // --session flag: Name of the session to use.
	ListSessions  bool              `yaml:"-"`      // --list-sessions flag: List all available sessions.
	DeleteSession string            `yaml:"-"`      // --delete-session flag: Delete a specific session.
	OllamaHost    string            `yaml:"host"`   // The host for the Ollama API.
	Prompt        string            `yaml:"-"`      // The user's prompt.
	Files         []string          `yaml:"-"`      // -f/--file flags: Files to include as context.
	Context       []string          `yaml:"-"`      // --context flag: Recursive directory context.
	Images        []string          `yaml:"-"`      // -i/--image flags: Images to attach to the prompt.
	Theme         string            `yaml:"theme"`  // --theme flag: Markdown rendering theme.
	Git           bool              `yaml:"-"`      // --git flag: Add git diff and staged changes to context.
	JSON          bool              `yaml:"-"`      // --json flag: Force output to be in JSON format.
	Version       bool              `yaml:"-"`      // --version flag: Print version and exit.
	Update        bool              `yaml:"-"`      // --update flag: Check for updates.
	RagPath       string            `yaml:"-"`      // --rag flag: Path to directory for RAG.
	EmbedModel    string            `yaml:"embed_model"` // --embed-model flag: Embedding model to use.
	Macros        map[string]string `yaml:"macros"` // Custom prompt macros.
	System        string            `yaml:"system"` // --system flag: Override system prompt.
	Temperature   float64           `yaml:"temperature"` // --temp flag: Set temperature.
	NumCtx        int               `yaml:"num_ctx"`     // --num-ctx flag: Set context window size.
	KeepAlive     string            `yaml:"keep_alive"`  // --keep-alive flag: Set keep-alive duration.
}

// arrayFlags allows setting a flag multiple times to build a slice.
type arrayFlags []string

func (i *arrayFlags) String() string {
	return strings.Join(*i, ", ")
}

func (i *arrayFlags) Set(value string) error {
	*i = append(*i, value)
	return nil
}

// getConfigFilePath returns the path to the configuration file.
// It uses the XDG Base Directory Specification.
func getConfigFilePath() (string, error) {
	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		configHome = filepath.Join(home, ".config")
	}
	return filepath.Join(configHome, "oil", "config.yaml"), nil
}

// LoadConfig loads the configuration from file, flags, and environment variables.
// Priority: Flags > Environment > Config File
func LoadConfig() *Config {
	cfg := &Config{
		Temperature: -1.0, // Sentinel value
	}

	// 1. Load from config file
	configPath, err := getConfigFilePath()
	if err == nil {
		if file, err := os.ReadFile(configPath); err == nil {
			_ = yaml.Unmarshal(file, cfg)
		}
	}

	// 2. Define and Parse flags
	var (
		flagModel         string
		flagCmd           bool
		flagCopy          bool
		flagContinue      bool
		flagQuiet         bool
		flagNoTruncate    bool
		flagSession       string
		flagListSessions  bool
		flagDeleteSession string
		flagTheme         string
		flagGit           bool
		flagJSON          bool
		flagVersion       bool
		flagUpdate        bool
		flagRagPath       string
		flagEmbedModel    string
		flagFiles         arrayFlags
		flagContext       arrayFlags
		flagImages        arrayFlags
		flagSystem        string
		flagTemperature   float64
		flagNumCtx        int
		flagKeepAlive     string
	)

	flag.StringVar(&flagModel, "model", "", "Ollama model to use")
	flag.BoolVar(&flagCmd, "cmd", false, "Generate a shell command")
	flag.BoolVar(&flagCopy, "copy", false, "Copy the output to the clipboard")
	flag.BoolVar(&flagContinue, "cont", false, "Continue the previous session")
	flag.BoolVar(&flagQuiet, "q", false, "Quiet mode (suppress spinners, etc.)")
	flag.BoolVar(&flagNoTruncate, "no-truncate", false, "Disable context truncation (warn only)")
	flag.StringVar(&flagSession, "session", "", "Name of the session to use (defaults to 'default')")
	flag.BoolVar(&flagListSessions, "list-sessions", false, "List all available sessions")
	flag.StringVar(&flagDeleteSession, "delete-session", "", "Delete a specific session")
	flag.StringVar(&flagTheme, "theme", "", "Markdown rendering theme (e.g. dark, light, notty)")
	flag.BoolVar(&flagGit, "git", false, "Add git diff and staged changes to context")
	flag.BoolVar(&flagJSON, "json", false, "Force output to be in JSON format")
	flag.BoolVar(&flagVersion, "version", false, "Print version and exit")
	flag.BoolVar(&flagUpdate, "update", false, "Check for updates")
	flag.StringVar(&flagRagPath, "rag", "", "Path to directory for RAG context")
	flag.StringVar(&flagEmbedModel, "embed-model", "", "Embedding model to use (default: nomic-embed-text)")
	flag.Var(&flagFiles, "f", "Read file as context (can be repeated)")
	flag.Var(&flagFiles, "file", "Read file as context (can be repeated)")
	flag.Var(&flagContext, "context", "Recursive directory context (can be repeated)")
	flag.Var(&flagImages, "i", "Attach image to prompt (can be repeated)")
	flag.Var(&flagImages, "image", "Attach image to prompt (can be repeated)")
	flag.StringVar(&flagSystem, "system", "", "Override system prompt")
	flag.Float64Var(&flagTemperature, "temp", -1.0, "Set temperature")
	flag.IntVar(&flagNumCtx, "num-ctx", 0, "Set context window size")
	flag.StringVar(&flagKeepAlive, "keep-alive", "", "Set keep-alive duration (e.g. 5m, -1)")

	flag.Parse()

	// 3. Merge Flags
	if flagModel != "" {
		cfg.Model = flagModel
	}
	if flagCmd {
		cfg.Cmd = true
	}
	if flagCopy {
		cfg.Copy = true
	}
	if flagContinue {
		cfg.Continue = true
	}
	if flagQuiet {
		cfg.Quiet = true
	}
	if flagNoTruncate {
		cfg.NoTruncate = true
	}
	if flagSession != "" {
		cfg.Session = flagSession
	}
	if flagListSessions {
		cfg.ListSessions = true
	}
	if flagDeleteSession != "" {
		cfg.DeleteSession = flagDeleteSession
	}
	if flagTheme != "" {
		cfg.Theme = flagTheme
	}
	if flagGit {
		cfg.Git = true
	}
	if flagJSON {
		cfg.JSON = true
	}
	if flagVersion {
		cfg.Version = true
	}
	if flagUpdate {
		cfg.Update = true
	}
	if flagRagPath != "" {
		cfg.RagPath = flagRagPath
	}
	if flagEmbedModel != "" {
		cfg.EmbedModel = flagEmbedModel
	}
	if cfg.EmbedModel == "" {
		cfg.EmbedModel = "nomic-embed-text"
	}
	if len(flagFiles) > 0 {
		cfg.Files = flagFiles
	}
	if len(flagContext) > 0 {
		cfg.Context = flagContext
	}
	if len(flagImages) > 0 {
		cfg.Images = flagImages
	}
	if flagSystem != "" {
		cfg.System = flagSystem
	}
	if flagTemperature != -1.0 {
		cfg.Temperature = flagTemperature
	}
	if flagNumCtx != 0 {
		cfg.NumCtx = flagNumCtx
	}
	if flagKeepAlive != "" {
		cfg.KeepAlive = flagKeepAlive
	}

	// Handle the prompt (non-flag arguments) by joining them.
	args := flag.Args()
	if len(args) > 0 {
		cfg.Prompt = strings.Join(args, " ")
	}

	// 4. Load from environment variables
	if cfg.Model == "" {
		if envModel := os.Getenv("OIL_MODEL"); envModel != "" {
			cfg.Model = envModel
		}
	} else if flagModel == "" {
		if envModel := os.Getenv("OIL_MODEL"); envModel != "" {
			cfg.Model = envModel
		}
	}

	if envHost := os.Getenv("OLLAMA_HOST"); envHost != "" {
		cfg.OllamaHost = envHost
	} else if envHost := os.Getenv("OIL_OLLAMA_HOST"); envHost != "" {
		cfg.OllamaHost = envHost
	}

	return cfg
}

// expandMacros checks if the first word of the prompt corresponds to a macro key.
// If it does, it replaces that key with the macro value.
func expandMacros(prompt string, macros map[string]string) string {
	if len(macros) == 0 {
		return prompt
	}

	trimmed := strings.TrimSpace(prompt)
	if trimmed == "" {
		return prompt
	}

	// Get first word
	parts := strings.Fields(trimmed)
	key := parts[0]

	if val, ok := macros[key]; ok {
		// Find where the key starts in the original prompt to preserve leading whitespace if any
		idx := strings.Index(prompt, key)
		if idx != -1 {
			return prompt[:idx] + val + prompt[idx+len(key):]
		}
	}
	return prompt
}
