package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestRegex_CodeBlock(t *testing.T) {
	// Use exported variable
	codeBlockRegex := CodeBlockRegex

	tests := []struct {
		input    string
		expected string // Expected match
	}{
		{
			input:    "Here is code:\n```go\nfmt.Println(\"Hello\")\n```",
			expected: "fmt.Println(\"Hello\")",
		},
		{
			input:    "No code here",
			expected: "", // No match
		},
		{
			input:    "```\nGeneric code\n```",
			expected: "Generic code",
		},
	}

	for _, tt := range tests {
		matches := codeBlockRegex.FindStringSubmatch(tt.input)
		var result string
		if len(matches) > 1 {
			result = matches[1]
		}

		if result != tt.expected {
			t.Errorf("For input '%s', expected '%s', got '%s'", tt.input, tt.expected, result)
		}
	}
}

func TestRegex_ShellCommand(t *testing.T) {
	// Use exported variable
	codeBlockRegex := ShellCommandRegex

	tests := []struct {
		input    string
		expected string
	}{
		{
			input:    "Run this:\n```bash\nls -la\n```",
			expected: "ls -la",
		},
		{
			input:    "Run this:\n```sh\necho hi\n```",
			expected: "echo hi",
		},
		{
			input:    "Here is python:\n```python\nprint('hi')\n```",
			expected: "", // Should not match python
		},
	}

	for _, tt := range tests {
		matches := codeBlockRegex.FindStringSubmatch(tt.input)
		var result string
		if len(matches) > 1 {
			result = strings.TrimSpace(matches[1])
		}

		if result != tt.expected {
			t.Errorf("For input '%s', expected '%s', got '%s'", tt.input, tt.expected, result)
		}
	}
}

func TestConfirmationModel_Update(t *testing.T) {
	cmd := "echo hello"
	m := newConfirmationModel(cmd)

	// Test Esc -> Abort
	msg := tea.KeyMsg{Type: tea.KeyEsc}
	newM, cmdOut := m.Update(msg)
	newModel := newM.(confirmationModel)
	if !newModel.aborted {
		t.Error("Expected aborted to be true after Esc")
	}

	// Check if it returns Quit
	if cmdOut != nil {
		res := cmdOut()
		if _, ok := res.(tea.QuitMsg); !ok {
			t.Error("Expected QuitMsg after Esc")
		}
	} else {
		// It might return nil if it was just updating model, but for Quit it usually returns tea.Quit
		// In our code: return m, tea.Quit
	}

	// Test Enter -> Quit (Execute)
	m = newConfirmationModel(cmd)
	msg = tea.KeyMsg{Type: tea.KeyEnter}
	_, cmdOut = m.Update(msg)
	if cmdOut == nil {
		t.Error("Expected Quit command after Enter")
	} else {
		res := cmdOut()
		if _, ok := res.(tea.QuitMsg); !ok {
			t.Error("Expected QuitMsg after Enter")
		}
	}

	// Test Ctrl+Y -> Copy (No Quit)
	m = newConfirmationModel(cmd)
	msg = tea.KeyMsg{Type: tea.KeyCtrlY}
	newM, cmdOut = m.Update(msg)
	newModel = newM.(confirmationModel)

	// Note: copyToClipboardSilent might fail in test env (no clipboard), so feedback might be "Error copying" or "Copied to clipboard"
	// But we definitely expect feedback to be set.
	if newModel.feedback == "" {
		t.Error("Expected feedback to be set after Ctrl+Y")
	}

	if cmdOut != nil {
		// It should NOT be a QuitMsg
		res := cmdOut()
		if res != nil {
			if _, ok := res.(tea.QuitMsg); ok {
				t.Error("Expected NO QuitMsg after Ctrl+Y")
			}
		}
	}
}
