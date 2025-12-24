package main

import (
	"fmt"
	"os/exec"
	"strings"
)

// dnfRepolistAll executes `dnf repolist all -q` and returns the output.
// This lists all DNF repositories on the system (enabled and disabled).
//
// Original location: cmd/main/main.go:56-57
func dnfRepolistAll() ([]byte, error) {
	cmd := exec.Command("dnf", "repolist", "all", "-q")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to list repositories: %w", err)
	}
	return output, nil
}

// listRepoIDs extracts the output from dnfRepoList() and returns a map of
// repo ids.
// Produces a map
func listRepoIDs() ([]string, error) {
	output, err := dnfRepolistAll()
	if err != nil {
		return nil, err
	}
	// Parse available repos
	availableRepos := make([]string, 0, 10)
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "repo id") || strings.HasPrefix(line, "Repo-id") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) > 0 {
			availableRepos = append(availableRepos, fields[0])
		}
	}

	return availableRepos, nil
}

// dnfInstall executes `dnf install --refresh -y <package>` to install a package.
// Returns an error if the installation fails.
//
// Original location: worker_client/app.go:22
func dnfInstall(packageName string) error {
	cmd := exec.Command("dnf", "install", "--refresh", "-y", packageName)
	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("failed to install %s: %w", packageName, err)
	}
	return nil
}

// reposync executes `reposync -n --refresh --source --repo <repos...>` to sync source RPMs.
// The workingDir specifies where the synced files should be downloaded.
// Output is streamed to stdout/stderr during execution.
//
// Example repos: []string{"lts-8.6", "lts-9.2", "cbr-7.9"}
// These correspond to repository IDs defined in /etc/yum.repos.d/*.repo files.
//
// Original location: worker_client/state/system_state/system_state.go:179-183
func reposync(repos []string, workingDir string) error {
	args := []string{"-n", "--refresh", "--source"}
	for _, repo := range repos {
		args = append(args, "--repo", repo)
	}
	cmd := exec.Command("reposync", args...)
	cmd.Dir = workingDir
	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("failed to sync repos: %w", err)
	}
	return nil
}
