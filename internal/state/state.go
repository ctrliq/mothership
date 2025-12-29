// Copyright 2024 The Mothership Authors
// SPDX-License-Identifier: Apache-2.0

package state

// StateManager provides an interface for managing entries and batches
// This abstraction allows us to swap between in-memory, database, or other storage
type StateManager interface {
	// Entry management
	CreateEntry(checksum, repoID, osRelease, batchID string) (*Entry, error)
	GetEntry(checksum string) (*Entry, error)
	UpdateEntryState(entryName string, state EntryState, result *ImportResult) error
	SetEntryID(entryName, nvr string) error

	// Batch management
	CreateBatch(repoID string) (*Batch, error)
	GetBatch(batchID string) (*Batch, error)
	GetBatchEntries(batchID string) ([]*Entry, error)
	SealBatch(batchName string) error

	// Query
	ListEntries() ([]*Entry, error)
	ListBatches() ([]*Batch, error)
}
