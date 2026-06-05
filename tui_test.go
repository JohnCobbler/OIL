package main

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestTuiModel_ResetContext(t *testing.T) {
	// Setup
	cfg := &Config{}
	// Interactive mode, no model selection
	// Passing nil client is safe because we are not triggering network calls in this test
	m := newTUIModel(cfg, nil, "llama3", []int{1, 2, 3}, true, "some context", "", nil)
	m.choosingModel = false // Ensure we are in input mode

	// Verify initial state
	if len(m.sessionCtx) == 0 {
		t.Fatal("Expected session context to be set")
	}
	if m.pendingContext == "" {
		t.Fatal("Expected pending context to be set")
	}

	// Send Ctrl+R
	msg := tea.KeyMsg{Type: tea.KeyCtrlR}
	updatedModel, _ := m.Update(msg)
	finalModel, ok := updatedModel.(*tuiModel)
	if !ok {
		t.Fatal("Failed to cast model")
	}

	// Verify reset state
	if len(finalModel.sessionCtx) != 0 {
		t.Errorf("Expected session context to be empty, got %v", finalModel.sessionCtx)
	}
	if finalModel.pendingContext != "" {
		t.Errorf("Expected pending context to be empty, got %q", finalModel.pendingContext)
	}
}

func TestTuiModel_ErrorResilience(t *testing.T) {
	// Setup
	cfg := &Config{}
	// Interactive mode
	m := newTUIModel(cfg, nil, "llama3", []int{}, true, "", "", nil)
	m.choosingModel = false

	// Verify initial state
	if m.err != nil {
		t.Fatal("Expected no error initially")
	}

	// Send errorMsg
	testErr := fmt.Errorf("simulated error")
	msg := errorMsg{err: testErr}
	updatedModel, _ := m.Update(msg)

	finalModel, ok := updatedModel.(*tuiModel)
	if !ok {
		t.Fatal("Failed to cast model")
	}

	// Verify error state
	if finalModel.err != testErr {
		t.Errorf("Expected error to be set")
	}
	if finalModel.abort {
		t.Error("Expected abort to be false")
	}
	// Also check m.streaming is false
	if finalModel.streaming {
		t.Error("Expected streaming to be false")
	}

	// Send KeyEnter to dismiss
	enterMsg := tea.KeyMsg{Type: tea.KeyEnter}
	updatedModel2, _ := finalModel.Update(enterMsg)
	finalModel2, ok := updatedModel2.(*tuiModel)
	if !ok {
		t.Fatal("Failed to cast model")
	}

	// Verify error cleared
	if finalModel2.err != nil {
		t.Error("Expected error to be cleared")
	}
}

func TestTuiModel_CopyToClipboard(t *testing.T) {
	// Setup
	cfg := &Config{}
	lastResponse := "This is a test response"
	m := newTUIModel(cfg, nil, "llama3", []int{}, true, "", lastResponse, nil)
	m.choosingModel = false

	// Verify help text contains "copy" initially
	initialView := m.View()
	if !strings.Contains(initialView, "copy") {
		t.Error("Expected help text to contain 'copy' initially")
	}

	// Verify initial feedback is empty
	if m.feedback != "" {
		t.Fatal("Expected no feedback initially")
	}

	// Send Ctrl+Y
	// Since we cannot easily mock clipboard in this environment without failing,
	// and copyToClipboardSilent returns error if clipboard is unavailable (likely in this env),
	// we expect EITHER "Copied response" OR "Copy failed".
	// The key thing is that feedback IS set.

	msg := tea.KeyMsg{Type: tea.KeyCtrlY}
	updatedModel, _ := m.Update(msg)
	finalModel, ok := updatedModel.(*tuiModel)
	if !ok {
		t.Fatal("Failed to cast model")
	}

	if finalModel.feedback == "" {
		t.Error("Expected feedback to be set after Ctrl+Y")
	}

	finalView := finalModel.View()
	// Feedback should be visible
	if !strings.Contains(finalView, finalModel.feedback) {
		t.Errorf("Expected view to contain feedback %q", finalModel.feedback)
	}
}
