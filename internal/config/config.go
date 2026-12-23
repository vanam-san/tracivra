// Package config stores preferences and optional history on this computer only.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"tracivra/internal/diagnostic"
)

// files guards both files. Checks run at the same time, and Windows refuses to
// replace a file that another goroutine has open.
var files sync.Mutex

type CustomResolver struct {
	Name      string `json:"name"`
	Endpoint  string `json:"endpoint"`
	Transport string `json:"transport"`
}

type Settings struct {
	Resolver        string           `json:"resolver"`
	RecordType      string           `json:"record_type"`
	TimeoutSeconds  int              `json:"timeout_seconds"`
	Theme           string           `json:"theme"`
	History         bool             `json:"history"`
	CustomResolvers []CustomResolver `json:"custom_resolvers"`
}

const maxHistory = 50

func Default() Settings {
	return Settings{Resolver: "system", RecordType: "A", TimeoutSeconds: 5, Theme: "system", CustomResolvers: []CustomResolver{}}
}

func (s Settings) Validate() error {
	if !slices.Contains([]string{"system", "google", "cloudflare", "quad9"}, s.Resolver) &&
		!slices.ContainsFunc(s.CustomResolvers, func(c CustomResolver) bool { return c.Name == s.Resolver }) {
		return fmt.Errorf("default resolver %q is not available", s.Resolver)
	}
	if !slices.Contains([]string{"A", "AAAA", "CNAME", "MX", "NS", "TXT", "SOA", "SRV", "CAA", "HTTPS"}, s.RecordType) {
		return fmt.Errorf("default record type %q is not supported", s.RecordType)
	}
	if s.TimeoutSeconds < 1 || s.TimeoutSeconds > 30 {
		return fmt.Errorf("lookup timeout must be 1–30 seconds")
	}
	if !slices.Contains([]string{"system", "light", "dark"}, s.Theme) {
		return fmt.Errorf("theme must be system, light, or dark")
	}
	if len(s.CustomResolvers) > 20 {
		return fmt.Errorf("save up to 20 custom resolvers")
	}
	names := map[string]bool{"system": true, "google": true, "cloudflare": true, "quad9": true}
	for _, custom := range s.CustomResolvers {
		if strings.TrimSpace(custom.Name) == "" || len(custom.Name) > 60 || names[custom.Name] {
			return fmt.Errorf("give each custom resolver a unique name")
		}
		names[custom.Name] = true
		if custom.Endpoint == "system" {
			return fmt.Errorf("%s: enter a resolver address", custom.Name)
		}
		if err := diagnostic.ValidateResolver(custom.Endpoint, custom.Transport); err != nil {
			return fmt.Errorf("%s: %w", custom.Name, err)
		}
	}
	return nil
}

func location(name string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tracivra", name), nil
}

// Load returns defaults when no file exists.
func Load() (Settings, error) {
	files.Lock()
	defer files.Unlock()
	settings := Default()
	path, err := location("config.json")
	if err != nil {
		return settings, nil
	}
	if found, err := read(path, &settings); err != nil || !found {
		return Default(), err
	}
	if settings.CustomResolvers == nil {
		settings.CustomResolvers = []CustomResolver{}
	}
	if err := settings.Validate(); err != nil {
		return Default(), fmt.Errorf("%s: %w", path, err)
	}
	return settings, nil
}

func Save(settings Settings) error {
	files.Lock()
	defer files.Unlock()
	if err := settings.Validate(); err != nil {
		return err
	}
	path, err := location("config.json")
	if err != nil {
		return err
	}
	return write(path, settings)
}

func History() ([]string, error) {
	files.Lock()
	defer files.Unlock()
	return history()
}

func history() ([]string, error) {
	path, err := location("history.json")
	if err != nil {
		return nil, err
	}
	targets := []string{}
	_, err = read(path, &targets)
	return targets, err
}

// Remember adds a target, newest first. Callers must check that history is on.
func Remember(name string) error {
	files.Lock()
	defer files.Unlock()
	targets, err := history()
	if err != nil {
		return err
	}
	targets = slices.DeleteFunc(targets, func(existing string) bool { return existing == name })
	targets = append([]string{name}, targets...)
	path, err := location("history.json")
	if err != nil {
		return err
	}
	return write(path, targets[:min(len(targets), maxHistory)])
}

func ClearHistory() error {
	files.Lock()
	defer files.Unlock()
	path, err := location("history.json")
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func read(path string, value any) (bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", path, err)
	}
	if err := json.Unmarshal(data, value); err != nil {
		return false, fmt.Errorf("parse %s: %w", path, err)
	}
	return true, nil
}

// write replaces the file in one step so a crash cannot leave half of it.
func write(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".tracivra-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(append(data, '\n'))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
