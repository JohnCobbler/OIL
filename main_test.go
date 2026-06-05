package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// --- readFiles ---

func TestReadFiles(t *testing.T) {
	dir := t.TempDir()
	file1 := filepath.Join(dir, "file1.go")
	file2 := filepath.Join(dir, "file2.txt")
	os.WriteFile(file1, []byte("package main\nfunc main() {}"), 0644)
	os.WriteFile(file2, []byte("hello world"), 0644)

	content, err := readFiles([]string{file1, file2})
	if err != nil {
		t.Fatalf("readFiles failed: %v", err)
	}
	if !strings.Contains(content, "--- "+file1+" ---") {
		t.Error("expected file1 header in content")
	}
	if !strings.Contains(content, "package main") {
		t.Error("expected file1 content")
	}
	if !strings.Contains(content, "--- "+file2+" ---") {
		t.Error("expected file2 header in content")
	}
	if !strings.Contains(content, "hello world") {
		t.Error("expected file2 content")
	}
}

func TestReadFiles_Empty(t *testing.T) {
	content, err := readFiles([]string{})
	if err != nil {
		t.Fatalf("readFiles([]) failed: %v", err)
	}
	if content != "" {
		t.Errorf("expected empty content, got %q", content)
	}
}

func TestReadFiles_Nil(t *testing.T) {
	content, err := readFiles(nil)
	if err != nil {
		t.Fatalf("readFiles(nil) failed: %v", err)
	}
	if content != "" {
		t.Errorf("expected empty content for nil, got %q", content)
	}
}

func TestReadFiles_NonExistent(t *testing.T) {
	_, err := readFiles([]string{"/nonexistent/file.txt"})
	if err == nil {
		t.Fatal("expected error for non-existent file, got nil")
	}
	if !strings.Contains(err.Error(), "failed to read file") {
		t.Errorf("expected 'failed to read file' in error, got: %v", err)
	}
}

func TestReadFiles_HeaderFormat(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "test.txt")
	os.WriteFile(file, []byte("content"), 0644)

	content, err := readFiles([]string{file})
	if err != nil {
		t.Fatal(err)
	}
	expectedHeader := "\n\n--- " + file + " ---\n"
	if !strings.Contains(content, expectedHeader) {
		t.Errorf("expected header %q in content", expectedHeader)
	}
}

// --- getGitContext edge cases ---

func TestGetGitContext_NoChanges(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found")
	}
	dir := t.TempDir()
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)
	os.Chdir(dir)

	exec.Command("git", "init").Run()
	exec.Command("git", "config", "user.email", "test@example.com").Run()
	exec.Command("git", "config", "user.name", "Test").Run()
	os.WriteFile("test.txt", []byte("hello"), 0644)
	exec.Command("git", "add", "test.txt").Run()
	out, err := exec.Command("git", "commit", "-m", "initial").CombinedOutput()
	if err != nil {
		t.Skipf("git commit failed: %s", out)
	}

	_, err = getGitContext()
	if err == nil {
		t.Error("expected error when no git changes, got nil")
	}
}

func TestGetGitContext_OnlyUnstaged(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found")
	}
	dir := t.TempDir()
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)
	os.Chdir(dir)

	exec.Command("git", "init").Run()
	exec.Command("git", "config", "user.email", "test@example.com").Run()
	exec.Command("git", "config", "user.name", "Test").Run()
	os.WriteFile("test.txt", []byte("hello"), 0644)
	exec.Command("git", "add", ".").Run()
	out, err := exec.Command("git", "commit", "-m", "initial").CombinedOutput()
	if err != nil {
		t.Skipf("git commit failed: %s", out)
	}
	os.WriteFile("test.txt", []byte("modified"), 0644)

	ctx, err := getGitContext()
	if err != nil {
		t.Fatalf("getGitContext failed: %v", err)
	}
	if !strings.Contains(ctx, "--- git diff ---") {
		t.Error("expected '--- git diff ---' header")
	}
}

func TestGetGitContext_OnlyStaged(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found")
	}
	dir := t.TempDir()
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)
	os.Chdir(dir)

	exec.Command("git", "init").Run()
	exec.Command("git", "config", "user.email", "test@example.com").Run()
	exec.Command("git", "config", "user.name", "Test").Run()
	os.WriteFile("test.txt", []byte("hello"), 0644)
	exec.Command("git", "add", ".").Run()
	out, err := exec.Command("git", "commit", "-m", "initial").CombinedOutput()
	if err != nil {
		t.Skipf("git commit failed: %s", out)
	}
	os.WriteFile("new.txt", []byte("new file"), 0644)
	exec.Command("git", "add", "new.txt").Run()

	ctx, err := getGitContext()
	if err != nil {
		t.Fatalf("getGitContext failed: %v", err)
	}
	if !strings.Contains(ctx, "--- git diff --staged ---") {
		t.Error("expected '--- git diff --staged ---' header")
	}
}

func TestGetGitContext_NotAGitRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found")
	}
	dir := t.TempDir()
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)
	os.Chdir(dir)

	_, err := getGitContext()
	if err == nil {
		t.Error("expected error in non-git directory, got nil")
	}
}
