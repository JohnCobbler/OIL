package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-isatty"
)

func main() {
	cfg := LoadConfig()

	if cfg.Version {
		fmt.Printf("oil version %s\n", Version)
		os.Exit(0)
	}

	if cfg.Update {
		doUpdateCheck()
		os.Exit(0)
	}

	// Expand macros in the prompt argument (from args)
	cfg.Prompt = expandMacros(cfg.Prompt, cfg.Macros)

	// Handle Session Management Flags
	if cfg.ListSessions {
		sessions, err := ListSessions()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error listing sessions: %v\n", err)
			os.Exit(1)
		}
		for _, s := range sessions {
			fmt.Println(s)
		}
		os.Exit(0)
	}

	if cfg.DeleteSession != "" {
		err := DeleteSession(cfg.DeleteSession)
		if err != nil {
			if os.IsNotExist(err) {
				fmt.Fprintf(os.Stderr, "Session '%s' not found.\n", cfg.DeleteSession)
			} else {
				fmt.Fprintf(os.Stderr, "Error deleting session '%s': %v\n", cfg.DeleteSession, err)
			}
			os.Exit(1)
		}
		fmt.Printf("Session '%s' deleted.\n", cfg.DeleteSession)
		os.Exit(0)
	}

	// Set session name from config
	SetSessionName(cfg.Session)

	// --- Detect Input Mode ---
	var stdinContent string
	if !isatty.IsTerminal(os.Stdin.Fd()) {
		reader := bufio.NewReader(os.Stdin)
		var output []rune
		for {
			input, _, err := reader.ReadRune()
			if err != nil && err == io.EOF {
				break
			}
			output = append(output, input)
		}
		stdinContent = string(output)
	}

	isInteractive := stdinContent == "" && cfg.Prompt == ""

	// --- Read Files ---
	filesContent, err := readFiles(cfg.Files)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading files: %v\n", err)
		os.Exit(1)
	}

	// --- Directory Context ---
	dirContext, err := getDirectoryContext(cfg.Context)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading directory context: %v\n", err)
		os.Exit(1)
	}
	if dirContext != "" {
		filesContent += dirContext
	}

	// --- Load Images ---
	images, err := loadImages(cfg.Images)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading images: %v\n", err)
		os.Exit(1)
	}

	// --- Git Context ---
	if cfg.Git {
		gitContext, err := getGitContext()
		if err != nil {
			// "no git changes found" is normal; only log other errors
			if err.Error() != "no git changes found" {
				fmt.Fprintf(os.Stderr, "Warning: failed to get git context: %v\n", err)
			}
		} else {
			if filesContent != "" {
				filesContent += "\n\n"
			}
			filesContent += gitContext
		}
	}

	// --- Setup Dependencies ---
	client, err := NewOllamaClient(cfg.OllamaHost)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	// --- RAG Context ---
	if cfg.RagPath != "" {
		if !cfg.Quiet {
			fmt.Fprintf(os.Stderr, "Indexing %s for RAG (model: %s)...\n", cfg.RagPath, cfg.EmbedModel)
		}
		vs := NewVectorStore()
		if err := vs.IndexDirectory(cfg.RagPath, client, cfg.EmbedModel); err != nil {
			fmt.Fprintf(os.Stderr, "Error indexing directory: %v\n", err)
		} else if cfg.Prompt != "" {
			if !cfg.Quiet {
				fmt.Fprintf(os.Stderr, "Searching for relevant context...\n")
			}
			emb, err := client.GenerateEmbeddings(cfg.EmbedModel, cfg.Prompt)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error generating embedding for prompt: %v\n", err)
			} else {
				docs := vs.Search(emb, 5) // Top 5 chunks
				if len(docs) > 0 {
					var sb strings.Builder
					sb.WriteString("\n\n--- RAG Context ---\n")
					for _, doc := range docs {
						sb.WriteString(fmt.Sprintf("\n[From %s]\n%s\n", doc.FilePath, doc.Content))
					}
					if filesContent != "" {
						filesContent += "\n\n"
					}
					filesContent += sb.String()
				}
			}
		}
	}

	// --- Context Limit Check ---
	// Check total content size (stdin + files) against model's context limit
	totalContent := stdinContent + filesContent
	if totalContent != "" {
		limit, err := client.GetContextLimit(cfg.Model)
		if err != nil {
			// GetContextLimit returns 4096 on error, so we continue with that default
		}

		estimatedTokens := len(totalContent) / 4
		safeLimit := int(float64(limit) * 0.9)

		if estimatedTokens > safeLimit {
			if cfg.Quiet {
				// Quiet mode: default to truncate unless --no-truncate
				if !cfg.NoTruncate {
					truncateChars := safeLimit * 4
					if truncateChars < len(totalContent) {
						// Truncate stdin first, then files if needed
						if len(stdinContent) > truncateChars {
							stdinContent = stdinContent[:truncateChars]
							filesContent = ""
						} else {
							remaining := truncateChars - len(stdinContent)
							if len(filesContent) > remaining {
								filesContent = filesContent[:remaining]
							}
						}
						fmt.Fprintf(os.Stderr, "Warning: Input truncated to ~%d tokens (%d chars) to fit context.\n", safeLimit, truncateChars)
					}
				} else {
					fmt.Fprintf(os.Stderr, "Warning: Input is too long (%d tokens). Model '%s' supports ~%d. Continuing (no-truncate).\n", estimatedTokens, cfg.Model, limit)
				}
			} else {
				// Interactive mode: Just warn
				fmt.Fprintf(os.Stderr, "Warning: Input is too long (%d tokens). Model '%s' supports ~%d.\n", estimatedTokens, cfg.Model, limit)
			}
		}
	}

	// --- Quiet Mode & Pipe Safety ---
	if cfg.Quiet || !isatty.IsTerminal(os.Stdout.Fd()) {
		runQuietMode(cfg, stdinContent, filesContent, images)
		os.Exit(0)
	}

	// If interactive and no model set, we pass "" to let TUI handle selection.
	// But selectModel has fallbacks. We want to avoid fallback if we want TUI selection.
	var modelName string
	if isInteractive && cfg.Model == "" {
		// Do not call selectModel, let it be empty so TUI knows to show list.
		modelName = ""
	} else {
		modelName, err = client.selectModel(cfg.Model)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	}

	sessionCtx, err := manageSession(cfg.Continue)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	// In direct/pipe mode, build the prompt now.
	if !isInteractive {
		cfg.Prompt = buildPrompt(cfg.Prompt, stdinContent, filesContent)
	}

	// --- Run TUI ---
	var pendingContext string
	if isInteractive {
		pendingContext = filesContent
	}
	// Images are only attached to the first prompt (or when specified via CLI)
	// We pass them as pendingImages to the TUI model.
	pendingImages := images
	var lastResponse string

	for {
		model := newTUIModel(cfg, client, modelName, sessionCtx, isInteractive, pendingContext, lastResponse, pendingImages)
		// Clear pending context/images after first use so it doesn't get re-injected on loop
		pendingContext = ""
		pendingImages = nil

		p := tea.NewProgram(&model)
		model.setProgram(p) // Give the model a reference to the program

		finalModel, err := p.Run()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error running TUI: %v\n", err)
			os.Exit(1)
		}

		m, ok := finalModel.(*tuiModel)
		if !ok {
			break
		}

		// --- Handle Post-TUI Actions ---
		if cfg.Cmd {
			handleCmd(m.response)
		}

		// Update state for next iteration
		sessionCtx = m.sessionCtx
		modelName = m.model
		lastResponse = m.response

		// Break if user aborted, or if we are not in interactive REPL mode
		if m.abort || !isInteractive {
			break
		}
	}
}

