//go:build !windows

package main

import (
	"os"
	"path/filepath"
)

// documentsDir returns ~/Documents, or "" when the home directory is unknown.
func documentsDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, "Documents")
}
