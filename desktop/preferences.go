package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"tracivra/internal/config"
)

var version = "1.0.0"

type AppInfo struct {
	Version string `json:"version"`
	OS      string `json:"os"`
}

// Preferences stores settings and optional history on this computer only.
type Preferences struct{}

func (p *Preferences) Info() AppInfo { return AppInfo{Version: version, OS: runtime.GOOS} }

func (p *Preferences) Load() (config.Settings, error) { return config.Load() }

func (p *Preferences) Save(settings config.Settings) error { return config.Save(settings) }

func (p *Preferences) History() ([]string, error) { return config.History() }

func (p *Preferences) ClearHistory() error { return config.ClearHistory() }

const maxExportBytes = 8 << 20

// Export asks where to save a report. An empty path means the user cancelled.
func (p *Preferences) Export(name, content string) (string, error) {
	if len(content) > maxExportBytes {
		return "", fmt.Errorf("the report is too large to save")
	}
	path, err := application.Get().Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Title: "Save report", Filename: filepath.Base(name),
	}).PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	return path, os.WriteFile(path, []byte(content), 0o600)
}
