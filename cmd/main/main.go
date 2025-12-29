package main

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/openela/mothership/internal/processor"
	"github.com/openela/mothership/internal/reporter"
	"github.com/openela/mothership/internal/state"
)

const (
	// Exit codes
	exitCodeConfigError  = 1
	exitCodeReleaseError = 2
	exitCodeProcessError = 3

	releaseFile = "/etc/redhat-release"
)

func main() {
	// TODO: add service to logger tags
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	// Load configuration
	cfg, err := loadConfig()
	if err != nil {
		slog.Error("Failed to load configuration", "error", err)
		os.Exit(exitCodeConfigError)
	}

	// Initialize components
	stateManager := state.NewInMemoryState()
	errorReporter := reporter.NewLogReporter()
	proc := processor.New(
		cfg.Storage,
		cfg.Forge,
		cfg.Bugtracker,
		cfg.GPGKeys,
		cfg.Rolling,
		cfg.PublicURI,
	)

	// Get release information for configured repos
	releases, err := releases(cfg.ReposToProcess)
	if err != nil {
		slog.Error("Failed to get release information", "error", err)
		os.Exit(exitCodeReleaseError)
	}

	// Process each release
	for _, release := range releases {
		slog.Info("Processing release", "release", release.Name, "repo", release.RepoID)
		err := processRelease(release, proc, stateManager, errorReporter, cfg)
		if err != nil {
			slog.Error("Failed to process release", "release", release.Name, "error", err)
			os.Exit(exitCodeProcessError)
		}
	}

	// Report final summary
	failed := errorReporter.GetFailedPackages()
	slog.Info("Processing complete", "total_failed", len(failed))
	if len(failed) > 0 {
		slog.Warn("Some packages failed to import", "count", len(failed))
		for _, pkg := range failed {
			slog.Warn("Failed package", "name", pkg.PackageName, "checksum", pkg.Checksum, "error", pkg.Error)
		}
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
	releaseBytes, err := os.ReadFile(releaseFile)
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

// processPackage processes a single SRPM package
// This is the core of the ProcessRPM workflow adapted for single-process execution
//
// Original workflow: worker_server/workflows.go:ProcessRPMWorkflow
func processPackage(pkg processor.Package, release Release, proc *processor.Processor, stateMgr state.StateManager, batchID string, reporter reporter.ErrorReporter) error {
	// 1. Create entry in state
	entry, err := stateMgr.CreateEntry(pkg.Checksum, release.RepoID, release.Name, batchID)
	if err != nil {
		// If entry already exists (by checksum), skip it
		if strings.Contains(err.Error(), "already exists") {
			slog.Info("Entry already exists, skipping", "package", pkg.Name, "checksum", pkg.Checksum)
			return nil
		}
		return fmt.Errorf("failed to create entry: %w", err)
	}

	// 2. Verify resource exists in storage
	slog.Debug("Verifying resource exists", "package", pkg.Name, "uri", pkg.URI)
	if err := proc.VerifyResourceExists(pkg.URI); err != nil {
		_ = stateMgr.UpdateEntryState(entry.Name, state.StateFailed, nil)
		return fmt.Errorf("resource verification failed: %w", err)
	}

	// 3. Import the RPM
	slog.Info("Importing RPM", "package", pkg.Name, "checksum", pkg.Checksum)
	result, err := proc.ImportRPM(pkg.URI, pkg.Checksum, release.Name)
	if err != nil {
		_ = stateMgr.UpdateEntryState(entry.Name, state.StateFailed, nil)
		return fmt.Errorf("import failed: %w", err)
	}

	// 4. Set entry ID from result (NVR)
	if err := stateMgr.SetEntryID(entry.Name, result.NEVRA); err != nil {
		slog.Warn("Failed to set entry ID", "entry", entry.Name, "nvr", result.NEVRA, "error", err)
	}

	// 5. Update entry state to archived
	if err := stateMgr.UpdateEntryState(entry.Name, state.StateArchived, result); err != nil {
		return fmt.Errorf("failed to update entry state: %w", err)
	}

	slog.Info("Successfully imported package",
		"package", pkg.Name,
		"commit", result.CommitHash,
		"branch", result.CommitBranch)

	return nil
}
