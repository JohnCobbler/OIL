package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

type GitHubRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
}

// checkForUpdate checks for the latest release on GitHub.
// It returns a message if an update is available, or an empty string if not.
func checkForUpdate(currentVersion string) (string, error) {
	// Placeholder URL - replace with actual repo URL when available
	repo := os.Getenv("OIL_UPDATE_REPO")
	if repo == "" {
		repo = "JohnCobbler/OIL"
	}

	url := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", repo)

	// Allow overriding the full URL for testing
	if testURL := os.Getenv("OIL_UPDATE_TEST_URL"); testURL != "" {
		url = testURL
	}

	return fetchAndCompare(url, currentVersion)
}

func fetchAndCompare(url, currentVersion string) (string, error) {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to fetch release info: %s", resp.Status)
	}

	var release GitHubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return "", err
	}

	// Simple version comparison
	latest := strings.TrimPrefix(release.TagName, "v")
	current := strings.TrimPrefix(currentVersion, "v")

	// Don't report updates for dev/dirty builds
	if strings.Contains(current, "-") {
		return "", nil
	}

	if latest != current {
		return fmt.Sprintf("New version available: %s (current: %s)\nDownload at: %s", release.TagName, currentVersion, release.HTMLURL), nil
	}

	return "", nil // No update
}

func doUpdateCheck() {
	fmt.Println("Checking for updates...")
	msg, err := checkForUpdate(Version)
	if err != nil {
		fmt.Printf("Error checking for updates: %v\n", err)
		return
	}
	if msg != "" {
		fmt.Println(msg)
	} else {
		fmt.Println("You are using the latest version.")
	}
}
