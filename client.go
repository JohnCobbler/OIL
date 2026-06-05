package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type OllamaClient struct {
	BaseURL    string
	HTTPClient *http.Client
	host       string
}

func NewOllamaClient(configHost ...string) (*OllamaClient, error) {
	host := os.Getenv("OLLAMA_HOST")
	if host == "" {
		host = os.Getenv("OIL_OLLAMA_HOST")
	}
	if host == "" {
		host = "http://localhost:11434"
	}
	// Config file host wins only if neither OLLAMA_HOST nor OIL_OLLAMA_HOST is set (Env > Config File)
	if len(configHost) > 0 && configHost[0] != "" && os.Getenv("OLLAMA_HOST") == "" && os.Getenv("OIL_OLLAMA_HOST") == "" {
		host = configHost[0]
	}
	return &OllamaClient{
		BaseURL:    host,
		HTTPClient: &http.Client{},
		host:       host,
	}, nil
}

type ModelDetails struct {
	ParameterSize     string `json:"parameter_size"`
	Family            string `json:"family"`
	QuantizationLevel string `json:"quantization_level"`
}

type ModelInfo struct {
	Name    string       `json:"name"`
	Size    int64        `json:"size"`
	Details ModelDetails `json:"details"`
}

type ModelListResponse struct {
	Models []ModelInfo `json:"models"`
}

func (c *OllamaClient) ListModels() ([]ModelInfo, error) {
	resp, err := c.HTTPClient.Get(c.BaseURL + "/api/tags")
	if err != nil {
		return nil, fmt.Errorf("failed to list models: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to list models: status %d", resp.StatusCode)
	}

	var listResp ModelListResponse
	if err := json.NewDecoder(resp.Body).Decode(&listResp); err != nil {
		return nil, fmt.Errorf("failed to decode models response: %w", err)
	}

	if len(listResp.Models) == 0 {
		return nil, fmt.Errorf("no models found in Ollama")
	}

	return listResp.Models, nil
}

type EmbeddingRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
}

type EmbeddingResponse struct {
	Embedding []float64 `json:"embedding"`
}

func (c *OllamaClient) GenerateEmbeddings(model string, prompt string) ([]float64, error) {
	url := fmt.Sprintf("%s/api/embeddings", c.BaseURL)
	reqBody := EmbeddingRequest{
		Model:  model,
		Prompt: prompt,
	}
	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	resp, err := c.HTTPClient.Post(url, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("embeddings API call failed with status: %s", resp.Status)
	}

	var embResp EmbeddingResponse
	if err := json.NewDecoder(resp.Body).Decode(&embResp); err != nil {
		return nil, err
	}

	return embResp.Embedding, nil
}

func (c *OllamaClient) selectModel(requestedModel string) (string, error) {
	if requestedModel != "" {
		return requestedModel, nil
	}

	models, err := c.ListModels()
	if err != nil {
		return "", err
	}

	// Default to the first model if none requested
	return models[0].Name, nil
}

type GenerateRequest struct {
	Model     string                 `json:"model"`
	Prompt    string                 `json:"prompt"`
	Context   []int                  `json:"context,omitempty"`
	Stream    bool                   `json:"stream"`
	Format    string                 `json:"format,omitempty"`
	Images    []string               `json:"images,omitempty"`
	System    string                 `json:"system,omitempty"`
	Options   map[string]interface{} `json:"options,omitempty"`
	KeepAlive string                 `json:"keep_alive,omitempty"`
}

type GenerateOptions struct {
	Model     string
	Prompt    string
	Context   []int
	Format    string
	Images    []string
	System    string
	Options   map[string]interface{}
	KeepAlive string
}

type GenerateResponse struct {
	Response           string `json:"response"`
	Done               bool   `json:"done"`
	Context            []int  `json:"context,omitempty"`
	EvalCount          int    `json:"eval_count,omitempty"`
	EvalDuration       int64  `json:"eval_duration,omitempty"`
	PromptEvalCount    int    `json:"prompt_eval_count,omitempty"`
	PromptEvalDuration int64  `json:"prompt_eval_duration,omitempty"`
}

// ShowRequest represents the request body for /api/show
type ShowRequest struct {
	Name string `json:"name"`
}

// ShowResponse represents the response from /api/show
type ShowResponse struct {
	License    string                 `json:"license"`
	Modelfile  string                 `json:"modelfile"`
	Parameters string                 `json:"parameters"`
	Template   string                 `json:"template"`
	System     string                 `json:"system"`
	Details    map[string]interface{} `json:"details"`
	ModelInfo  map[string]interface{} `json:"model_info"`
}

func (c *OllamaClient) Show(modelName string) (*ShowResponse, error) {
	url := fmt.Sprintf("%s/api/show", c.host)
	reqBody := ShowRequest{Name: modelName}
	jsonBody, _ := json.Marshal(reqBody)

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonBody))
	if err != nil {
		return nil, err
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API call failed with status: %s", resp.Status)
	}

	var showResp ShowResponse
	if err := json.NewDecoder(resp.Body).Decode(&showResp); err != nil {
		return nil, err
	}

	return &showResp, nil
}

