package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
)

const (
	// Environment variable names
	envLTSRepos     = "CIQ_LTS_REPOS"
	envS3Endpoint   = "CIQ_S3_ENDPOINT"
	envS3Bucket     = "CIQ_S3_BUCKET"
	envS3AccessKey  = "CIQ_S3_ACCESS_KEY"
	envS3SecretKey  = "CIQ_S3_SECRET_KEY"
	envS3Region     = "CIQ_S3_REGION"
	envGitHubOrg    = "CIQ_GITHUB_ORG"
	envGitHubAppId  = "CIQ_GITHUB_APP_ID"
	envGitHubAppKey = "CIQ_GITHUB_APP_PRIVATE_KEY"
)

// Config holds all required configuration for the application
type Config struct {
	// ReposToProcess lists which repository IDs to process
	// Example: []string{"lts-8.6", "lts-9.2"}
	ReposToProcess []string `yaml:"repos_to_process"`
	// S3 storage configuration
	S3 S3Config `yaml:"s3"`
	// GitHub configuration
	GitHub GitHubConfig `yaml:"github"`
}

// S3Config holds S3 storage configuration
type S3Config struct {
	Endpoint  string `yaml:"endpoint"`
	Bucket    string `yaml:"bucket"`
	AccessKey string `yaml:"access_key"`
	SecretKey string `yaml:"secret_key"`
	Region    string `yaml:"region"`
}

// GitHubConfig holds GitHub repository configuration
type GitHubConfig struct {
	Org        string `yaml:"org"`
	AppId      string `yaml:"app_id"`
	PrivateKey string `yaml:"private_key"`
}

// loadConfig reads and parses the YAML configuration file
func loadConfig() (*Config, error) {
	cfg := &Config{}

	// Load repos from environment variable
	if envRepos := os.Getenv(envLTSRepos); envRepos != "" {
		cfg.ReposToProcess = strings.Split(envRepos, ",")
		// Trim whitespace from each repo ID
		for i, repo := range cfg.ReposToProcess {
			cfg.ReposToProcess[i] = strings.TrimSpace(repo)
		}
		slog.Info("Using repos from environment variable", "var", envLTSRepos, "repos", cfg.ReposToProcess)
	}

	// Load S3 configuration from environment variables
	cfg.S3.Endpoint = os.Getenv(envS3Endpoint)
	cfg.S3.Bucket = os.Getenv(envS3Bucket)
	cfg.S3.AccessKey = os.Getenv(envS3AccessKey)
	cfg.S3.SecretKey = os.Getenv(envS3SecretKey)
	cfg.S3.Region = os.Getenv(envS3Region)

	// Load GitHub configuration from environment variables
	cfg.GitHub.Org = os.Getenv(envGitHubOrg)
	cfg.GitHub.AppId = os.Getenv(envGitHubAppId)
	cfg.GitHub.PrivateKey = os.Getenv(envGitHubAppKey)

	return cfg, validateConfig(cfg)
}

// validateConfig ensures all required configuration fields are set
func validateConfig(cfg *Config) error {
	var errs error

	// Validate Storage
	if cfg.S3.Bucket == "" {
		errs = errors.Join(errs, fmt.Errorf("%s is required", envS3Bucket))
	}
	if cfg.S3.AccessKey == "" {
		errs = errors.Join(errs, fmt.Errorf("%s is required", envS3AccessKey))
	}
	if cfg.S3.SecretKey == "" {
		errs = errors.Join(errs, fmt.Errorf("%s is required", envS3SecretKey))
	}
	if cfg.S3.Region == "" {
		errs = errors.Join(errs, fmt.Errorf("%s is required", envS3Region))
	}

	// Validate GitHub
	if cfg.GitHub.Org == "" {
		errs = errors.Join(errs, fmt.Errorf("%s is required", envGitHubOrg))
	}
	if cfg.GitHub.AppId == "" {
		errs = errors.Join(errs, fmt.Errorf("%s is required", envGitHubAppId))
	}
	if cfg.GitHub.PrivateKey == "" {
		errs = errors.Join(errs, fmt.Errorf("%s is required", envGitHubAppKey))
	}

	// Validate Repos
	if len(cfg.ReposToProcess) == 0 {
		errs = errors.Join(errs, fmt.Errorf("%s must be a comma separate list of Repo IDs", envLTSRepos))
	}
	errs = errors.Join(errs, validateRepos(cfg.ReposToProcess))

	return errs
}

// validateRepos checks that all specified repos exist in /etc/yum.repos.d/
func validateRepos(repoIDs []string) error {
	var errs error

	availableRepos, err := listRepoIDs()
	if err != nil {
		return err
	}

	// Check each requested repo
	for _, repoID := range repoIDs {
		if !slices.Contains(availableRepos, repoID) {
			errs = errors.Join(errs, fmt.Errorf("repositories not found in /etc/yum.repos.d/: %v", repoID))
		}
	}

	return errs
}
