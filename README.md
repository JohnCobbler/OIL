# oil - Ollama Inline Layer

[![CI](https://github.com/JohnCobbler/OIL/actions/workflows/ci.yml/badge.svg)](https://github.com/JohnCobbler/OIL/actions/workflows/ci.yml)
[![License: Elastic-2.0](https://img.shields.io/badge/License-Elastic--2.0-blue.svg)](LICENSE)

`oil` is a lightweight, TUI-based client for the Ollama AI daemon. It's designed to be a "power tool" for your terminal, allowing you to interact with local AI models without leaving your command line. It's written in Go, which means it's a single, statically-linked binary that's easy to install and run.

**The Golden Rule:** *Never clear the screen.* `oil` is designed to work within the flow of your terminal history.

## Features

### 1. Smart Input Modes

`oil` automatically detects how it's being invoked:

*   **Pipe Mode:** Pipe content into `oil` to use it as context.
    ```bash
    cat error.log | oil "Fix this"
    ```
*   **Direct Query:** Pass a prompt directly as an argument.
    ```bash
    oil "How do I untar a file?"
    ```
    *Note: `oil` validates models optimistically. If you specify a model that doesn't exist, it will fail fast with a helpful error message.*

*   **Interactive Mode:** Run `oil` with no arguments to start a persistent, multi-turn chat session. If no model is configured (or the configured model is missing), `oil` will automatically open the model selection menu so you can pick an available model.
    ```bash
    oil
    ```

### 2. Actionable Outputs

`oil` can do more than just talk:

*   **Shell Mate (`--cmd`):** Generate shell commands, edit them in place, and execute, copy, or abort them.
    ```bash
    oil --cmd "undo last git commit"
    ```
*   **Clipboard Integration (`--copy`):** Automatically copy the AI's response (or just the code block) to your clipboard.
    ```bash
    oil --copy "write a python script to list files"
    ```
*   **Structured Output (`--json`):** Force the output to be in JSON format.
    ```bash
    oil --json "list 5 users"
    # AI: [{"name": "Alice"}, {"name": "Bob"}, ...]
    ```

### 3. Context & Session Management

*   **Continue Conversation (`--cont`):** Use the `--cont` flag to continue the conversation from your last interaction (default session).
    ```bash
    oil "list 3 fruits"
    # AI: Apple, Banana, Orange
    oil --cont "make them json"
    # AI: ["Apple", "Banana", "Orange"]
    ```
*   **Named Sessions (`--session`):** maintain multiple separate conversation histories.
    ```bash
    oil --session projectA "How do I build this?"
    oil --session projectB "What is the capital of France?"
    oil --session projectA --cont "Add a test for it" # Continues projectA context
    ```
*   **File Context (`-f` / `--file`):** Load file contents directly into the context.
    ```bash
    oil -f main.go -f utils.go "Refactor this code"
    ```
*   **Git Context (`--git`):** Automatically include `git diff` and `git diff --staged` output as context.
    ```bash
    oil --git "Write a commit message for these changes"
    ```
*   **Directory Context (`--context`):** Recursively load all text files from a directory as context (ignores hidden files/dirs and binaries; limited to 50 files/100KB).
    ```bash
    oil --context ./src "Explain this codebase"
    ```
*   **Local Context RAG (`--rag`):** Index and search a directory for relevant context using embeddings.
    ```bash
    oil --rag ./src "Explain the auth flow"
    ```
    *Note: Uses `nomic-embed-text` by default. Change via `--embed-model`.*
*   **Vision Support (`-i` / `--image`):** Attach images to the prompt (for multimodal models like LLaVA).
    ```bash
    oil --model llava -i screenshot.png "Describe this image"
    ```
*   **Manage Sessions:**
    *   **List Sessions:** `oil --list-sessions` - List all active sessions.
    *   **Delete Session:** `oil --delete-session <name>` - Delete a specific session.

### 4. Advanced Configuration

You can fine-tune the model behavior using flags or the config file:

*   **System Prompt (`--system`):** Override the default system prompt.
    ```bash
    oil --system "You are a pirate" "Hello"
    ```
*   **Temperature (`--temp`):** Control creativity (0.0 to 1.0).
    ```bash
    oil --temp 0.1 "Extract data"
    ```
*   **Context Window (`--num-ctx`):** Set the size of the context window (token limit).
    ```bash
    oil --num-ctx 8192 "Analyze this large file"
    ```
*   **Keep Alive (`--keep-alive`):** How long the model stays loaded in memory.
    ```bash
    oil --keep-alive 5m "Query"
    ```

### 5. Configuration File

You can configure `oil` defaults via a YAML file at `~/.config/oil/config.yaml` (or `$XDG_CONFIG_HOME/oil/config.yaml`).

```yaml
model: llama3
host: http://localhost:11434
theme: dracula # Markdown theme (e.g. dark, light, notty, dracula)
system: "You are a helpful assistant."
temperature: 0.7
num_ctx: 4096
keep_alive: "5m"
macros:
  @debug: "Analyze the following error logs and suggest a fix:"
  todo: "Create a prioritized todo list for the following project:"
```

When you use a macro at the start of your prompt, it expands automatically:
```bash
oil @debug  # Expands to: oil "Analyze the following error logs and suggest a fix:"
```

You can also override the theme using the `--theme` flag:
```bash
oil --theme light "Explain this"
```

### 6. Quiet Mode & Pipe Safety

*   **Quiet Mode (`-q`):** Suppress all spinners and formatting. This is also automatically enabled when you pipe `oil`'s output to another command or file.
    ```bash
    oil -q "get json" > data.json
    ```

### 7. Maintenance

*   **Check Version:** `oil --version`
*   **Check Updates:** `oil --update`

## Installation

### Binary (Recommended)

1.  Download the latest binary from the [releases page](https://github.com/JohnCobbler/OIL/releases).
2.  Place it somewhere in your `$PATH` (e.g., `/usr/local/bin`).
3.  Make it executable: `chmod +x /usr/local/bin/oil`.

### Build from Source

Requires Go 1.24+:

```bash
git clone https://github.com/JohnCobbler/OIL.git
cd OIL
go build -o oil .
sudo mv oil /usr/local/bin/
```

## Testing

The test suite was developed in collaboration with [Claude](https://claude.ai) (Anthropic) as part of a pre-release quality audit. All tests pass against a real Ollama instance.

### Unit tests (no Ollama required)

```bash
go test -race ./...
```

Covers ~120 test cases across all core modules:

| File | What's tested |
|------|--------------|
| `client_test.go` | HTTP client construction, host priority (env > config), `Show()` routing, `GetContextLimit` key lookup and suffix-scan fallback, options passthrough, error surfacing on non-OK status |
| `client_internal_test.go` | `/api/embeddings` request shape and response decoding |
| `config_test.go` | Flag parsing, env var precedence, config file `host:` field, macro expansion |
| `session_test.go` | Save/load/clear/list/delete sessions, file locking, corrupt file handling, empty session name guard |
| `context_test.go` | Directory walking, hidden file/dir exclusion, binary file detection, file count limit, size limit, `.gitignore` support |
| `rag_test.go` | Text chunking, cosine similarity (including edge cases: zero vector, mismatched dims), vector store search with fewer results than `topK` |
| `actions_test.go` | Shell command extraction regex, clipboard copy content selection |
| `feature_test.go` | JSON format flag passthrough, image base64 encoding, token usage stats, git context |
| `main_test.go` | `readFiles` (empty, nil, nonexistent, header format), `getGitContext` edge cases (no changes, only unstaged, only staged, not a git repo) |
| `tui_test.go` / `tui_internal_test.go` | TUI model state, pending indicators, model item descriptions, error resilience |
| `update_test.go` / `version_test.go` | Version comparison, update check logic |

### Integration tests (requires Ollama)

```bash
OLLAMA_HOST=http://your-ollama:11434 go test -tags integration -race -v -timeout 300s ./...
```

28 tests that run against a real Ollama instance, verifying end-to-end behaviour:

- **API shape** — `ListModels`, `Show`, context limit detection across all model architectures
- **Generation** — streaming output, system prompt, temperature, `num_ctx`, `keep_alive`, JSON format, bad model error
- **Embeddings** — vector dimension, semantic similarity ranking, bad model error
- **RAG** — full index-and-search pipeline, binary file exclusion
- **Sessions** — context token round-trip, multi-turn continuation
- **Config host** — `OLLAMA_HOST` env var beats config file `host:`, config file host used when env absent
- **Error handling** — unreachable host fails fast (3 s timeout), non-existent model returns error

## Recommended Shell Functions

To make `oil` even more powerful, add these functions to your `.bashrc` or `.zshrc`:

```bash
# The "Ask" alias (Interactive or simple query)
alias ask='oil'

# The "Do" alias (Generates commands)
alias do='oil --cmd'

# The "Pipe" alias helper (Function)
# Usage: cat file.txt | pfix "what is wrong?"
pfix() {
  oil "$@"
}
```
This will allow you to use `oil` in more natural ways, like:

```bash
ask "What's the capital of France?"
do "find all files named 'foo.txt' in the current directory"
cat README.md | pfix "summarize this for me"
```

---

*This project was built in collaboration with [Claude](https://claude.ai) (Anthropic). Code, tests, and documentation were written and reviewed by a human developer with AI assistance.*
