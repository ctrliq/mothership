// Copyright 2024 The Mothership Authors
// SPDX-License-Identifier: Apache-2.0

package reporter

import (
	"log/slog"
	"sync"
)

// LogReporter implements ErrorReporter using structured logging
// This is the initial implementation - logs errors and summaries
type LogReporter struct {
	mu             sync.Mutex
	failedPackages []PackageError
}

// NewLogReporter creates a new log-based error reporter
func NewLogReporter() *LogReporter {
	return &LogReporter{
		failedPackages: make([]PackageError, 0),
	}
}

func (r *LogReporter) ReportPackageError(pkgName, checksum, errMsg string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.failedPackages = append(r.failedPackages, PackageError{
		PackageName: pkgName,
		Checksum:    checksum,
		Error:       errMsg,
	})

	slog.Error("Package import failed",
		"package", pkgName,
		"checksum", checksum,
		"error", errMsg)
}

func (r *LogReporter) ReportBatchSummary(batchID, repoID string, successful, failed, total int) {
	successRate := 0.0
	if total > 0 {
		successRate = float64(successful) / float64(total) * 100
	}

	slog.Info("Batch processing complete",
		"batch_id", batchID,
		"repo_id", repoID,
		"total", total,
		"successful", successful,
		"failed", failed,
		"success_rate", successRate)
}

func (r *LogReporter) GetFailedPackages() []PackageError {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Return a copy to prevent external modification
	result := make([]PackageError, len(r.failedPackages))
	copy(result, r.failedPackages)
	return result
}
