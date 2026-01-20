package commands

import (
	"os"
	"path/filepath"
)

func getDefaultConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "config.yaml"
	}
	return filepath.Join(home, ".config", "frpctl", "config.yaml")
}
