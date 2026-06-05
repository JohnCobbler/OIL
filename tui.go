package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
)

type responseChunkMsg string
type streamDoneMsg struct {
	context []int
	stats   ResponseStats
}
type errorMsg struct{ err error }
type modelListMsg []ModelInfo

type ResponseStats struct {
	EvalCount          int
	EvalDuration       int64
	PromptEvalCount    int
	PromptEvalDuration int64
}

type tuiModel struct {
	textInput        textinput.Model
	spinner          spinner.Model
	list             list.Model
	response         string
	renderedResponse string
	stats            ResponseStats
	err              error
	streaming        bool
	interactive      bool
	choosingModel    bool
	fetchingModels   bool
	cfg              *Config
	width            int
	finalPrompt      string

	// We need the client and other data to start the stream
	client         *OllamaClient
	model          string
	sessionCtx     []int
	p              *tea.Program
	abort          bool
	pendingContext string
	pendingImages  []string
	feedback       string
	lastResponse   string
}

// Item implementation for list.Model
type item struct {
	info ModelInfo
}

func (i item) FilterValue() string { return i.info.Name }
func (i item) Title() string       { return i.info.Name }
func (i item) Description() string {
	desc := formatSize(i.info.Size)
	if i.info.Details.ParameterSize != "" {
		desc += " • " + i.info.Details.ParameterSize
	}
	if i.info.Details.QuantizationLevel != "" {
		desc += " • " + i.info.Details.QuantizationLevel
	}
	if i.info.Details.Family != "" {
		desc += " • " + i.info.Details.Family
	}
	return desc
}

func formatSize(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}

var helpKeyStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Bold(true).Render
var helpDescStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render
var helpDisabledStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("239")).Render
var modelStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("63")).Render    // Purple-ish blue
var sessionStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("208")).Render // Orange
var copiedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("42")).Render   // Green
var userHeaderStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Bold(true).Render
var pendingImageStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("220")).Render
var pendingFileStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("86")).Render

var errorHeaderStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Bold(true).Padding(0, 1).Background(lipgloss.Color("236")).Render // Red text, dark bg
var errorBodyStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("252")).PaddingLeft(2).Render
var errorHintStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("243")).PaddingLeft(2).Italic(true).Render

func newTUIModel(cfg *Config, client *OllamaClient, model string, sessionCtx []int, isInteractive bool, pendingContext string, lastResponse string, pendingImages []string) tuiModel {
	ti := textinput.New()
	ti.Placeholder = "What do you need?"
	ti.Focus()
	ti.Width = 80

	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))

	m := tuiModel{
		textInput:      ti,
		spinner:        s,
		interactive:    isInteractive,
		streaming:      !isInteractive, // default, adjusted below
		cfg:            cfg,
		client:         client,
		model:          model,
		sessionCtx:     sessionCtx,
		pendingContext: pendingContext,
		pendingImages:  pendingImages,
		lastResponse:   lastResponse,
	}

	if isInteractive {
		m.streaming = false
		if model == "" {
			m.choosingModel = true
			m.fetchingModels = true
			m.list = list.New([]list.Item{}, list.NewDefaultDelegate(), 0, 0)
			m.list.Title = "Select Model"
			m.list.SetShowHelp(true)
			// Keep "esc" in the keymap (so list filtering works) but hide it from the default help
			m.list.KeyMap.Quit.SetKeys("q", "esc")
			m.list.KeyMap.Quit.SetHelp("q", "quit")
			m.list.AdditionalShortHelpKeys = func() []key.Binding {
				return []key.Binding{
					key.NewBinding(
						key.WithKeys("ctrl+r"),
						key.WithHelp("ctrl+r", "refresh"),
					),
					key.NewBinding(
						key.WithKeys("esc"),
						key.WithHelp("esc", "quit"),
					),
				}
			}
		}
	} else {
		// Non-interactive: streaming starts immediately.
		if model == "" {
			m.err = fmt.Errorf("no model specified for non-interactive mode")
		}
	}

	return m
}

func (m *tuiModel) setProgram(p *tea.Program) {
	m.p = p
}

func (m *tuiModel) Init() tea.Cmd {
	if m.choosingModel {
		return tea.Batch(m.fetchModels, m.spinner.Tick)
	}
	if m.interactive {
		return textinput.Blink
	}
	// For direct/pipe mode, start the stream immediately.
	format := ""
	if m.cfg.JSON {
		format = "json"
	}

	opts := GenerateOptions{
		Model:     m.model,
		Prompt:    m.cfg.Prompt,
		Context:   m.sessionCtx,
		Format:    format,
		Images:    m.pendingImages,
		System:    m.cfg.System,
		KeepAlive: m.cfg.KeepAlive,
		Options:   make(map[string]interface{}),
	}
	if m.cfg.Temperature != -1.0 {
		opts.Options["temperature"] = m.cfg.Temperature
	}
	if m.cfg.NumCtx != 0 {
		opts.Options["num_ctx"] = m.cfg.NumCtx
	}

	// For non-interactive, we might have images from flags
	return m.client.streamResponse(m.p, opts)
}

