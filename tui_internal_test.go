package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestView_PendingIndicators(t *testing.T) {
	cfg := &Config{}

	tests := []struct {
		name           string
		pendingImages  []string
		pendingContext string
		wantImage      bool
		wantFile       bool
	}{
		{
			name:           "No pending items",
			pendingImages:  nil,
			pendingContext: "",
			wantImage:      false,
			wantFile:       false,
		},
		{
			name:           "Images only",
			pendingImages:  []string{"img1.png", "img2.png"},
			pendingContext: "",
			wantImage:      true,
			wantFile:       false,
		},
		{
			name:           "Context only",
			pendingImages:  nil,
			pendingContext: "some content",
			wantImage:      false,
			wantFile:       true,
		},
		{
			name:           "Both pending",
			pendingImages:  []string{"img1.png"},
			pendingContext: "content",
			wantImage:      true,
			wantFile:       true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTUIModel(cfg, nil, "test-model", []int{}, true, tt.pendingContext, "", tt.pendingImages)
			// Ensure we are not in model choosing state
			m.choosingModel = false

			view := m.View()

			if tt.wantImage {
				if !strings.Contains(view, "📷") {
					t.Error("Expected view to contain image indicator 📷")
				}
				if len(tt.pendingImages) > 0 {
					countStr := fmt.Sprintf("%d", len(tt.pendingImages))
					if !strings.Contains(view, countStr) {
						t.Errorf("Expected view to contain image count %s", countStr)
					}
				}
			} else {
				if strings.Contains(view, "📷") {
					t.Error("Expected view NOT to contain image indicator 📷")
				}
			}

			if tt.wantFile {
				if !strings.Contains(view, "📄") {
					t.Error("Expected view to contain file indicator 📄")
				}
			} else {
				if strings.Contains(view, "📄") {
					t.Error("Expected view NOT to contain file indicator 📄")
				}
			}
		})
	}
}

func TestItemDescription(t *testing.T) {
	tests := []struct {
		name     string
		info     ModelInfo
		expected string
	}{
		{
			name: "All details present",
			info: ModelInfo{
				Name: "llama3",
				Size: 4000000000,
				Details: ModelDetails{
					Family:            "llama",
					ParameterSize:     "7B",
					QuantizationLevel: "Q4_0",
				},
			},
			expected: "3.7 GiB • 7B • Q4_0 • llama",
		},
		{
			name: "Missing quantization",
			info: ModelInfo{
				Name: "gpt-4",
				Size: 80000000000,
				Details: ModelDetails{
					Family:        "gpt",
					ParameterSize: "Unknown",
				},
			},
			expected: "74.5 GiB • Unknown • gpt",
		},
		{
			name: "Missing family",
			info: ModelInfo{
				Name: "custom",
				Size: 1024,
				Details: ModelDetails{
					ParameterSize:     "1B",
					QuantizationLevel: "Q2_K",
				},
			},
			expected: "1.0 KiB • 1B • Q2_K",
		},
		{
			name: "Only size",
			info: ModelInfo{
				Name:    "minimal",
				Size:    100,
				Details: ModelDetails{},
			},
			expected: "100 B",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := item{info: tt.info}
			if got := i.Description(); got != tt.expected {
				t.Errorf("item.Description() = %q, want %q", got, tt.expected)
			}
		})
	}
}
