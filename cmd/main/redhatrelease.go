package main

import (
	"os"
	"os/exec"
	"strings"
)

func getRedHatRelease() (string, error) {
	err := exec.Command("dnf", "install", "--refresh", "-y", "redhat-release").Run()
	if err != nil {
		return "", err
	}

	bts, err := os.ReadFile("/etc/redhat-release")
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(bts)), nil
}