func (m *tuiModel) fetchModels() tea.Msg {
	models, err := m.client.ListModels()
	if err != nil {
		return errorMsg{err}
	}
	return modelListMsg(models)
}

func (m *tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	// Resilient Error Handling:
	// If an error is displayed in interactive mode, allow the user to dismiss it
	// instead of crashing the application.
	if m.err != nil && m.interactive {
		if msg, ok := msg.(tea.KeyMsg); ok {
			if msg.Type == tea.KeyCtrlC {
				m.abort = true
				return m, tea.Quit
			}
			if msg.Type == tea.KeyEnter || msg.Type == tea.KeyEsc {
				m.err = nil
				return m, textinput.Blink
			}
		}
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		if m.choosingModel {
			m.list.SetWidth(msg.Width)
			m.list.SetHeight(msg.Height)
		} else if m.interactive && !m.streaming {
			// Calculate available width for text input
			// Prompt is approx: "? (session) [model] "
			// session is orange, model is blue
			sess := m.cfg.Session
			if sess == "" {
				sess = "default"
			}
			promptLen := 2 + len(sess) + 2 + len(m.model) + 2 + 1 // "? (sess) [model] "
			newWidth := msg.Width - promptLen - 5                 // -5 for safety buffer
			if newWidth < 20 {
				newWidth = 20
			}
			m.textInput.Width = newWidth
		}

	case tea.KeyMsg:
		if m.choosingModel {
			if msg.String() == "ctrl+r" {
				m.fetchingModels = true
				m.list.ResetSelected()
				m.list.ResetFilter()
				return m, tea.Batch(m.fetchModels, m.spinner.Tick)
			}
			switch msg.Type {
			case tea.KeyCtrlC:
				m.abort = true
				return m, tea.Quit
			case tea.KeyEsc:
				// If filtering, let the list handle Esc (clears filter)
				if m.list.FilterState() == list.Filtering {
					break
				}
				// If we have a model already (e.g. came from interactive prompt),
				// treat Esc as "Back" instead of "Quit".
				if m.model != "" {
					m.choosingModel = false
					return m, textinput.Blink
				}
				m.abort = true
				return m, tea.Quit
			case tea.KeyEnter:
				if i, ok := m.list.SelectedItem().(item); ok {
					m.model = i.info.Name
					m.choosingModel = false
					// Proceed to input
					return m, textinput.Blink
				}
			}
			var listCmd tea.Cmd
			m.list, listCmd = m.list.Update(msg)
			return m, listCmd
		}

		switch msg.Type {
		case tea.KeyCtrlC, tea.KeyEsc:
			m.abort = true
			return m, tea.Quit
		case tea.KeyCtrlR:
			if m.interactive && !m.streaming {
				m.sessionCtx = []int{}
				m.pendingContext = ""
				m.pendingImages = nil
				m.feedback = "Context cleared"
				return m, textinput.Blink
			}
		case tea.KeyCtrlY:
			if m.interactive && !m.streaming && m.lastResponse != "" {
				if err := copyToClipboardSilent(m.lastResponse); err != nil {
					m.feedback = "Copy failed"
				} else {
					m.feedback = "Copied response"
				}
				return m, textinput.Blink
			}
		case tea.KeyCtrlT:
			if m.interactive && !m.streaming {
				m.choosingModel = true
				m.fetchingModels = true
				// We entered from the main view, so Esc means "back"
				m.list.AdditionalShortHelpKeys = func() []key.Binding {
					return []key.Binding{
						key.NewBinding(key.WithKeys("ctrl+r"), key.WithHelp("ctrl+r", "refresh")),
						key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),
					}
				}
				m.list.ResetSelected()
				m.list.ResetFilter()
				return m, tea.Batch(m.fetchModels, m.spinner.Tick)
			}
		case tea.KeyEnter:
			if m.interactive && !m.streaming {
				if strings.TrimSpace(m.textInput.Value()) == "" {
					return m, nil
				}
				m.finalPrompt = expandMacros(m.textInput.Value(), m.cfg.Macros)
				m.streaming = true

				promptToSend := m.finalPrompt
				if m.pendingContext != "" {
					promptToSend = m.pendingContext + "\n\n" + m.finalPrompt
					m.pendingContext = ""
				}

				// Capture pending images for this prompt, then clear them
				imagesToSend := m.pendingImages
				m.pendingImages = nil

				format := ""
				if m.cfg.JSON {
					format = "json"
				}

				opts := GenerateOptions{
					Model:     m.model,
					Prompt:    promptToSend,
					Context:   m.sessionCtx,
					Format:    format,
					Images:    imagesToSend,
					System:    m.cfg.System,
					KeepAlive: m.cfg.KeepAlive,
					Options:   make(map[string]interface{}),
				}
				if m.cfg.Temperature != -1.0 {
					opts.Options["temperature"] = m.cfg.Temperature
				}
				if m.cfg.NumCtx != 0 {
					opts.Options["num_ctx"] = m.cfg.NumCtx
				}

				return m, m.client.streamResponse(m.p, opts)
			}
		}

	case modelListMsg:
		m.fetchingModels = false
		items := []list.Item{}
		selectedIndex := 0
		for i, info := range msg {
			items = append(items, item{info: info})
			if info.Name == m.model {
				selectedIndex = i
			}
		}
		m.list.SetItems(items)
		m.list.Select(selectedIndex)
		m.list.SetWidth(m.width)
		m.list.SetHeight(20) // Default height, will be adjusted by WindowSizeMsg if available
		return m, nil

	case responseChunkMsg:
		m.response += string(msg)
		return m, nil

	case streamDoneMsg:
		if err := saveSession(msg.context); err != nil {
			m.err = err
		}
		rendererOpts := []glamour.TermRendererOption{
			glamour.WithWordWrap(m.width),
		}
		if m.cfg.Theme != "" {
			rendererOpts = append(rendererOpts, glamour.WithStylePath(m.cfg.Theme))
		} else {
			rendererOpts = append(rendererOpts, glamour.WithAutoStyle())
		}

		renderer, err := glamour.NewTermRenderer(rendererOpts...)
		if err != nil {
			// Fallback to auto style if custom style fails
			rendererOpts = []glamour.TermRendererOption{
				glamour.WithWordWrap(m.width),
				glamour.WithAutoStyle(),
			}
			renderer, err = glamour.NewTermRenderer(rendererOpts...)
		}

		if err == nil {
			m.renderedResponse, _ = renderer.Render(m.response)
		} else {
			m.renderedResponse = m.response
		}

		// Append stats
		statsStr := fmt.Sprintf("Tokens: %d prompt + %d completion (%.2fs)",
			msg.stats.PromptEvalCount,
			msg.stats.EvalCount,
			float64(msg.stats.EvalDuration)/1e9)
		m.renderedResponse += "\n" + lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Render(statsStr)

		if m.cfg.Copy {
			copyToClipboard(m.response)
			m.renderedResponse += "\n" + copiedStyle("  (Copied to clipboard)")
		}
		// We need to quit here so that the main function can proceed to handle --cmd
		return m, tea.Quit

	case errorMsg:
		m.err = msg.err
		if !m.interactive {
			m.abort = true
			return m, tea.Quit
		}
		// In interactive mode, attempt smart recovery for missing models
		errStr := m.err.Error()
		if strings.Contains(strings.ToLower(errStr), "model") && strings.Contains(strings.ToLower(errStr), "not found") {
			m.err = nil // Clear error to avoid showing error screen
			m.choosingModel = true
			m.fetchingModels = true
			// Initialize list if needed (it should be init from NewTUIModel but just in case)
			if m.list.Title == "" {
				m.list = list.New([]list.Item{}, list.NewDefaultDelegate(), 0, 0)
			}
			m.list.Title = fmt.Sprintf("Model '%s' not found. Select another:", m.model)
			m.list.SetShowHelp(true)
			m.list.KeyMap.Quit.SetKeys("q", "esc")
			m.list.KeyMap.Quit.SetHelp("q", "quit")
			m.list.AdditionalShortHelpKeys = func() []key.Binding {
				return []key.Binding{
					key.NewBinding(key.WithKeys("ctrl+r"), key.WithHelp("ctrl+r", "refresh")),
					key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),
				}
			}
			m.list.ResetSelected()
			m.list.ResetFilter()
			return m, tea.Batch(m.fetchModels, m.spinner.Tick)
		}

		// Show error and allow dismiss.
		m.streaming = false
		return m, nil
	}

	if m.choosingModel {
		if m.fetchingModels {
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}
		// Handled in KeyMsg
	} else if m.interactive && !m.streaming {
		if _, ok := msg.(tea.KeyMsg); ok {
			m.feedback = ""
		}
		m.textInput, cmd = m.textInput.Update(msg)
	} else if m.streaming && m.response == "" {
		m.spinner, cmd = m.spinner.Update(msg)
	}

	return m, cmd
}

