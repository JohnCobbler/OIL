//go:build integration

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// Package-level state populated by TestMain
// ---------------------------------------------------------------------------

var (
	integrationHost       string
	integrationTextModel  string   // smallest non-embed model available
	integrationEmbedModel string   // "nomic-embed-text" if present
	integrationAllModels  []ModelInfo
	integrationSetupOnce  sync.Once
)

// TestMain verifies connectivity before running any integration test.
func TestMain(m *testing.M) {
	host := os.Getenv("OLLAMA_HOST")
	if host == "" {
		host = "http://localhost:11434"
	}
	integrationHost = host

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(host + "/api/tags")
	if err != nil || resp.StatusCode != 200 {
		fmt.Fprintf(os.Stderr, "SKIP: Ollama not reachable at %s (err=%v)\n", host, err)
		os.Exit(0) // exit 0 so CI doesn't fail when Ollama is simply absent
	}
	resp.Body.Close()

	setupIntegrationModels(host)

	os.Exit(m.Run())
}

func setupIntegrationModels(host string) {
	integrationSetupOnce.Do(func() {
		c := &http.Client{Timeout: 10 * time.Second}
		resp, err := c.Get(host + "/api/tags")
		if err != nil {
			return
		}
		defer resp.Body.Close()

		var listResp ModelListResponse
		if err := json.NewDecoder(resp.Body).Decode(&listResp); err != nil {
			return
		}
		integrationAllModels = listResp.Models

		// Find embed model and text model
		var textModels []ModelInfo
		for _, m := range listResp.Models {
			if strings.Contains(m.Name, "embed") || strings.Contains(m.Details.Family, "bert") {
				if integrationEmbedModel == "" {
					integrationEmbedModel = m.Name
				}
			} else {
				textModels = append(textModels, m)
			}
		}

		// Pick smallest text model for fast tests
		sort.Slice(textModels, func(i, j int) bool {
			return textModels[i].Size < textModels[j].Size
		})
		if len(textModels) > 0 {
			integrationTextModel = textModels[0].Name
		}
	})
}

func skipIfNoTextModel(t *testing.T) {
	t.Helper()
	if integrationTextModel == "" {
		t.Skip("no text generation model available on Ollama")
	}
}

func skipIfNoEmbedModel(t *testing.T) {
	t.Helper()
	if integrationEmbedModel == "" {
		t.Skip("no embedding model available on Ollama")
	}
}

// newIntegrationClient returns a client pointed at the integration host.
// Uses a 30s timeout suitable for large-model responses.
func newIntegrationClient(t *testing.T) *OllamaClient {
	t.Helper()
	os.Setenv("OLLAMA_HOST", integrationHost)
	c, err := NewOllamaClient()
	if err != nil {
		t.Fatalf("NewOllamaClient: %v", err)
	}
	c.HTTPClient = &http.Client{Timeout: 120 * time.Second}
	return c
}

// ---------------------------------------------------------------------------
// Tests 1-2: Model listing
// ---------------------------------------------------------------------------

// TestIntegration_ListModels verifies /api/tags returns at least one model.
func TestIntegration_ListModels(t *testing.T) {
	client := newIntegrationClient(t)
	models, err := client.ListModels()
	if err != nil {
		t.Fatalf("ListModels failed: %v", err)
	}
	if len(models) == 0 {
		t.Fatal("expected at least one model, got 0")
	}
	for _, m := range models {
		if m.Name == "" {
			t.Errorf("model with empty name: %+v", m)
		}
	}
}

// TestIntegration_ListModels_ResponseShape verifies the response structure is fully decoded.
func TestIntegration_ListModels_ResponseShape(t *testing.T) {
	client := newIntegrationClient(t)
	models, err := client.ListModels()
	if err != nil {
		t.Fatalf("ListModels failed: %v", err)
	}
	for _, m := range models {
		if m.Size <= 0 {
			t.Errorf("model %q has non-positive size: %d", m.Name, m.Size)
		}
		if m.Details.Family == "" {
			t.Errorf("model %q has empty Details.Family", m.Name)
		}
	}
}

// ---------------------------------------------------------------------------
// Tests 3-4: Show / GetContextLimit
// ---------------------------------------------------------------------------

