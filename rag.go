package main

import (
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Document represents a chunk of text and its embedding.
type Document struct {
	Content   string
	Embedding []float64
	FilePath  string
}

// VectorStore holds the documents and performs search.
type VectorStore struct {
	Documents []Document
}

// NewVectorStore creates a new VectorStore.
func NewVectorStore() *VectorStore {
	return &VectorStore{
		Documents: []Document{},
	}
}

// AddDocument chunks the file content, generates embeddings, and adds them to the store.
func (vs *VectorStore) AddDocument(filePath string, content string, client *OllamaClient, model string) error {
	chunks := chunkText(content)
	for _, chunk := range chunks {
		embedding, err := client.GenerateEmbeddings(model, chunk)
		if err != nil {
			return fmt.Errorf("failed to generate embedding for chunk in %s: %w", filePath, err)
		}
		vs.Documents = append(vs.Documents, Document{
			Content:   chunk,
			Embedding: embedding,
			FilePath:  filePath,
		})
	}
	return nil
}

// chunkText splits text into paragraphs, then sub-chunks if too large.
func chunkText(text string) []string {
	const maxChunkSize = 1000
	const overlap = 100

	var chunks []string
	paragraphs := strings.Split(text, "\n\n")

	for _, p := range paragraphs {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}

		if len(p) <= maxChunkSize {
			chunks = append(chunks, p)
		} else {
			// Sub-chunk long paragraphs
			runes := []rune(p)
			for i := 0; i < len(runes); i += maxChunkSize - overlap {
				end := i + maxChunkSize
				if end > len(runes) {
					end = len(runes)
				}
				chunks = append(chunks, string(runes[i:end]))
				if end == len(runes) {
					break
				}
			}
		}
	}
	return chunks
}

// Search finds the top K most similar documents to the query embedding.
func (vs *VectorStore) Search(queryEmbedding []float64, topK int) []Document {
	type result struct {
		doc   Document
		score float64
	}

	var results []result
	for _, doc := range vs.Documents {
		score := cosineSimilarity(queryEmbedding, doc.Embedding)
		results = append(results, result{doc: doc, score: score})
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].score > results[j].score
	})

	if topK > len(results) {
		topK = len(results)
	}

	finalDocs := make([]Document, topK)
	for i := 0; i < topK; i++ {
		finalDocs[i] = results[i].doc
	}

	return finalDocs
}

func cosineSimilarity(a, b []float64) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}

	var dotProduct, normA, normB float64
	for i := 0; i < len(a); i++ {
		dotProduct += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}

	if normA == 0 || normB == 0 {
		return 0
	}

	return dotProduct / (math.Sqrt(normA) * math.Sqrt(normB))
}

// indexDirectory recursively walks the directory and indexes files.
func (vs *VectorStore) IndexDirectory(root string, client *OllamaClient, embedModel string) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // Skip errors
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && d.Name() != "." {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			return nil
		}

		// Check binary
		isBin, err := isBinary(path)
		if err != nil || isBin {
			return nil
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return nil
		}

		return vs.AddDocument(path, string(content), client, embedModel)
	})
}
