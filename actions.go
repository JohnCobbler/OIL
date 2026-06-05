package main

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Export regexes for testing
var (
	CodeBlockRegex    = regexp.MustCompile("(?s)```(?:[a-zA-Z]+)?\n(.*?)\n```")
	ShellCommandRegex = regexp.MustCompile("(?s)```(?:bash|sh)\n(.*?)\n```")
)

// extractCopyContent extracts the relevant part of the response to copy.
func extractCopyContent(response string) string {
	matches := CodeBlockRegex.FindStringSubmatch(response)

	var contentToCopy string
	if len(matches) > 1 {
		contentToCopy = matches[1] // The content of the first code block
	} else {
		contentToCopy = response // The full response
	}
	return strings.TrimSpace(contentToCopy)
}

// copyToClipboardSilent copies the relevant part of the response to the clipboard without printing to stderr.
func copyToClipboardSilent(response string) error {
	contentToCopy := extractCopyContent(response)
	return clipboard.WriteAll(contentToCopy)
}

// copyToClipboard copies the relevant part of the response to the clipboard.
// It prioritizes the first code block, but falls back to the full response.
func copyToClipboard(response string) {
	if err := copyToClipboardSilent(response); err != nil {
		fmt.Fprintf(os.Stderr, "Error copying to clipboard: %v\n", err)
		return
	}
	fmt.Fprintln(os.Stderr, "(Copied to clipboard)")
}

// executeCommand runs the given command string.
// It ensures that stdin, stdout, and stderr are connected for interactive commands.
func executeCommand(command string) error {
	cmd := exec.Command("sh", "-c", command)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// --- Confirmation TUI for --cmd ---

var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("255"))

	// textarea handles its own styling, but we can configure it.
	// We'll use this for the container or similar if needed.

	keyStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("205")). // Pink for keys
			Bold(true)

	labelStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("240")) // Grey for descriptions
)

type confirmationModel struct {
	textarea textarea.Model
	aborted  bool
	feedback string
}

func newConfirmationModel(command string) confirmationModel {
	ta := textarea.New()
	ta.Placeholder = "Command to execute..."
	ta.SetValue(command)
	ta.CursorEnd()
	ta.Focus()

	// Determine height based on command lines, clamped between 2 and 10
	lines := strings.Count(command, "\n") + 1
	height := lines + 1
	if height < 3 {
		height = 3
	}
	if height > 10 {
		height = 10
	}
	ta.SetHeight(height)
	ta.ShowLineNumbers = false

	// Style matches previous commandStyle somewhat (light yellow text)
	// textarea default is usually white.
	// We can customize styles here if we want strictly 229 color.
	// ta.FocusedStyle.Text = lipgloss.NewStyle().Foreground(lipgloss.Color("229"))
	// But let's stick to defaults for now or simple adjustment.

	return confirmationModel{
		textarea: ta,
	}
}

func (m confirmationModel) Init() tea.Cmd {
	return textarea.Blink
}

func (m confirmationModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.Type != tea.KeyCtrlY {
			m.feedback = ""
		}
		switch msg.Type {
		case tea.KeyEnter:
			// Execute
			if err := executeCommand(m.textarea.Value()); err != nil {
				// The error will be printed by the command itself.
			}
			return m, tea.Quit
		case tea.KeyCtrlC, tea.KeyEsc:
			m.aborted = true
			return m, tea.Quit
		case tea.KeyCtrlY:
			// Copy
			// We use direct clipboard write here for the current value
			err := clipboard.WriteAll(strings.TrimSpace(m.textarea.Value()))
			if err != nil {
				m.feedback = "Error copying"
			} else {
				m.feedback = "Copied to clipboard"
			}
			return m, nil
		}
	}

	var cmd tea.Cmd
	m.textarea, cmd = m.textarea.Update(msg)
	return m, cmd
}

func (m confirmationModel) View() string {
	// consistent style
	var options string
	if m.feedback != "" {
		options = lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Italic(true).Render(m.feedback)
	} else {
		options = fmt.Sprintf("%s %s • %s %s • %s %s",
			keyStyle.Render("Enter"), labelStyle.Render("Execute"),
			keyStyle.Render("Ctrl+Y"), labelStyle.Render("Copy"),
			keyStyle.Render("Esc"), labelStyle.Render("Abort"))
	}

	return fmt.Sprintf("\n%s\n\n%s\n\n%s\n",
		titleStyle.Render("Edit & Execute:"),
		m.textarea.View(),
		options)
}

// handleCmd a TUI for confirming and executing a command.
func handleCmd(response string) {
	matches := ShellCommandRegex.FindStringSubmatch(response)

	if len(matches) < 2 {
		fmt.Fprintln(os.Stderr, "No shell command found in the response.")
		return
	}

	command := strings.TrimSpace(matches[1])
	p := tea.NewProgram(newConfirmationModel(command))
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running confirmation TUI: %v\n", err)
	}
}