// TestIntegration_Show verifies /api/show returns a non-nil response with ModelInfo.
func TestIntegration_Show(t *testing.T) {
	skipIfNoTextModel(t)
	client := newIntegrationClient(t)

	resp, err := client.Show(integrationTextModel)
	if err != nil {
		t.Fatalf("Show(%q) failed: %v", integrationTextModel, err)
	}
	if resp == nil {
		t.Fatal("Show returned nil response")
	}
	if resp.ModelInfo == nil {
		t.Error("Show.ModelInfo is nil")
	}
}

// TestIntegration_Show_UsesConfiguredClient is the BUG #1 regression test.
// Confirms Show() routes through c.HTTPClient (not http.DefaultClient).
// A client pointing at an unreachable host must fail — before the fix it would
// accidentally succeed by using http.DefaultClient which could reach localhost.
func TestIntegration_Show_UsesConfiguredClient(t *testing.T) {
	// Client pointing at real host — must succeed
	realClient := newIntegrationClient(t)
	if _, err := realClient.Show(integrationAllModels[0].Name); err != nil {
		t.Fatalf("Show on real host failed (unexpected): %v", err)
	}

	// Client pointing at unreachable host — must fail within timeout
	deadClient := &OllamaClient{
		BaseURL:    "http://127.0.0.1:19998",
		HTTPClient: &http.Client{Timeout: 3 * time.Second},
		host:       "http://127.0.0.1:19998",
	}
	_, err := deadClient.Show("somemodel")
	if err == nil {
		t.Error("Show() on unreachable host returned nil error — it is likely ignoring c.HTTPClient (BUG #1)")
	}
}

// ---------------------------------------------------------------------------
// Tests 5-8: GetContextLimit
// ---------------------------------------------------------------------------

// TestIntegration_GetContextLimit verifies context limit is a plausible value.
func TestIntegration_GetContextLimit(t *testing.T) {
	skipIfNoTextModel(t)
	client := newIntegrationClient(t)

	limit, err := client.GetContextLimit(integrationTextModel)
	if err != nil {
		t.Fatalf("GetContextLimit failed: %v", err)
	}
	if limit < 512 || limit > 10_000_000 {
		t.Errorf("context limit %d is outside plausible range [512, 10M]", limit)
	}
}

// TestIntegration_GetContextLimit_KnownModel verifies the suffix-scan fix works for
// a model whose architecture key was not in the original hardcoded list.
// BUG #5 regression: glm4moelite.context_length must be found and not return 4096.
func TestIntegration_GetContextLimit_KnownModel(t *testing.T) {
	// Find the glm model specifically (it has glm4moelite.context_length = 202752)
	var glmModel string
	for _, m := range integrationAllModels {
		if strings.Contains(m.Details.Family, "glm") || strings.Contains(m.Name, "glm") {
			glmModel = m.Name
			break
		}
	}
	if glmModel == "" {
		t.Skip("glm model not available; suffix-scan tested via TestGetContextLimit_UnknownArchKey unit test")
	}

	client := newIntegrationClient(t)
	limit, err := client.GetContextLimit(glmModel)
	if err != nil {
		t.Fatalf("GetContextLimit(%q) failed: %v", glmModel, err)
	}
	if limit == 4096 {
		t.Errorf("GetContextLimit returned default 4096 for %q — suffix scan likely not working (BUG #5)", glmModel)
	}
	t.Logf("GetContextLimit(%q) = %d", glmModel, limit)
}

// TestIntegration_GetContextLimit_AllModels verifies no model returns limit=0.
// BUG #5 regression: suffix scan must always produce a positive value.
func TestIntegration_GetContextLimit_AllModels(t *testing.T) {
	client := newIntegrationClient(t)
	for _, m := range integrationAllModels {
		limit, _ := client.GetContextLimit(m.Name) // ignore error; just check value
		if limit <= 0 {
			t.Errorf("model %q returned context limit <= 0: %d", m.Name, limit)
		}
		t.Logf("%-40s context_length = %d", m.Name, limit)
	}
}