// GetContextLimit fetches the maximum context length from the model's metadata.
func (c *OllamaClient) GetContextLimit(modelName string) (int, error) {
	resp, err := c.Show(modelName)
	if err != nil {
		return 4096, err // Safe default on error
	}

	// Inspect ModelInfo (GGUF Metadata)
	// Different architectures use different keys.
	keysToCheck := []string{
		"llama.context_length",
		"context_length",
		"qwen.context_length",
		"phi3.context_length",
		"qwen2.context_length",
		"command-r.context_length",
		"gemma2.context_length",
		"gemma3.context_length",
		"glm4moelite.context_length",
		"nomic-bert.context_length",
	}

	for _, key := range keysToCheck {
		if val, ok := resp.ModelInfo[key]; ok {
			// JSON unmarshaling often makes numbers float64
			if v, ok := val.(float64); ok {
				return int(v), nil
			}
			if v, ok := val.(int); ok {
				return v, nil
			}
		}
	}

	// Fallback: scan all keys for any ending in .context_length or _context_length
	// Handles future or uncommon model architectures not in the explicit list above.
	for key, val := range resp.ModelInfo {
		if strings.HasSuffix(key, ".context_length") || strings.HasSuffix(key, "_context_length") {
			if v, ok := val.(float64); ok && v > 0 {
				return int(v), nil
			}
		}
	}

	return 4096, nil // Default safe fallback
}

func (c *OllamaClient) streamResponse(p *tea.Program, opts GenerateOptions) tea.Cmd {
	return func() tea.Msg {
		url := fmt.Sprintf("%s/api/generate", c.BaseURL)
		reqBody := GenerateRequest{
			Model:     opts.Model,
			Prompt:    opts.Prompt,
			Context:   opts.Context,
			Stream:    true,
			Format:    opts.Format,
			Images:    opts.Images,
			System:    opts.System,
			Options:   opts.Options,
			KeepAlive: opts.KeepAlive,
		}
		jsonData, err := json.Marshal(reqBody)
		if err != nil {
			return errorMsg{err: err}
		}

		resp, err := c.HTTPClient.Post(url, "application/json", bytes.NewBuffer(jsonData))
		if err != nil {
			return errorMsg{err: err}
		}

		if resp.StatusCode != http.StatusOK {
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			// Try to parse JSON error
			var errResp struct {
				Error string `json:"error"`
			}
			if json.Unmarshal(body, &errResp) == nil && errResp.Error != "" {
				return errorMsg{err: fmt.Errorf("ollama error: %s", errResp.Error)}
			}
			return errorMsg{err: fmt.Errorf("server error %d: %s", resp.StatusCode, string(body))}
		}

		go func() {
			defer resp.Body.Close()
			reader := bufio.NewReader(resp.Body)

			for {
				line, err := reader.ReadBytes('\n')
				if err != nil {
					if err == io.EOF {
						break
					}
					if p != nil {
						p.Send(errorMsg{err: err})
					}
					return
				}

				var genResp GenerateResponse
				if err := json.Unmarshal(line, &genResp); err != nil {
					continue
				}

				if p != nil && genResp.Response != "" {
					p.Send(responseChunkMsg(genResp.Response))
				}

				if genResp.Done {
					if p != nil {
						stats := ResponseStats{
							EvalCount:          genResp.EvalCount,
							EvalDuration:       genResp.EvalDuration,
							PromptEvalCount:    genResp.PromptEvalCount,
							PromptEvalDuration: genResp.PromptEvalDuration,
						}
						p.Send(streamDoneMsg{context: genResp.Context, stats: stats})
					}
					return
				}
			}
		}()

		return nil
	}
}

func (c *OllamaClient) streamRawResponse(opts GenerateOptions, out io.Writer) error {
	url := fmt.Sprintf("%s/api/generate", c.BaseURL)
	reqBody := GenerateRequest{
		Model:     opts.Model,
		Prompt:    opts.Prompt,
		Context:   opts.Context,
		Stream:    true,
		Format:    opts.Format,
		Images:    opts.Images,
		System:    opts.System,
		Options:   opts.Options,
		KeepAlive: opts.KeepAlive,
	}
	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return err
	}

	resp, err := c.HTTPClient.Post(url, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server error: %s", resp.Status)
	}

	reader := bufio.NewReader(resp.Body)
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			if err == io.EOF {
				break
			}
			return err
		}

		var genResp GenerateResponse
		if err := json.Unmarshal(line, &genResp); err != nil {
			continue
		}

		if genResp.Response != "" {
			fmt.Fprint(out, genResp.Response)
		}

		if genResp.Done {
			break
		}
	}
	return nil
}

func buildPrompt(argPrompt, stdinPrompt, filesPrompt string) string {
	var parts []string
	if filesPrompt != "" {
		parts = append(parts, filesPrompt)
	}
	if stdinPrompt != "" {
		parts = append(parts, stdinPrompt)
	}
	if argPrompt != "" {
		parts = append(parts, argPrompt)
	}
	return strings.Join(parts, "\n\n")
}

func loadImages(paths []string) ([]string, error) {
	var images []string
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("failed to read image %s: %w", p, err)
		}
		encoded := base64.StdEncoding.EncodeToString(data)
		images = append(images, encoded)
	}
	return images, nil
}