// runQuietMode handles the logic for non-interactive, raw output.
func runQuietMode(cfg *Config, stdinContent, filesContent string, images []string) {
	client, _ := NewOllamaClient(cfg.OllamaHost)
	model, _ := client.selectModel(cfg.Model)
	prompt := buildPrompt(cfg.Prompt, stdinContent, filesContent)
	sessionCtx, _ := manageSession(cfg.Continue)

	format := ""
	if cfg.JSON {
		format = "json"
	}

	opts := GenerateOptions{
		Model:     model,
		Prompt:    prompt,
		Context:   sessionCtx,
		Format:    format,
		Images:    images,
		System:    cfg.System,
		KeepAlive: cfg.KeepAlive,
		Options:   make(map[string]interface{}),
	}

	if cfg.Temperature != -1.0 {
		opts.Options["temperature"] = cfg.Temperature
	}
	if cfg.NumCtx != 0 {
		opts.Options["num_ctx"] = cfg.NumCtx
	}

	err := client.streamRawResponse(opts, os.Stdout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	}
}

// manageSession loads or clears the session based on the --cont flag.
func manageSession(shouldContinue bool) ([]int, error) {
	if shouldContinue {
		return loadSession()
	}
	return []int{}, clearSession()
}

func readFiles(filepaths []string) (string, error) {
	var sb strings.Builder
	for _, fp := range filepaths {
		content, err := os.ReadFile(fp)
		if err != nil {
			return "", fmt.Errorf("failed to read file %s: %w", fp, err)
		}
		sb.WriteString(fmt.Sprintf("\n\n--- %s ---\n", fp))
		sb.Write(content)
	}
	return sb.String(), nil
}

func getGitContext() (string, error) {
	// Check if git is available and if inside a repo
	_, err := exec.LookPath("git")
	if err != nil {
		return "", fmt.Errorf("git executable not found")
	}

	// diff of working directory
	cmdDiff := exec.Command("git", "diff")
	outDiff, err := cmdDiff.Output()
	if err != nil {
		// git diff returns 0 on success, >0 on error (or if diffs found? no, 1 implies diffs in some tools but git diff returns 0 usually. Wait, git diff exits with 0 even if there are diffs, 1 on error)
		// Actually git diff returns 1 if --exit-code is used and there are diffs. Without it, it returns 0.
		// If it returns error, it might be because not in a repo.
		return "", fmt.Errorf("git diff failed (maybe not a git repo?)")
	}

	// diff of staged changes
	cmdDiffStaged := exec.Command("git", "diff", "--staged")
	outDiffStaged, err := cmdDiffStaged.Output()
	if err != nil {
		return "", fmt.Errorf("git diff --staged failed")
	}

	var sb strings.Builder
	if len(outDiff) > 0 {
		sb.WriteString("\n\n--- git diff ---\n")
		sb.Write(outDiff)
	}
	if len(outDiffStaged) > 0 {
		sb.WriteString("\n\n--- git diff --staged ---\n")
		sb.Write(outDiffStaged)
	}

	if sb.Len() == 0 {
		return "", fmt.Errorf("no git changes found")
	}

	return sb.String(), nil
}