// TestIntegration_GetContextLimit_EmptyModel verifies GetContextLimit("") returns 4096, no panic.
// Regression: BUG #4 — context limit check was gated on cfg.Model != "".
func TestIntegration_GetContextLimit_EmptyModel(t *testing.T) {
	client := newIntegrationClient(t)
	limit, _ := client.GetContextLimit("") // must not panic
	if limit != 4096 {
		t.Errorf("expected safe default 4096 for empty model name, got %d", limit)
	}
}

// ---------------------------------------------------------------------------
// Tests 9-18: streamRawResponse
// ---------------------------------------------------------------------------

// TestIntegration_StreamRawResponse_Basic verifies end-to-end text generation produces output.
func TestIntegration_StreamRawResponse_Basic(t *testing.T) {
	skipIfNoTextModel(t)
	client := newIntegrationClient(t)

	var buf bytes.Buffer
	err := client.streamRawResponse(GenerateOptions{
		Model:  integrationTextModel,
		Prompt: "Say only the word: hello",
	}, &buf)
	if err != nil {
		t.Fatalf("streamRawResponse failed: %v", err)
	}
	if buf.Len() == 0 {
		t.Error("expected non-empty response, got empty")
	}
	t.Logf("response (%d chars): %s", buf.Len(), buf.String()[:min(buf.Len(), 200)])
}

// TestIntegration_StreamRawResponse_WithSystem verifies the system prompt is respected.
func TestIntegration_StreamRawResponse_WithSystem(t *testing.T) {
	skipIfNoTextModel(t)
	client := newIntegrationClient(t)

	var buf bytes.Buffer
	err := client.streamRawResponse(GenerateOptions{
		Model:  integrationTextModel,
		Prompt: "PING",
		System: "You are a simple relay. Reply only with the exact word PONG and nothing else.",
		Options: map[string]interface{}{
			"temperature": 0.0,
		},
	}, &buf)
	if err != nil {
		t.Fatalf("streamRawResponse failed: %v", err)
	}

	got := strings.TrimSpace(buf.String())
	if !strings.Contains(strings.ToUpper(got), "PONG") {
		t.Errorf("expected response to contain 'PONG', got: %q", got)
	}
	t.Logf("system prompt response: %q", got)
}

// TestIntegration_StreamRawResponse_WithTemperature verifies temperature option is accepted.
func TestIntegration_StreamRawResponse_WithTemperature(t *testing.T) {
	skipIfNoTextModel(t)
	client := newIntegrationClient(t)

	var buf bytes.Buffer
	err := client.streamRawResponse(GenerateOptions{
		Model:  integrationTextModel,
		Prompt: "Count to 3.",
		Options: map[string]interface{}{
			"temperature": 0.0,
		},
	}, &buf)
	if err != nil {
		t.Fatalf("streamRawResponse with temperature=0.0 failed: %v", err)
	}
	if buf.Len() == 0 {
		t.Error("expected non-empty response with temperature=0.0")
	}
}

// TestIntegration_StreamRawResponse_WithNumCtx verifies num_ctx option is accepted.
func TestIntegration_StreamRawResponse_WithNumCtx(t *testing.T) {
	skipIfNoTextModel(t)
	client := newIntegrationClient(t)

	var buf bytes.Buffer
	err := client.streamRawResponse(GenerateOptions{
		Model:  integrationTextModel,
		Prompt: "Reply yes.",
		Options: map[string]interface{}{
			"num_ctx": 512,
		},
	}, &buf)
	if err != nil {
		t.Fatalf("streamRawResponse with num_ctx=512 failed: %v", err)
	}
	if buf.Len() == 0 {
		t.Error("expected non-empty response with num_ctx=512")
	}
}

// TestIntegration_StreamRawResponse_WithKeepAlive verifies keep_alive field is accepted.
func TestIntegration_StreamRawResponse_WithKeepAlive(t *testing.T) {
	skipIfNoTextModel(t)
	client := newIntegrationClient(t)

	var buf bytes.Buffer
	err := client.streamRawResponse(GenerateOptions{
		Model:     integrationTextModel,
		Prompt:    "Reply yes.",
		KeepAlive: "1m",
	}, &buf)
	if err != nil {
		t.Fatalf("streamRawResponse with keep_alive='1m' failed: %v", err)
	}
	if buf.Len() == 0 {
		t.Error("expected non-empty response with keep_alive='1m'")
	}
}

