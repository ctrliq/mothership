// Copyright 2024 The Mothership Authors
// SPDX-License-Identifier: Apache-2.0

package processor

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/pkg/errors"
)

// Package represents an SRPM package discovered during sync
type Package struct {
	Name     string // Base name (e.g., "httpd-2.4.6-1.el8.src.rpm")
	Path     string // Full local path
	Checksum string // SHA256 checksum
	URI      string // Storage URI where package should be/is located
}

var ignoreList = []string{
	"redhat-logos",
	"redhat-release",
	"kernel-rt",
	"rhncfg",
	"rhn-custom-info",
	"rhnpush",
	"shim",
}

// SyncPackages runs reposync to download source RPMs and returns a list of packages.
// It uploads new packages to storage and returns all packages found.
//
// Original: worker_client/state/system_state/system_state.go:169-295 (FetchNewPackageState)
func (p *Processor) SyncPackages(repos []string, workDir string, uploadToStorage bool) ([]Package, error) {
	// Run reposync to download source RPMs
	args := []string{"-n", "--refresh", "--source"}
	for _, repo := range repos {
		args = append(args, "--repo", repo)
	}

	slog.Info("Running reposync", "args", args, "workDir", workDir)

	cmd := exec.Command("reposync", args...)
	cmd.Dir = workDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	if err != nil {
		return nil, errors.Wrap(err, "failed to run reposync")
	}

	// Walk the directory and collect all RPM files
	allPaths := map[string]string{} // path -> checksum
	err = filepath.WalkDir(workDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			return nil
		}

		// If not rpm, skip
		if filepath.Ext(path) != ".rpm" {
			return nil
		}

		// Get the base path
		basePath := filepath.Base(path)

		// Skip if in ignore list
		for _, ignore := range ignoreList {
			if strings.HasPrefix(basePath, ignore) {
				return nil
			}
		}

		// Get the SHA256 hash of the file
		hash, err := sha256OfFile(path)
		if err != nil {
			return err
		}

		allPaths[path] = hash

		return nil
	})
	if err != nil {
		return nil, errors.Wrap(err, "failed to walk directory")
	}

	// Upload to storage if requested
	if uploadToStorage {
		var wg sync.WaitGroup
		var lock sync.Mutex
		var syncErr error

		for path, hash := range allPaths {
			wg.Add(1)

			go func(path string, hash string) {
				defer wg.Done()

				basePath := filepath.Base(path)
				objectPath := "/" + hash

				slog.Info("Uploading file", "path", path, "objectPath", objectPath)

				// Check if it exists, if so skip
				exists, err := p.storage.Exists(objectPath)
				if err != nil {
					lock.Lock()
					if syncErr == nil {
						syncErr = err
					} else {
						syncErr = errors.Wrap(syncErr, "failed to check if object exists: "+objectPath)
					}
					lock.Unlock()
					return
				}
				if exists {
					slog.Info("Object already exists in storage", "objectPath", objectPath)
					return
				}

				// Upload to storage
				_, err = p.storage.Put(objectPath, path)
				if err != nil {
					lock.Lock()
					if syncErr == nil {
						syncErr = err
					} else {
						syncErr = errors.Wrap(syncErr, "failed to upload object: "+objectPath)
					}
					lock.Unlock()
					return
				}

				slog.Info("Uploaded package", "package", basePath, "checksum", hash)
			}(path, hash)
		}

		wg.Wait()
		if syncErr != nil {
			return nil, syncErr
		}
	}

	// Convert to Package structs
	var packages []Package
	for path, hash := range allPaths {
		basePath := filepath.Base(path)
		// Build URI manually - storage interface doesn't expose URI construction
		// The URI format matches what storage expects: /<checksum>
		uri := "/" + hash

		packages = append(packages, Package{
			Name:     basePath,
			Path:     path,
			Checksum: hash,
			URI:      uri,
		})
	}

	slog.Info("Synced packages", "count", len(packages))
	return packages, nil
}

// sha256OfFile calculates the SHA256 hash of a file
// Original: worker_client/state/system_state/system_state.go (helper function)
func sha256OfFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}
