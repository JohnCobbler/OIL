package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestIsBinary_EmptyFile verifies an empty file is not considered binary.
func TestIsBinary_EmptyFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "empty.txt")
	os.WriteFile(f, []byte{}, 0644)
	bin, err := isBinary(f)
	if err != nil {
		t.Fatalf("isBinary failed: %v", err)
	}
	if bin {
		t.Error("empty file should not be binary")
	}
}

// TestIsBinary_TextFile verifies a normal UTF-8 file is not considered binary.
func TestIsBinary_TextFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "text.txt")
	os.WriteFile(f, []byte("Hello, world!\nThis is a text file.\n"), 0644)
	bin, err := isBinary(f)
	if err != nil {
		t.Fatalf("isBinary failed: %v", err)
	}
	if bin {
		t.Error("text file should not be binary")
	}
}

// TestIsBinary_NullByte verifies a file with a null byte is considered binary.
func TestIsBinary_NullByte(t *testing.T) {
	f := filepath.Join(t.TempDir(), "binary.bin")
	os.WriteFile(f, []byte("text\x00more text"), 0644)
	bin, err := isBinary(f)
	if err != nil {
		t.Fatalf("isBinary failed: %v", err)
	}
	if !bin {
		t.Error("file with null byte should be binary")
	}
}

// TestGetDirectoryContext_NilInput verifies nil input returns empty string, no error.
func TestGetDirectoryContext_NilInput(t *testing.T) {
	ctx, err := getDirectoryContext(nil)
	if err != nil {
		t.Fatalf("getDirectoryContext(nil) returned error: %v", err)
	}
	if ctx != "" {
		t.Errorf("expected empty string for nil input, got %q", ctx)
	}
}

func TestGetDirectoryContext(t *testing.T) {
	// Create a temp directory structure
	rootDir := t.TempDir()

	// 1. Regular file
	err := os.WriteFile(filepath.Join(rootDir, "file1.txt"), []byte("content1"), 0644)
	if err != nil {
		t.Fatal(err)
	}

	// 2. Nested directory with file
	nestedDir := filepath.Join(rootDir, "subdir")
	err = os.Mkdir(nestedDir, 0755)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(filepath.Join(nestedDir, "file2.txt"), []byte("content2"), 0644)
	if err != nil {
		t.Fatal(err)
	}

	// 3. Hidden file
	err = os.WriteFile(filepath.Join(rootDir, ".hidden"), []byte("hidden"), 0644)
	if err != nil {
		t.Fatal(err)
	}

	// 4. Hidden directory
	hiddenDir := filepath.Join(rootDir, ".hiddenDir")
	err = os.Mkdir(hiddenDir, 0755)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(filepath.Join(hiddenDir, "visible_in_hidden.txt"), []byte("should not see me"), 0644)
	if err != nil {
		t.Fatal(err)
	}

	// 5. Binary file (contains null byte)
	err = os.WriteFile(filepath.Join(rootDir, "binary.bin"), []byte{0x00, 0x01, 0x02}, 0644)
	if err != nil {
		t.Fatal(err)
	}

	// Run walker
	ctx, err := getDirectoryContext([]string{rootDir})
	if err != nil {
		t.Fatalf("getDirectoryContext failed: %v", err)
	}

	// Checks
	if !strings.Contains(ctx, "content1") {
		t.Error("context missing file1.txt content")
	}
	if !strings.Contains(ctx, "content2") {
		t.Error("context missing file2.txt content")
	}

	// Check for hidden file
	// construct the path header that would be present if file was included
	hiddenHeader := fmt.Sprintf("--- %s ---", filepath.Join(rootDir, ".hidden"))
	if strings.Contains(ctx, hiddenHeader) {
		t.Error("context contains hidden file")
	}

	// Check for file in hidden directory
	hiddenDirFileHeader := fmt.Sprintf("--- %s ---", filepath.Join(hiddenDir, "visible_in_hidden.txt"))
	if strings.Contains(ctx, hiddenDirFileHeader) {
		t.Error("context contains file from hidden directory")
	}

	// Check for binary file
	binaryHeader := fmt.Sprintf("--- %s ---", filepath.Join(rootDir, "binary.bin"))
	if strings.Contains(ctx, binaryHeader) {
		t.Error("context contains binary file")
	}
}

func TestGetDirectoryContext_Limits(t *testing.T) {
	// Test file count limit
	rootDir := t.TempDir()

	// Create 55 files (limit is 50)
	for i := 0; i < 55; i++ {
		fname := filepath.Join(rootDir, fmt.Sprintf("f%d.txt", i))
		os.WriteFile(fname, []byte("a"), 0644)
	}

	ctx, err := getDirectoryContext([]string{rootDir})
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(ctx, "Context limit reached") {
		t.Error("expected limit reached message")
	}

	// Count occurrences of "---" which denotes a file header
	// Since file paths are absolute, and we are just checking if we processed roughly 50.
	// The exact count might vary depending on traversal order and when check happens,
	// but it should definitely be <= 50 (or maybe 51 if check is after processing? code checks before processing)
	// Code:
	// if fileCount >= maxContextFiles { return filepath.SkipAll }
	// process file... fileCount++
	// So it processes 50 files (0 to 49), then loop checks, next one sees 50 >= 50, stops.
	// So exactly 50 files should be in context.

	count := strings.Count(ctx, "--- "+rootDir)
	if count > 50 {
		t.Errorf("expected max 50 files, got %d", count)
	}
}

func TestGetDirectoryContext_SizeLimit(t *testing.T) {
	rootDir := t.TempDir()

	// Create a large file (60KB)
	os.WriteFile(filepath.Join(rootDir, "large1.txt"), bytes.Repeat([]byte("a"), 60*1024), 0644)
	// Create another large file (60KB) -> Total 120KB > 100KB
	os.WriteFile(filepath.Join(rootDir, "large2.txt"), bytes.Repeat([]byte("a"), 60*1024), 0644)

	ctx, err := getDirectoryContext([]string{rootDir})
	if err != nil {
		t.Fatal(err)
	}

	// Should contain only one file ideally, or stop before the second if total size exceeds?
	// Code:
	// if totalSize + int(info.Size()) > maxContextTotalSize { return filepath.SkipAll }
	// process file...
	// So first file: 0 + 60KB < 100KB. OK. totalSize = 60KB.
	// Second file: 60KB + 60KB = 120KB > 100KB. SkipAll.

	// So only 1 file should be present.

	if !strings.Contains(ctx, "Context limit reached") {
		t.Error("expected limit reached message")
	}

	count := strings.Count(ctx, "--- "+rootDir)
	if count != 1 {
		t.Errorf("expected 1 file, got %d", count)
	}
}