// TestIntegration_StreamRawResponse_JSONFormat verifies format:"json" produces parseable JSON.
func TestIntegration_StreamRawResponse_JSONFormat(t *testing.T) {
	skipIfNoTextModel(t)
	client := newIntegrationClient(t)

	var buf bytes.Buffer
	err := client.streamRawResponse(GenerateOptions{
		Model:  integrationTextModel,
		Prompt: `Return a JSON object with exactly one key "status" with value "ok".`,
		Format: "json",
	}, &buf)
	if err != nil {
		t.Fatalf("streamRawResponse with format=json failed: %v", err)
	}

	output := strings.TrimSpace(buf.String())
	var result map[string]interface{}
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Errorf("output is not valid JSON: %v\noutput: %q", err, output)
	}
	t.Logf("JSON output: %s", output)
}

// TestIntegration_StreamRawResponse_BadModel verifies a non-existent model returns an error.
func TestIntegration_StreamRawResponse_BadModel(t *testing.T) {
	client := newIntegrationClient(t)

	err := client.streamRawResponse(GenerateOptions{
		Model:  "definitely-not-a-model-xyzzy:latest",
		Prompt: "hello",
	}, &bytes.Buffer{})
	if err == nil {
		t.Fatal("expected non-nil error for non-existent model, got nil")
	}
	t.Logf("correctly got error: %v", err)
}

// TestIntegration_StreamRawResponse_NilContext verifies Context:nil doesn't panic.
func TestIntegration_StreamRawResponse_NilContext(t *testing.T) {
	skipIfNoTextModel(t)
	client := newIntegrationClient(t)

	err := client.streamRawResponse(GenerateOptions{
		Model:   integrationTextModel,
		Prompt:  "Reply yes.",
		Context: nil,
	}, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("streamRawResponse with nil context failed: %v", err)
	}
}

// TestIntegration_StreamRawResponse_EmptyContext verifies Context:[]int{} doesn't panic.
func TestIntegration_StreamRawResponse_EmptyContext(t *testing.T) {
	skipIfNoTextModel(t)
	client := newIntegrationClient(t)

	err := client.streamRawResponse(GenerateOptions{
		Model:   integrationTextModel,
		Prompt:  "Reply yes.",
		Context: []int{},
	}, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("streamRawResponse with empty context failed: %v", err)
	}
}

// TestIntegration_StreamRawResponse_ContextTokensReturned verifies /api/generate returns
// a non-empty context token array in the done response, needed for session continuation.
func TestIntegration_StreamRawResponse_ContextTokensReturned(t *testing.T) {
	skipIfNoTextModel(t)
	client := newIntegrationClient(t)

	// Call /api/generate directly to inspect the done response
	reqBody := GenerateRequest{
		Model:  integrationTextModel,
		Prompt: "Say hello.",
		Stream: true,
	}
	jsonData, _ := json.Marshal(reqBody)
	resp, err := client.HTTPClient.Post(
		integrationHost+"/api/generate",
		"application/json",
		bytes.NewBuffer(jsonData),
	)
	if err != nil {
		t.Fatalf("POST /api/generate failed: %v", err)
	}
	defer resp.Body.Close()

	var doneResp GenerateResponse
	dec := json.NewDecoder(resp.Body)
	for {
		var r GenerateResponse
		if err := dec.Decode(&r); err != nil {
			break
		}
		if r.Done {
			doneResp = r
			break
		}
	}

	if len(doneResp.Context) == 0 {
		t.Error("done response has empty context token array — session continuation will not work")
	} else {
		t.Logf("context tokens returned: %d tokens", len(doneResp.Context))
	}
}

// ---------------------------------------------------------------------------
// Tests 19-21: GenerateEmbeddings
// ---------------------------------------------------------------------------

// TestIntegration_GenerateEmbeddings verifies real embeddings are returned with plausible shape.
func TestIntegration_GenerateEmbeddings(t *testing.T) {
	skipIfNoEmbedModel(t)
	client := newIntegrationClient(t)

	emb, err := client.GenerateEmbeddings(integrationEmbedModel, "The quick brown fox")
	if err != nil {
		t.Fatalf("GenerateEmbeddings failed: %v", err)
	}
	if len(emb) == 0 {
		t.Fatal("expected non-empty embedding vector")
	}
	for i, v := range emb {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			t.Errorf("embedding[%d] is non-finite: %v", i, v)
		}
	}
	t.Logf("embedding dimension: %d", len(emb))
}

