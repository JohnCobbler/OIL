package main

import (
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	maxContextFiles     = 50
	maxContextTotalSize = 100 * 1024 // 100KB
)

// getDirectoryContext walks the given paths and returns a combined string of file contents.
// It tries to use git to respect .gitignore if possible.
// Otherwise it falls back to standard directory walking.
func getDirectoryContext(paths []string) (string, error) {
	if len(paths) == 0 {
		return "", nil
	}

	var sb strings.Builder
	fileCount := 0
	totalSize := 0
	limitReached := false

	// Helper to process a single file
	processFile := func(path string) error {
		// Check limits
		if fileCount >= maxContextFiles {
			limitReached = true
			return fs.SkipAll
		}
		if totalSize >= maxContextTotalSize {
			limitReached = true
			return fs.SkipAll
		}

		// Check if binary
		isBin, err := isBinary(path)
		if err != nil {
			return nil // Skip unreadable
		}
		if isBin {
			return nil
		}

		info, err := os.Stat(path)
		if err != nil {
			return nil
		}
		if info.IsDir() {
			return nil
		}

		if totalSize+int(info.Size()) > maxContextTotalSize {
			limitReached = true
			return fs.SkipAll
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return nil
		}

		sb.WriteString(fmt.Sprintf("\n\n--- %s ---\n", path))
		sb.Write(content)

		fileCount++
		totalSize += len(content)
		return nil
	}

	gitAvailable := isGitAvailable()

	for _, root := range paths {
		var err error
		usedGit := false

		if gitAvailable && isInsideGitRepo(root) {
			// Try to list files using git
			files, gitErr := listGitFiles(root)
			if gitErr == nil {
				usedGit = true
				for _, f := range files {
					if err := processFile(f); err != nil {
						if err == fs.SkipAll {
							break
						}
					}
				}
			}
		}

		if !usedGit {
			// Fallback to WalkDir
			err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				// Skip hidden files/dirs
				if strings.HasPrefix(d.Name(), ".") {
					if d.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
				if d.IsDir() {
					return nil
				}
				return processFile(path)
			})
		}

		if limitReached {
			sb.WriteString("\n\n[Context limit reached (50 files or 100KB)]\n")
			break
		}
		if err != nil && err != fs.SkipAll {
			return "", fmt.Errorf("error walking %s: %w", root, err)
		}
	}

	return sb.String(), nil
}

func isGitAvailable() bool {
	_, err := exec.LookPath("git")
	return err == nil
}

func isInsideGitRepo(path string) bool {
	// If path is a file, use its directory
	info, err := os.Stat(path)
	if err == nil && !info.IsDir() {
		path = filepath.Dir(path)
	}

	cmd := exec.Command("git", "rev-parse", "--is-inside-work-tree")
	cmd.Dir = path // Check relative to the path
	return cmd.Run() == nil
}

func listGitFiles(root string) ([]string, error) {
	// We use --cached --others --exclude-standard to respect .gitignore
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}

	dir := root
	args := []string{"ls-files", "--cached", "--others", "--exclude-standard"}

	if !info.IsDir() {
		dir = filepath.Dir(root)
		args = append(args, "--", filepath.Base(root))
	}

	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var files []string
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		relPath := scanner.Text()
		// relPath is relative to cmd.Dir (root)
		// We need it relative to CWD to read it
		files = append(files, filepath.Join(dir, relPath))
	}
	return files, nil
}

// isBinary checks if the file is binary by reading the first 512 bytes.
func isBinary(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()

	buf := make([]byte, 512)
	n, err := f.Read(buf)
	if err != nil && err != io.EOF {
		return false, err
	}
	if n == 0 {
		return false, nil // Empty file is not binary
	}
	buf = buf[:n]

	// Check for null byte
	for _, b := range buf {
		if b == 0 {
			return true, nil
		}
	}

	return false, nil
}
