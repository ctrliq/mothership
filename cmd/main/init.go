// Copyright 2024 The Mothership Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"fmt"
	"os"
	"strings"

	github_bugtracker "github.com/openela/mothership/base/bugtracker/github"
	github_forge "github.com/openela/mothership/base/forge/github"
	storage_s3 "github.com/openela/mothership/base/storage/s3"
	"golang.org/x/crypto/openpgp"
)

// Default GPG key - copied from cmd/mship_worker_server/rh_public_key.asc
//
//go:embed rh_public_key.asc
var defaultGpgKey []byte

// InitializeComponents initializes Storage, Forge, Bugtracker, and GPG keys from config
// Original: cmd/mship_worker_server/main.go:run() - initialization logic
func InitializeComponents(cfg *Config) error {
	var err error

	// Initialize Storage (S3)
	// Original: cmd/mship_worker_server/main.go:35-38 and base/storage/detector/detector.go
	// The S3 storage uses AWS SDK which reads from environment variables
	if cfg.S3.Endpoint != "" {
		os.Setenv("AWS_ENDPOINT", cfg.S3.Endpoint)
	}
	if cfg.S3.AccessKey != "" {
		os.Setenv("AWS_ACCESS_KEY_ID", cfg.S3.AccessKey)
	}
	if cfg.S3.SecretKey != "" {
		os.Setenv("AWS_SECRET_ACCESS_KEY", cfg.S3.SecretKey)
	}
	if cfg.S3.Region != "" {
		os.Setenv("AWS_REGION", cfg.S3.Region)
	}

	cfg.Storage, err = storage_s3.New(cfg.S3.Bucket)
	if err != nil {
		return fmt.Errorf("failed to initialize S3 storage: %w", err)
	}

	// Initialize GPG keys
	// Original: cmd/mship_worker_server/main.go:40-54
	var gpgKeys openpgp.EntityList

	// Use default Red Hat GPG key
	if len(defaultGpgKey) > 0 {
		keyRing, err := openpgp.ReadArmoredKeyRing(bytes.NewReader(defaultGpgKey))
		if err != nil {
			return fmt.Errorf("failed to read default GPG key: %w", err)
		}
		gpgKeys = append(gpgKeys, keyRing...)
	}

	// Add any additional keys from config
	for _, key := range cfg.GPGKeyConfig.Keys {
		decoded, err := base64.StdEncoding.DecodeString(key)
		if err != nil {
			return fmt.Errorf("failed to decode GPG key: %w", err)
		}
		keyRing, err := openpgp.ReadArmoredKeyRing(bytes.NewReader(decoded))
		if err != nil {
			return fmt.Errorf("failed to read GPG key: %w", err)
		}
		gpgKeys = append(gpgKeys, keyRing...)
	}
	cfg.GPGKeys = gpgKeys

	// Initialize Forge (GitHub)
	// Original: cmd/mship_worker_server/main.go:56-85
	var appPrivateKey []byte
	if cfg.GitHub.PrivateKey != "" {
		// Strip surrounding quotes if present (from .env file format)
		privateKeyStr := strings.Trim(cfg.GitHub.PrivateKey, `"`)

		// Try to decode as base64, if it fails, use as-is
		decoded, err := base64.StdEncoding.DecodeString(privateKeyStr)
		if err != nil {
			// Not base64, use as plain text
			// Replace literal \n with actual newlines (for .env file format)
			privateKeyStr = strings.ReplaceAll(privateKeyStr, `\n`, "\n")
			appPrivateKey = []byte(privateKeyStr)
		} else {
			appPrivateKey = decoded
		}
	}

	cfg.Forge, err = github_forge.New(
		cfg.GitHub.Org,
		cfg.GitHub.AppId,
		appPrivateKey,
		cfg.ForgeConfig.MakeRepoPublic,
	)
	if err != nil {
		return fmt.Errorf("failed to initialize GitHub forge: %w", err)
	}

	// Initialize Bugtracker (GitHub)
	// Original: cmd/mship_worker_server/main.go:87-132
	// For simplicity, reuse the forge authentication for bugtracker
	if cfg.BugtrackerConfig.Repo != "" {
		cfg.Bugtracker, err = github_bugtracker.New(
			cfg.BugtrackerConfig.Repo,
			cfg.GitHub.AppId,
			appPrivateKey,
		)
		if err != nil {
			return fmt.Errorf("failed to initialize GitHub bugtracker: %w", err)
		}
	}

	return nil
}