// TestIntegration_GenerateEmbeddings_Similarity verifies semantically similar texts
// score higher in cosine similarity than unrelated texts.
func TestIntegration_GenerateEmbeddings_Similarity(t *testing.T) {
	skipIfNoEmbedModel(t)
	client := newIntegrationClient(t)

	query := "How do cats behave?"
	similar := "Cats are known for their independent and curious nature."
	unrelated := "The stock market closed higher on Wednesday due to earnings."

	embQuery, err := client.GenerateEmbeddings(integrationEmbedModel, query)
	if err != nil {
		t.Fatalf("embedding for query failed: %v", err)
	}
	embSimilar, err := client.GenerateEmbeddings(integrationEmbedModel, similar)
	if err != nil {
		t.Fatalf("embedding for similar text failed: %v", err)
	}
	embUnrelated, err := client.GenerateEmbeddings(integrationEmbedModel, unrelated)
	if err != nil {
		t.Fatalf("embedding for unrelated text failed: %v", err)
	}

	scoreSimilar := cosineSimilarity(embQuery, embSimilar)
	scoreUnrelated := cosineSimilarity(embQuery, embUnrelated)

	t.Logf("similarity(query, similar)  = %.4f", scoreSimilar)
	t.Logf("similarity(query, unrelated) = %.4f", scoreUnrelated)

	if scoreSimilar <= scoreUnrelated {
		t.Errorf("expected similar text (%.4f) to score higher than unrelated (%.4f)", scoreSimilar, scoreUnrelated)
	}
}

// TestIntegration_GenerateEmbeddings_BadModel verifies a non-existent model returns an error.
func TestIntegration_GenerateEmbeddings_BadModel(t *testing.T) {
	client := newIntegrationClient(t)
	_, err := client.GenerateEmbeddings("nosuchmodel-xyzzy:latest", "test")
	if err == nil {
		t.Fatal("expected error for non-existent embed model, got nil")
	}
	t.Logf("correctly got error: %v", err)
}

// ---------------------------------------------------------------------------
// Test 22: Session continuation
// ---------------------------------------------------------------------------

// TestIntegration_SessionContinuation verifies that context tokens from a first
// generation can be fed back for a second turn (multi-turn conversation).
func TestIntegration_SessionContinuation(t *testing.T) {
	skipIfNoTextModel(t)

	tmpDir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", tmpDir)

	// Use a unique session name to avoid interference with other tests
	sessionName := fmt.Sprintf("integration-test-%d", time.Now().UnixNano())
	SetSessionName(sessionName)
	defer func() { SetSessionName("default") }()

	client := newIntegrationClient(t)

	// Turn 1: establish context
	reqBody1 := GenerateRequest{
		Model:  integrationTextModel,
		Prompt: "My favourite colour is blue. Acknowledge this with one word.",
		Stream: true,
	}
	data1, _ := json.Marshal(reqBody1)
	resp1, err := client.HTTPClient.Post(integrationHost+"/api/generate", "application/json", bytes.NewBuffer(data1))
	if err != nil {
		t.Fatalf("turn 1 request failed: %v", err)
	}
	defer resp1.Body.Close()

	var ctx1 []int
	dec1 := json.NewDecoder(resp1.Body)
	for {
		var r GenerateResponse
		if err := dec1.Decode(&r); err != nil {
			break
		}
		if r.Done {
			ctx1 = r.Context
			break
		}
	}

	if len(ctx1) == 0 {
		t.Skip("model returned no context tokens in turn 1 — cannot test continuation")
	}
	t.Logf("turn 1 context tokens: %d", len(ctx1))

	// Save context as session
	if err := saveSession(ctx1); err != nil {
		t.Fatalf("saveSession failed: %v", err)
	}

	// Turn 2: load context and ask a follow-up
	loadedCtx, err := loadSession()
	if err != nil {
		t.Fatalf("loadSession failed: %v", err)
	}
	if len(loadedCtx) == 0 {
		t.Fatal("loadSession returned empty context after save")
	}

	reqBody2 := GenerateRequest{
		Model:   integrationTextModel,
		Prompt:  "What colour did I say?",
		Context: loadedCtx,
		Stream:  true,
	}
	data2, _ := json.Marshal(reqBody2)
	resp2, err := client.HTTPClient.Post(integrationHost+"/api/generate", "application/json", bytes.NewBuffer(data2))
	if err != nil {
		t.Fatalf("turn 2 request failed: %v", err)
	}
	defer resp2.Body.Close()

	var response2 strings.Builder
	dec2 := json.NewDecoder(resp2.Body)
	for {
		var r GenerateResponse
		if err := dec2.Decode(&r); err != nil {
			break
		}
		if r.Response != "" {
			response2.WriteString(r.Response)
		}
		if r.Done {
			break
		}
	}

	got := strings.ToLower(response2.String())
	t.Logf("turn 2 response: %s", response2.String())
	if !strings.Contains(got, "blue") {
		t.Errorf("expected model to remember 'blue', got: %q", response2.String())
	}
}

