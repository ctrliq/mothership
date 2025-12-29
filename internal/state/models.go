// Copyright 2024 The Mothership Authors
// SPDX-License-Identifier: Apache-2.0

package state

import "time"

// EntryState represents the state of an entry in the import process
type EntryState int

const (
	StateArchiving EntryState = iota
	StateArchived
	StateFailed
	StateCancelled
	StateOnHold
	StateRetracting
	StateRetracted
)

// Entry represents a single SRPM being processed
// Simplified version of the database Entry model
type Entry struct {
	ID           string
	Name         string // Resource name (entries/...)
	EntryID      string // NVR (e.g., "httpd-2.4.6-1.el8.src")
	Sha256Sum    string
	OSRelease    string
	RepositoryID string
	State        EntryState
	BatchID      string
	WorkerID     string
	CreateTime   time.Time
	UpdateTime   time.Time

	// Import results
	CommitURI    string
	CommitHash   string
	CommitBranch string
	CommitTag    string
	PackageName  string
}

// Batch represents a collection of entries processed together
type Batch struct {
	ID           string
	Name         string // Resource name (batches/...)
	RepositoryID string
	WorkerID     string
	CreateTime   time.Time
	SealTime     *time.Time
	Entries      []*Entry
}

// ImportResult contains the results of importing an RPM
// Copied from worker_server concepts
type ImportResult struct {
	CommitHash   string
	CommitURI    string
	CommitBranch string
	CommitTag    string
	NEVRA        string
	PackageName  string
}
