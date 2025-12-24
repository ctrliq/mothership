package main

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
)

const (
	// Exit codes
	exitCodeConfigError  = 1
	exitCodeReleaseError = 2
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	// Load configuration
	cfg, err := loadConfig()
	if err != nil {
		slog.Error(err.Error())
		os.Exit(exitCodeConfigError)
	}

	// Get release information for configured repos
	releases, err := releases(cfg.ReposToProcess)
	if err != nil {
		slog.Error("Failed to get release information", "error", err)
		os.Exit(exitCodeReleaseError)
	}
	// Process each release
	for _, release := range releases {
		slog.Info("Processing release", "release", release)
		processRelease()
	}
}

// releases examines the environment we are running in and gathers necessary info from
// the RPM repositories configured for this process.
//
// Original code extracted from:
// - worker_client/app.go: getRedHatRelease() - reads /etc/redhat-release
// - worker_client/state/system_state/system_state.go: Args struct and reposToSync configuration
//
// This function:
// 1. Reads the system release from /etc/redhat-release
// 2. Creates Release objects for each configured repository
func releases(reposToProcess []string) ([]Release, error) {
	// Read the Red Hat release file to determine what OS we're running on
	// This comes from worker_client/app.go:getRedHatRelease()
	releaseBytes, err := os.ReadFile("/etc/redhat-release")
	if err != nil {
		return nil, fmt.Errorf("failed to read /etc/redhat-release: %w", err)
	}
	releaseName := strings.TrimSpace(string(releaseBytes))
	slog.Info("Detected release", "release", releaseName)
	// Extract version information from release string
	// Pattern: "release X.Y" where X is major, Y is minor
	matches := releaseRegex.FindStringSubmatch(releaseName)
	if len(matches) < 2 {
		return nil, fmt.Errorf("failed to parse version from release: %s", releaseName)
	}
	versionStr := matches[1]
	// Get major version
	var majorVersion int
	fmt.Sscanf(versionStr, "%d", &majorVersion)
	// Build releases only for repos we're configured to process
	var releases []Release
	for _, repoID := range reposToProcess {
		releases = append(releases, Release{
			Name:         releaseName,
			RepoID:       repoID,
			MajorVersion: majorVersion,
			Version:      versionStr,
		})
	}
	slog.Info("Configured to process repositories", "count", len(releases))
	return releases, nil
}

// processRelease will process the packages in an entire single release
func processRelease() {
}

// processPackage reads a single package from a release
func processPackage() {
}
