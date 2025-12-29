// Copyright 2024 The Mothership Authors
// SPDX-License-Identifier: Apache-2.0

package processor

import (
	"github.com/openela/mothership/base/bugtracker"
	"github.com/openela/mothership/base/forge"
	"github.com/openela/mothership/base/storage"
	"golang.org/x/crypto/openpgp"
)

// Processor handles the core RPM import logic
// This is adapted from worker_server/Worker but removes Temporal activities
// and database dependencies
type Processor struct {
	storage    storage.Storage
	forge      forge.Forge
	bugtracker bugtracker.Bugtracker
	gpgKeys    openpgp.EntityList
	rolling    bool
	publicURI  string
}

// New creates a new Processor instance
// Original: worker_server/worker.go:New()
func New(
	storage storage.Storage,
	forge forge.Forge,
	bugtracker bugtracker.Bugtracker,
	gpgKeys openpgp.EntityList,
	rolling bool,
	publicURI string,
) *Processor {
	return &Processor{
		storage:    storage,
		forge:      forge,
		bugtracker: bugtracker,
		gpgKeys:    gpgKeys,
		rolling:    rolling,
		publicURI:  publicURI,
	}
}
