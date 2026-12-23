package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestValidateAndNavigate(t *testing.T) {
	screen := New("", "system")
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("EXAMPLE.com")})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !strings.Contains(screen.View(), "Hostname: example.com") {
		t.Fatal(screen.View())
	}
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("3")})
	if !strings.Contains(screen.View(), "> 3 Resolver Compare") {
		t.Fatal(screen.View())
	}
}

func TestRunDisplaysDNSDetails(t *testing.T) {
	screen := New("localhost", "system")
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
	screen, run := screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if run == nil || !strings.Contains(screen.View(), "Running…") {
		t.Fatal(screen.View())
	}
	// Deliver a fixed result so this test does not depend on the machine's resolver.
	started := screen.(model)
	screen, _ = screen.Update(completed{job: started.job, tab: 1, text: "localhost A via system\n127.0.0.1"})
	if !strings.Contains(screen.View(), "127.0.0.1") {
		t.Fatal(screen.View())
	}
}
