package main

import (
	"context"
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
	exitCodeStateError   = 4
)

func main() {
	// TODO: add service to logger tags
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	ctx := context.Background()

	// Load configuration
	cfg, err := loadConfig()
	if err != nil {
		slog.ErrorContext(ctx, "Failed to load configuration", "error", err)
		os.Exit(exitCodeConfigError)
	}

	redHatRelease, err := getRedHatRelease()
	if err != nil {
		slog.ErrorContext(ctx, "Failed getting redhat release", "error", err)
		os.Exit(exitCodeReleaseError)
	}

	slog.Info("got red hat release", "release", redHatRelease)

	// create State
	systemState, err := createState(ctx, "")
	if err != nil {
		slog.ErrorContext(ctx, "Failed creating system state", "error", err)
		os.Exit(exitCodeStateError)
	}
}

func oldMain() {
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

	fmt.Println(releases)
	os.Exit(0)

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
