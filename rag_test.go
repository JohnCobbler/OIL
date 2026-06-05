package main

import (
	"math"
	"testing"
)

// TestVectorStore_SearchEmptyStore verifies Search on an empty store returns empty, no panic.
func TestVectorStore_SearchEmptyStore(t *testing.T) {
	vs := NewVectorStore()
	results := vs.Search([]float64{1, 0, 0}, 5)
	if len(results) != 0 {
		t.Errorf("expected 0 results from empty store, got %d", len(results))
	}
}

// TestVectorStore_SearchFewerThanK verifies topK is clamped to number of available docs.
func TestVectorStore_SearchFewerThanK(t *testing.T) {
	vs := NewVectorStore()
	vs.Documents = []Document{
		{Content: "a", Embedding: []float64{1, 0}},
		{Content: "b", Embedding: []float64{0, 1}},
	}
	results := vs.Search([]float64{1, 0}, 5)
	if len(results) != 2 {
		t.Errorf("expected 2 results (clamped from topK=5), got %d", len(results))
	}
}

// TestCosineSimilarity_DifferentLengths verifies mismatched vector lengths return 0, not panic.
func TestCosineSimilarity_DifferentLengths(t *testing.T) {
	a := []float64{1, 0, 0}
	b := []float64{1, 0}
	score := cosineSimilarity(a, b)
	if score != 0 {
		t.Errorf("expected 0 for different length vectors, got %f", score)
	}
}

// TestCosineSimilarity_ZeroVector verifies a zero vector returns 0, not NaN or panic.
func TestCosineSimilarity_ZeroVector(t *testing.T) {
	zero := []float64{0, 0, 0}
	a := []float64{1, 0, 0}
	score := cosineSimilarity(a, zero)
	if score != 0 || math.IsNaN(score) {
		t.Errorf("expected 0 for zero vector, got %f", score)
	}
}

// TestChunkText_Empty verifies chunkText("") returns empty, no panic.
func TestChunkText_Empty(t *testing.T) {
	chunks := chunkText("")
	if len(chunks) != 0 {
		t.Errorf("expected 0 chunks for empty string, got %d", len(chunks))
	}
}

func TestChunkText(t *testing.T) {
	text := "This is a short paragraph.\n\nThis is another short paragraph."
	chunks := chunkText(text)
	if len(chunks) != 2 {
		t.Errorf("expected 2 chunks, got %d", len(chunks))
	}

	longText := ""
	for i := 0; i < 2000; i++ {
		longText += "a"
	}
	chunks = chunkText(longText)
	if len(chunks) < 2 {
		t.Errorf("expected splitting of long text, got %d chunks", len(chunks))
	}
}

func TestCosineSimilarity(t *testing.T) {
	a := []float64{1, 0, 0}
	b := []float64{1, 0, 0}
	score := cosineSimilarity(a, b)
	if math.Abs(score-1.0) > 1e-9 {
		t.Errorf("expected similarity 1.0, got %f", score)
	}

	c := []float64{0, 1, 0}
	score = cosineSimilarity(a, c)
	if math.Abs(score-0.0) > 1e-9 {
		t.Errorf("expected similarity 0.0, got %f", score)
	}
}
