package main

import (
	"log/slog"
	"regexp"
)

// Release represents a configured RPM repository with all necessary metadata
// for processing packages from that release.
//
// Original code location: worker_client/state/system_state/system_state.go (State struct and Args)
// and worker_client/app.go (getRedHatRelease and Run functions)
type Release struct {
	// Name is the human-readable release name (e.g., "Rocky Linux release 8.8 (Green Obsidian)")
	Name string
	// RepoID is the DNF/YUM repository identifier to sync from
	RepoID string
	// MajorVersion is the major version extracted from the release (e.g., 8, 9)
	MajorVersion int
	// Version is the full version string (e.g., "8.8", "9.2")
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

var releaseRegex = regexp.MustCompile(`release\s+(\d+(?:\.\d+)?)`)
