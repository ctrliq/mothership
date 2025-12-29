// Copyright 2024 The Mothership Authors
// SPDX-License-Identifier: Apache-2.0

package processor

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-git/go-billy/v5/memfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/storage/memory"
	"github.com/openela/mothership/internal/state"
	"github.com/openela/mothership/worker_server/srpm_import"
	"github.com/pkg/errors"
	"github.com/sassoftware/go-rpmutils"
)

// ImportResult contains the results of a successful RPM import
type ImportResult = state.ImportResult

// VerifyResourceExists verifies that the resource exists in storage.
// Returns an error if the resource cannot be read or does not exist.
//
// Original: worker_server/process_rpm.go:26-58 (Worker.VerifyResourceExists)
func (p *Processor) VerifyResourceExists(uri string) error {
	canRead, err := p.storage.CanReadURI(uri)
	if err != nil {
		return errors.Wrap(err, "failed to check if resource URI can be read")
	}

	if !canRead {
		return errors.New("cannot read resource URI: client submitted a resource URI that cannot be read by server")
	}

	object, err := getObjectPath(uri)
	if err != nil {
		return err
	}

	exists, err := p.storage.Exists(object)
	if err != nil {
		return errors.Wrap(err, "failed to check if resource exists")
	}

	if !exists {
		return errors.New("resource does not exist")
	}

	return nil
}

// ImportRPM downloads an RPM from storage, verifies its checksum, and imports it into the git forge.
// Returns ImportResult with commit information on success.
//
// Original: worker_server/process_rpm.go:60-166 (Worker.ImportRPM)
func (p *Processor) ImportRPM(uri string, checksumSha256 string, osRelease string) (*ImportResult, error) {
	tempDir, err := os.MkdirTemp("", checksumSha256+"-mothership-import-rpm-*")
	if err != nil {
		return nil, errors.Wrap(err, "failed to create temporary directory")
	}
	defer os.RemoveAll(tempDir)

	// Parse uri
	object, err := getObjectPath(uri)
	if err != nil {
		return nil, err
	}

	// Download the resource to the temporary directory
	err = p.storage.Download(object, filepath.Join(tempDir, "resource.rpm"))
	if err != nil {
		return nil, errors.Wrap(err, "failed to download resource")
	}

	// Verify checksum
	hash := sha256.New()
	f, err := os.Open(filepath.Join(tempDir, "resource.rpm"))
	if err != nil {
		return nil, errors.Wrap(err, "failed to open resource")
	}
	defer f.Close()
	if _, err := io.Copy(hash, f); err != nil {
		return nil, errors.Wrap(err, "failed to hash resource")
	}
	if hex.EncodeToString(hash.Sum(nil)) != checksumSha256 {
		return nil, errors.New("checksum does not match: client submitted a checksum that does not match the resource")
	}

	// Read the RPM headers
	_, err = f.Seek(0, io.SeekStart)
	if err != nil {
		return nil, errors.Wrap(err, "failed to seek resource")
	}
	rpm, err := rpmutils.ReadRpm(f)
	if err != nil {
		return nil, errors.Wrap(err, "failed to read RPM headers")
	}

	nevra, err := rpm.Header.GetNEVRA()
	if err != nil {
		return nil, errors.Wrap(err, "failed to get RPM NEVRA")
	}

	// Ensure repository exists
	repoName := nevra.Name

	// First ensure that the repo exists.
	authenticator, err := p.forge.GetAuthenticator()
	if err != nil {
		return nil, errors.Wrap(err, "failed to get forge authenticator")
	}

	err = p.forge.EnsureRepositoryExists(authenticator, repoName)
	if err != nil {
		return nil, errors.Wrap(err, "failed to ensure repository exists")
	}

	// Then do an import
	srpmState, err := srpm_import.FromFile(filepath.Join(tempDir, "resource.rpm"), p.rolling, p.gpgKeys...)
	if err != nil {
		if strings.Contains(err.Error(), "failed to verify RPM") {
			return nil, errors.Wrap(err, "failed to verify RPM")
		}
		return nil, errors.Wrap(err, "failed to import SRPM")
	}
	defer srpmState.Close()
	srpmState.SetAuthor(authenticator.AuthorName, authenticator.AuthorEmail)

	cloneOpts := &git.CloneOptions{
		URL:  p.forge.GetRemote(repoName),
		Auth: authenticator.AuthMethod,
	}
	storer := memory.NewStorage()
	fs := memfs.New()
	importOut, err := srpmState.Import(cloneOpts, storer, fs, p.storage, osRelease)
	if err != nil {
		return nil, errors.Wrap(err, "failed to import SRPM")
	}

	commitURI := p.forge.GetCommitViewerURL(repoName, importOut.Commit.Hash.String())

	return &ImportResult{
		CommitHash:   importOut.Commit.Hash.String(),
		CommitURI:    commitURI,
		CommitBranch: importOut.Branch,
		CommitTag:    importOut.Tag,
		NEVRA:        nevra.String(),
		PackageName:  nevra.Name,
	}, nil
}

// getObjectPath extracts the object path from a URI
// Original: worker_server/utils.go:getObjectPath
func getObjectPath(uri string) (string, error) {
	// Get object name from URI.
	// S3 for example must include bucket, while memory:// does not.
	// So memory://test.rpm would be parsed as host=test.rpm, path="".
	// While s3://mship/test.rpm would be parsed as host=mship, path=test.rpm.

	// Simple parsing - if it contains "://", parse it properly
	if strings.Contains(uri, "://") {
		parts := strings.SplitN(uri, "://", 2)
		if len(parts) != 2 {
			return "", errors.New("invalid URI format")
		}

		remainder := parts[1]
		// For s3://bucket/path, we want "path"
		// For memory://file.rpm, we want "file.rpm"
		if idx := strings.Index(remainder, "/"); idx != -1 {
			object := strings.TrimPrefix(remainder[idx:], "/")
			if object == "" {
				// Just the host part
				return remainder[:idx], nil
			}
			return object, nil
		}
		// No slash, use the whole remainder
		return remainder, nil
	}

	// No scheme, treat as relative path
	return strings.TrimPrefix(uri, "/"), nil
}