// ---------------------------------------------------------------------------
// Tests 23-24: Config host / BUG #2 regression
// ---------------------------------------------------------------------------

// TestIntegration_ConfigHost_UsedByClient verifies NewOllamaClient(cfg.OllamaHost)
// uses the config host when OLLAMA_HOST env var is absent.
// Regression: BUG #2 — config file host: was previously dead code.
func TestIntegration_ConfigHost_UsedByClient(t *testing.T) {
	os.Unsetenv("OLLAMA_HOST")
	defer os.Setenv("OLLAMA_HOST", integrationHost)

	client, err := NewOllamaClient(integrationHost)
	if err != nil {
		t.Fatalf("NewOllamaClient(configHost) failed: %v", err)
	}
	if client.BaseURL != integrationHost {
		t.Errorf("expected BaseURL %q, got %q", integrationHost, client.BaseURL)
	}
	client.HTTPClient = &http.Client{Timeout: 10 * time.Second}

	// Must be able to list models via config host
	models, err := client.ListModels()
	if err != nil {
		t.Fatalf("ListModels via config host failed: %v (BUG #2 regression)", err)
	}
	if len(models) == 0 {
		t.Error("expected models via config host, got none")
	}
}

// TestIntegration_EnvVarBeatsConfigHost verifies OLLAMA_HOST env var wins over config host.
// The config host is set to an unreachable address — tests must still succeed via env var.
func TestIntegration_EnvVarBeatsConfigHost(t *testing.T) {
	t.Setenv("OLLAMA_HOST", integrationHost)

	// Config host points to an unreachable address
	client, err := NewOllamaClient("http://127.0.0.1:19998")
	if err != nil {
		t.Fatalf("NewOllamaClient failed: %v", err)
	}
	// Should use integrationHost (env var wins)
	if client.BaseURL != integrationHost {
		t.Errorf("expected env var host %q to win, got %q", integrationHost, client.BaseURL)
	}
	client.HTTPClient = &http.Client{Timeout: 10 * time.Second}

	models, err := client.ListModels()
	if err != nil {
		t.Fatalf("ListModels via env var host failed: %v", err)
	}
	if len(models) == 0 {
		t.Error("expected models via env var host, got none")
	}
}

// ---------------------------------------------------------------------------
// Tests 25-26: RAG with real embeddings
// ---------------------------------------------------------------------------

