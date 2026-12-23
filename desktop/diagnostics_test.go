package main

import (
	"context"
	"errors"
	"testing"

	"tracivra/internal/config"
)

func isolate(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"XDG_CONFIG_HOME", "AppData", "HOME"} {
		t.Setenv(name, dir)
	}
}

func TestValidateNormalizesWithoutNetwork(t *testing.T) {
	service := &Diagnostics{}
	for input, want := range map[string]TargetInfo{
		"https://EXAMPLE.com/a": {Display: "EXAMPLE.com", Value: "example.com", Kind: "domain"},
		"[2001:db8::1]":         {Display: "2001:db8::1", Value: "2001:db8::1", Kind: "ip"},
	} {
		if got, err := service.Validate(input); err != nil || got != want {
			t.Errorf("%s: %+v %v", input, got, err)
		}
	}
	if _, err := service.Validate("bad host"); err == nil {
		t.Error("accepted invalid input")
	}
}

func TestHistoryIsOptIn(t *testing.T) {
	isolate(t)
	if _, _, err := begin("example.test"); err != nil {
		t.Fatal(err)
	}
	if targets, _ := config.History(); len(targets) != 0 {
		t.Fatal("history was saved while off")
	}
	settings := config.Default()
	settings.History = true
	if err := config.Save(settings); err != nil {
		t.Fatal(err)
	}
	if _, _, err := begin("example.test"); err != nil {
		t.Fatal(err)
	}
	if targets, _ := config.History(); len(targets) != 1 {
		t.Fatal(targets)
	}
}

func TestCustomResolverKeepsItsTransport(t *testing.T) {
	settings := config.Default()
	settings.CustomResolvers = []config.CustomResolver{{Name: "Office", Endpoint: "https://dns.example/dns-query", Transport: "doh"}}
	if got := options(settings, "Office", "udp"); got.Transport != "doh" || got.Resolver != "https://dns.example/dns-query" {
		t.Fatalf("%+v", got)
	}
	if got := pingResolver(settings, "Office"); got != "system" {
		t.Fatal(got)
	}
}

func TestCancelledPingReportsCancellation(t *testing.T) {
	isolate(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	service := &Diagnostics{emit: func(string, any) {}}
	_, err := service.Ping(ctx, "1", "127.0.0.1", PingRequest{Count: 1, IntervalMS: 1000, Family: "auto", Resolver: "system"})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