func (m *tuiModel) View() string {
	if m.err != nil {
		errStr := m.err.Error()
		dismissHint := ""
		if m.interactive {
			dismissHint = "\n\n" + errorHintStyle("Press Enter to dismiss.")
		}

		if strings.Contains(errStr, "connect: connection refused") {
			return fmt.Sprintf("\n%s\n\n%s\n%s%s\n",
				errorHeaderStyle("Connection Failed"),
				errorBodyStyle("Could not connect to Ollama."),
				errorHintStyle("Try running 'ollama serve' in another terminal."),
				dismissHint)
		}

		// Model Not Found
		// Note: Smart recovery now handles this in Update(), but this remains as a fallback
		// or for non-interactive modes if logic changes.
		if strings.Contains(strings.ToLower(errStr), "model") && strings.Contains(strings.ToLower(errStr), "not found") {
			return fmt.Sprintf("\n%s\n\n%s\n%s%s\n",
				errorHeaderStyle("Model Not Found"),
				errorBodyStyle(fmt.Sprintf("The model '%s' could not be found.", m.model)),
				errorHintStyle(fmt.Sprintf("Try running 'ollama pull %s' or use Ctrl+T to select a model.", m.model)),
				dismissHint)
		}

		// Generic friendly error view
		return fmt.Sprintf("\n%s\n\n%s%s\n",
			errorHeaderStyle("Error Encountered"),
			errorBodyStyle(errStr),
			dismissHint)
	}

	if m.choosingModel {
		if m.fetchingModels {
			return fmt.Sprintf("\n %s Fetching models...", m.spinner.View())
		}
		return "\n" + m.list.View()
	}

	if m.interactive && !m.streaming {
		sess := m.cfg.Session
		if sess == "" {
			sess = "default"
		}
		displaySess := "(" + sess + ")"
		if len(m.sessionCtx) > 0 {
			displaySess = "(" + sess + " ↺)"
		}

		var helpText string
		if m.feedback != "" {
			helpText = lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Italic(true).Render("  " + m.feedback)
		} else {
			canSend := strings.TrimSpace(m.textInput.Value()) != ""
			enterKey, enterDesc := helpKeyStyle("Enter"), helpDescStyle("send")
			ctrlUKey, ctrlUDesc := helpKeyStyle("Ctrl+U"), helpDescStyle("clear")

			if !canSend {
				enterKey, enterDesc = helpDisabledStyle("Enter"), helpDisabledStyle("send")
				ctrlUKey, ctrlUDesc = helpDisabledStyle("Ctrl+U"), helpDisabledStyle("clear")
			}

			helpText = fmt.Sprintf("  (%s %s • %s %s • %s %s • %s %s",
				enterKey, enterDesc,
				helpKeyStyle("Ctrl+T"), helpDescStyle("models"),
				helpKeyStyle("Ctrl+R"), helpDescStyle("reset"),
				ctrlUKey, ctrlUDesc)

			if m.lastResponse != "" {
				helpText += fmt.Sprintf(" • %s %s", helpKeyStyle("Ctrl+Y"), helpDescStyle("copy"))
			}

			helpText += fmt.Sprintf(" • %s %s)", helpKeyStyle("Esc"), helpDescStyle("quit"))
		}

		var pendingIndicators string
		if len(m.pendingImages) > 0 {
			pendingIndicators += pendingImageStyle(fmt.Sprintf(" 📷 %d", len(m.pendingImages)))
		}
		if m.pendingContext != "" {
			pendingIndicators += pendingFileStyle(" 📄")
		}

		return fmt.Sprintf("%s %s %s%s %s\n%s", userHeaderStyle("?"), sessionStyle(displaySess), modelStyle("["+m.model+"]"), pendingIndicators, m.textInput.View(), helpText)
	}

	// Final rendered view
	if m.renderedResponse != "" {
		if m.finalPrompt != "" {
			return fmt.Sprintf("%s %s\n\n%s", userHeaderStyle("> User:"), m.finalPrompt, m.renderedResponse)
		}
		return m.renderedResponse
	}

	// Streaming view
	if m.streaming {
		// Spinner before first token
		if m.response == "" {
			if m.finalPrompt != "" {
				return fmt.Sprintf("%s %s\n\n%s Asking %s...", userHeaderStyle("> User:"), m.finalPrompt, m.spinner.View(), modelStyle(m.model))
			}
			return fmt.Sprintf("%s Asking %s...", m.spinner.View(), modelStyle(m.model))
		}
		// Raw text during stream
		if m.finalPrompt != "" {
			return fmt.Sprintf("%s %s\n\n%s", userHeaderStyle("> User:"), m.finalPrompt, m.response)
		}
		return m.response
	}
	return ""
}
