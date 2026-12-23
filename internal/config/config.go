package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type Settings struct {
	Resolver string `json:"resolver"`
}

func Load() (Settings, error) {
	settings := Settings{Resolver: "system"}
	dir, err := os.UserConfigDir()
	if err != nil {
		return settings, nil
	}
	path := filepath.Join(dir, "hostprobe", "config.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return settings, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("read config: %w", err)
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return Settings{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if settings.Resolver != "system" {
		return Settings{}, fmt.Errorf("config resolver must be system in this build")
	}
	return settings, nil
}
