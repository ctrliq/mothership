// Copyright 2024 The Mothership Authors
// SPDX-License-Identifier: Apache-2.0

package state

import (
	"fmt"
	"sync"
	"time"

	"github.com/openela/mothership/base"
)

// InMemoryState implements StateManager using in-memory storage
// This is a simple implementation for the refactored single-process version
type InMemoryState struct {
	mu      sync.RWMutex
	entries map[string]*Entry // keyed by entry name
	batches map[string]*Batch // keyed by batch name

	// Index for quick lookups
	entriesByChecksum map[string]*Entry
}

// NewInMemoryState creates a new in-memory state manager
func NewInMemoryState() *InMemoryState {
	return &InMemoryState{
		entries:           make(map[string]*Entry),
		batches:           make(map[string]*Batch),
		entriesByChecksum: make(map[string]*Entry),
	}
}

func (s *InMemoryState) CreateEntry(checksum, repoID, osRelease, batchID string) (*Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Check if entry already exists by checksum
	if existing, exists := s.entriesByChecksum[checksum]; exists {
		return nil, fmt.Errorf("entry already exists: %s", existing.Name)
	}

	now := time.Now()
	entry := &Entry{
		Name:         base.NameGen("entries"),
		Sha256Sum:    checksum,
		OSRelease:    osRelease,
		RepositoryID: repoID,
		BatchID:      batchID,
		State:        StateArchiving,
		CreateTime:   now,
		UpdateTime:   now,
	}

	s.entries[entry.Name] = entry
	s.entriesByChecksum[checksum] = entry

	return entry, nil
}

func (s *InMemoryState) GetEntry(checksum string) (*Entry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	entry, exists := s.entriesByChecksum[checksum]
	if !exists {
		return nil, fmt.Errorf("entry not found: %s", checksum)
	}

	return entry, nil
}

func (s *InMemoryState) UpdateEntryState(entryName string, state EntryState, result *ImportResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, exists := s.entries[entryName]
	if !exists {
		return fmt.Errorf("entry not found: %s", entryName)
	}

	entry.State = state
	entry.UpdateTime = time.Now()

	if result != nil {
		entry.CommitURI = result.CommitURI
		entry.CommitHash = result.CommitHash
		entry.CommitBranch = result.CommitBranch
		entry.CommitTag = result.CommitTag
		entry.PackageName = result.PackageName
	}

	return nil
}

func (s *InMemoryState) SetEntryID(entryName, nvr string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, exists := s.entries[entryName]
	if !exists {
		return fmt.Errorf("entry not found: %s", entryName)
	}

	entry.EntryID = nvr
	entry.UpdateTime = time.Now()

	return nil
}

func (s *InMemoryState) CreateBatch(repoID string) (*Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	batch := &Batch{
		Name:         base.NameGen("batches"),
		RepositoryID: repoID,
		WorkerID:     "single-process",
		CreateTime:   time.Now(),
		Entries:      make([]*Entry, 0),
	}

	s.batches[batch.Name] = batch

	return batch, nil
}

func (s *InMemoryState) GetBatch(batchName string) (*Batch, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	batch, exists := s.batches[batchName]
	if !exists {
		return nil, fmt.Errorf("batch not found: %s", batchName)
	}

	return batch, nil
}

func (s *InMemoryState) GetBatchEntries(batchName string) ([]*Entry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var entries []*Entry
	for _, entry := range s.entries {
		if entry.BatchID == batchName {
			entries = append(entries, entry)
		}
	}

	return entries, nil
}

func (s *InMemoryState) SealBatch(batchName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	batch, exists := s.batches[batchName]
	if !exists {
		return fmt.Errorf("batch not found: %s", batchName)
	}

	now := time.Now()
	batch.SealTime = &now

	// Populate batch entries
	for _, entry := range s.entries {
		if entry.BatchID == batchName {
			batch.Entries = append(batch.Entries, entry)
		}
	}

	return nil
}

func (s *InMemoryState) ListEntries() ([]*Entry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	entries := make([]*Entry, 0, len(s.entries))
	for _, entry := range s.entries {
		entries = append(entries, entry)
	}

	return entries, nil
}

func (s *InMemoryState) ListBatches() ([]*Batch, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	batches := make([]*Batch, 0, len(s.batches))
	for _, batch := range s.batches {
		batches = append(batches, batch)
	}

	return batches, nil
}