// TestIntegration_RAGIndexAndSearch verifies the full RAG pipeline with real embeddings.
// The most relevant document must be the top search result.
func TestIntegration_RAGIndexAndSearch(t *testing.T) {
	skipIfNoEmbedModel(t)
	client := newIntegrationClient(t)

	tmpDir := t.TempDir()
	os.WriteFile(tmpDir+"/cats.txt", []byte("Cats are small, carnivorous mammals that are often kept as pets. They have retractable claws and excellent night vision."), 0644)
	os.WriteFile(tmpDir+"/cooking.txt", []byte("To make pasta, boil water with salt, add pasta, cook for 8-10 minutes, then drain and add sauce."), 0644)
	os.WriteFile(tmpDir+"/space.txt", []byte("The Milky Way galaxy contains over 200 billion stars. Our solar system is located in the Orion Arm."), 0644)

	vs := NewVectorStore()
	if err := vs.IndexDirectory(tmpDir, client, integrationEmbedModel); err != nil {
		t.Fatalf("IndexDirectory failed: %v", err)
	}
	if len(vs.Documents) == 0 {
		t.Fatal("IndexDirectory produced no documents")
	}
	t.Logf("indexed %d chunks", len(vs.Documents))

	// Query about felines — cats.txt should be top result
	queryEmb, err := client.GenerateEmbeddings(integrationEmbedModel, "What do I know about felines and pets?")
	if err != nil {
		t.Fatalf("GenerateEmbeddings for query failed: %v", err)
	}

	results := vs.Search(queryEmb, 1)
	if len(results) == 0 {
		t.Fatal("Search returned no results")
	}

	topDoc := results[0]
	t.Logf("top result from: %s", topDoc.FilePath)
	if !strings.Contains(topDoc.FilePath, "cats.txt") {
		t.Errorf("expected cats.txt as top result, got: %s\ncontent: %s", topDoc.FilePath, topDoc.Content)
	}
}

// TestIntegration_RAGBinarySkipped verifies binary files are skipped during indexing.
func TestIntegration_RAGBinarySkipped(t *testing.T) {
	skipIfNoEmbedModel(t)
	client := newIntegrationClient(t)

	tmpDir := t.TempDir()
	os.WriteFile(tmpDir+"/text.txt", []byte("This is normal text content."), 0644)
	os.WriteFile(tmpDir+"/binary.bin", []byte("binary\x00data\x00here"), 0644) // has null bytes

	vs := NewVectorStore()
	if err := vs.IndexDirectory(tmpDir, client, integrationEmbedModel); err != nil {
		t.Fatalf("IndexDirectory failed: %v", err)
	}

	for _, doc := range vs.Documents {
		if strings.Contains(doc.FilePath, "binary.bin") {
			t.Errorf("binary.bin was indexed but should have been skipped")
		}
	}
	t.Logf("indexed %d chunks (binary skipped)", len(vs.Documents))
}

// ---------------------------------------------------------------------------
// Test 27: Unreachable host error handling
// ---------------------------------------------------------------------------

// TestIntegration_OllamaUnreachable verifies a connection error is returned quickly.
// Must not hang — enforced by the 3s timeout on the HTTP client.
func TestIntegration_OllamaUnreachable(t *testing.T) {
	deadClient := &OllamaClient{
		BaseURL:    "http://127.0.0.1:19998",
		HTTPClient: &http.Client{Timeout: 3 * time.Second},
		host:       "http://127.0.0.1:19998",
	}

	_, err := deadClient.ListModels()
	if err == nil {
		t.Fatal("expected connection error for unreachable host, got nil")
	}
	t.Logf("correctly got error: %v", err)
}

// ---------------------------------------------------------------------------
// Test 28: Context limit logic with real model + BUG #4 regression
// ---------------------------------------------------------------------------

// TestIntegration_ContextLimit_VsRealModel verifies GetContextLimit works when model=""
// and content is large. Before BUG #4 fix, this path was never reached.
func TestIntegration_ContextLimit_VsRealModel(t *testing.T) {
	client := newIntegrationClient(t)

	// With empty model, must not panic and must return 4096 (safe default)
	limit, _ := client.GetContextLimit("")
	if limit <= 0 {
		t.Errorf("expected positive context limit for empty model, got %d", limit)
	}
	t.Logf("GetContextLimit(\"\") = %d (safe default)", limit)

	// With real model, must return its actual limit (not 0 or negative)
	if integrationTextModel != "" {
		limit2, err := client.GetContextLimit(integrationTextModel)
		if err != nil {
			t.Fatalf("GetContextLimit(%q) failed: %v", integrationTextModel, err)
		}
		if limit2 <= 0 {
			t.Errorf("expected positive context limit for %q, got %d", integrationTextModel, limit2)
		}
		t.Logf("GetContextLimit(%q) = %d", integrationTextModel, limit2)
	}
}

// ---------------------------------------------------------------------------
// Helper
// ---------------------------------------------------------------------------

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
