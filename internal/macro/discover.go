package macro

import (
	"fmt"
	"os"
	"path/filepath"
)

const projectFileName = ".bravectl-macros.json"

// Discover finds the macro definition file using the precedence:
// explicit path (flag/env), project file walking up to the git root, then the
// user config file. An explicit missing path does not fall back.
func Discover(explicit string) (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	home, _ := os.UserHomeDir()
	return discover(explicit, cwd, home, os.Getenv("XDG_CONFIG_HOME"))
}

func discover(explicit, cwd, home, xdgConfigHome string) (string, error) {
	if explicit != "" {
		if fileExists(explicit) {
			return explicit, nil
		}
		return "", fmt.Errorf("%w: %s", ErrNotFound, explicit)
	}

	dir := cwd
	for {
		candidate := filepath.Join(dir, projectFileName)
		if fileExists(candidate) {
			return candidate, nil
		}
		// Check before .git: a repository root contains both markers and its
		// macro file must be considered.
		if pathExists(filepath.Join(dir, ".git")) {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	var userPath string
	if xdgConfigHome != "" {
		userPath = filepath.Join(xdgConfigHome, "bravectl", "macros.json")
	} else if home != "" {
		userPath = filepath.Join(home, ".config", "bravectl", "macros.json")
	}
	if userPath != "" && fileExists(userPath) {
		return userPath, nil
	}
	return "", ErrNotFound
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
