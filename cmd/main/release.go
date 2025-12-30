package main

import (
	"fmt"
	"log/slog"
	"os"
	"regexp"

	"github.com/openela/mothership/internal/processor"
	"github.com/openela/mothership/internal/reporter"
	"github.com/openela/mothership/internal/state"
)

// Release represents a configured RPM repository with all necessary metadata
// for processing packages from that release.
//
// Original code location: worker_client/state/system_state/system_state.go (State struct and Args)
// and worker_client/app.go (getRedHatRelease and Run functions)
type Release struct {
	// Name is the release name, typically the repo ID (e.g., "lts-9.4", "cbr-7.9")
	Name string
	// RepoID is the DNF/YUM repository identifier to sync from
	RepoID string
	// MajorVersion is the major version extracted from the repo ID (e.g., 8, 9)
	MajorVersion int
	// Version is the full version string extracted from repo ID (e.g., "8.8", "9.2")
	Version string
}

// LogValue implements slog.LogValuer to customize how Release is logged.
func (r Release) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("name", r.Name),
		slog.String("repo_id", r.RepoID),
		slog.Int("major_version", r.MajorVersion),
		slog.String("version", r.Version),
	)
}

// Regex to extract version from repo IDs like "lts-9.4", "cbr-7.9", etc.
// Matches: one or more digits, optionally followed by dot and more digits
var releaseRegex = regexp.MustCompile(`(\d+(?:\.\d+)?)`)

// releases creates Release objects from the configured repository IDs.
//
// Original code extracted from:
// - worker_client/state/system_state/system_state.go: Args struct and reposToSync configuration
// - target-repos/*.yaml: config files that map repo IDs (e.g., "lts-9.4") to their configuration
//
// This function:
// 1. Parses each repository ID to extract version information
// 2. Creates Release objects with version info from the repo ID itself
func releases(reposToProcess []string) ([]Release, error) {
	var releases []Release
	for _, repoID := range reposToProcess {
		// Extract version from repo ID (e.g., "lts-9.4" -> "9.4")
		// Pattern: repoID contains version after last dash or period
		matches := releaseRegex.FindStringSubmatch(repoID)
		if len(matches) < 2 {
			return nil, fmt.Errorf("failed to parse version from repo ID: %s", repoID)
		}
		versionStr := matches[1]

		// Get major version
		var majorVersion int
		fmt.Sscanf(versionStr, "%d", &majorVersion)

		releases = append(releases, Release{
			Name:         repoID, // Use repo ID as the release name
			RepoID:       repoID,
			MajorVersion: majorVersion,
			Version:      versionStr,
		})
	}
	slog.Info("Configured to process repositories", "count", len(releases), "repos", reposToProcess)
	return releases, nil
}

// processRelease processes all packages in a single release/repository
// This implements the core ProcessRPM workflow for a batch of packages
func processRelease(release Release, proc *processor.Processor, stateMgr state.StateManager, reporter reporter.ErrorReporter, cfg *Config) error {
	slog.Info("Creating batch for release", "repo", release.RepoID)

	// Create batch for this repository
	batch, err := stateMgr.CreateBatch(release.RepoID)
	if err != nil {
		return fmt.Errorf("failed to create batch: %w", err)
	}

	// Create working directory for this release
	workDir := fmt.Sprintf("/tmp/mothership-sync-%s", release.RepoID)
	if err := os.MkdirAll(workDir, 0755); err != nil {
		return fmt.Errorf("failed to create work directory: %w", err)
	}
	defer os.RemoveAll(workDir)

	// Sync packages from repository
	slog.Info("Syncing packages from repository", "repo", release.RepoID)
	packages, err := proc.SyncPackages([]string{release.RepoID}, workDir, true)
	if err != nil {
		return fmt.Errorf("failed to sync packages: %w", err)
	}

	slog.Info("Processing packages", "count", len(packages), "repo", release.RepoID)

	// Process each package
	successCount := 0
	failCount := 0
	for i, pkg := range packages {
		slog.Info("Processing package", "index", i+1, "total", len(packages), "package", pkg.Name)

		err := processPackage(pkg, release, proc, stateMgr, batch.Name, reporter)
		if err != nil {
			failCount++
			reporter.ReportPackageError(pkg.Name, pkg.Checksum, err.Error())
			// Fail fast - continue to next package
			slog.Error("Package processing failed, continuing to next", "package", pkg.Name, "error", err)
			continue
		}
		successCount++
	}

	// Seal the batch
	slog.Info("Sealing batch", "batch", batch.Name)
	if err := stateMgr.SealBatch(batch.Name); err != nil {
		return fmt.Errorf("failed to seal batch: %w", err)
	}

	// Report summary
	reporter.ReportBatchSummary(batch.Name, release.RepoID, successCount, failCount, len(packages))

	return nil
}
