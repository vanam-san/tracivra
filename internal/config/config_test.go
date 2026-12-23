package config

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func isolate(t *testing.T) string {
	dir := t.TempDir()
	for _, name := range []string{"XDG_CONFIG_HOME", "AppData", "HOME"} {
		t.Setenv(name, dir)
	}
	return dir
}

func TestSettingsRoundTrip(t *testing.T) {
	isolate(t)
	settings, err := Load()
	if err != nil || settings.Resolver != "system" || settings.History {
		t.Fatalf("%+v %v", settings, err)
	}
	settings.Theme = "dark"
	settings.CustomResolvers = []CustomResolver{{Name: "Home", Endpoint: "192.0.2.53", Transport: "udp"}}
	settings.Resolver = "Home"
	if err := Save(settings); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load()
	if err != nil || loaded.Resolver != "Home" || loaded.Theme != "dark" || len(loaded.CustomResolvers) != 1 {
		t.Fatalf("%+v %v", loaded, err)
	}
	loaded.CustomResolvers[0].Endpoint = "not a resolver"
	if Save(loaded) == nil {
		t.Fatal("saved an invalid resolver")
	}
}

func TestOlderAndInvalidFiles(t *testing.T) {
	isolate(t)
	path, err := location("config.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	for content, valid := range map[string]bool{`{"resolver":"system"}`: true, `{"theme":"neon"}`: false, `{`: false} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		settings, err := Load()
		if (err == nil) != valid || settings.TimeoutSeconds != 5 {
			t.Errorf("%s: %+v %v", content, settings, err)
		}
	}
}

func TestHistory(t *testing.T) {
	isolate(t)
	for _, name := range []string{"one.test", "two.test", "one.test"} {
		if err := Remember(name); err != nil {
			t.Fatal(err)
		}
	}
	targets, err := History()
	if err != nil || len(targets) != 2 || targets[0] != "one.test" {
		t.Fatal(targets, err)
	}
	if err := ClearHistory(); err != nil {
		t.Fatal(err)
	}
	if targets, _ = History(); len(targets) != 0 {
		t.Fatal(targets)
	}
}

// The desktop app starts several checks at once, and each records its target.
func TestRememberIsSafeWhenConcurrent(t *testing.T) {
	isolate(t)
	const writers = 16
	errs := make(chan error, writers)
	for i := range writers {
		go func() { errs <- Remember(fmt.Sprintf("host-%d.test", i)) }()
	}
	for range writers {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	if targets, err := History(); err != nil || len(targets) != writers {
		t.Fatalf("%d of %d targets kept: %v", len(targets), writers, err)
	}
}
