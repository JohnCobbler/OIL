package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGenerateEmbeddings(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/embeddings" {
			t.Errorf("expected path /api/embeddings, got %s", r.URL.Path)
		}
		var req EmbeddingRequest
		json.NewDecoder(r.Body).Decode(&req)
		if req.Prompt != "hello" {
			t.Errorf("expected prompt 'hello', got %s", req.Prompt)
		}

		resp := EmbeddingResponse{
			Embedding: []float64{0.1, 0.2, 0.3},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer ts.Close()

	client := &OllamaClient{
		BaseURL:    ts.URL,
		HTTPClient: ts.Client(),
	}

	emb, err := client.GenerateEmbeddings("model", "hello")
	if err != nil {
		t.Fatalf("GenerateEmbeddings failed: %v", err)
	}

	if len(emb) != 3 {
		t.Errorf("expected embedding length 3, got %d", len(emb))
	}
}
