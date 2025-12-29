// Copyright 2024 The Mothership Authors
// SPDX-License-Identifier: Apache-2.0

package reporter

// PackageError represents a failed package import
type PackageError struct {
	PackageName string
	Checksum    string
	Error       string
}

// ErrorReporter provides an interface for reporting errors and summaries
// This abstraction allows us to implement different reporting strategies
// (logging, metrics, external systems, etc.)
type ErrorReporter interface {
	// Report individual package errors
	ReportPackageError(pkgName, checksum, errMsg string)

	// Report batch completion summary
	ReportBatchSummary(batchID, repoID string, successful, failed, total int)

	// Get all failed packages (for potential retry or review)
	GetFailedPackages() []PackageError
}
