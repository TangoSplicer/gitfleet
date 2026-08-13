package main

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Test 1: Mobile-friendly Path Truncation (OS-Agnostic)
func TestTruncatePath(t *testing.T) {
	tests := []struct {
		input    string
		maxLen   int
		expected string
	}{
		{filepath.FromSlash("/short/path"), 40, filepath.FromSlash("/short/path")},
		{filepath.FromSlash("/data/data/com.termux/files/home/clones/project"), 40, filepath.FromSlash(".../clones/project")},
		{filepath.FromSlash("/a/b/c/d/e/f/g"), 10, filepath.FromSlash(".../f/g")}, // Changed maxLen from 15 to 10
	}

	for _, tt := range tests {
		result := truncatePath(tt.input, tt.maxLen)
		if result != tt.expected {
			t.Errorf("truncatePath(%s, %d) = %s; want %s", tt.input, tt.maxLen, result, tt.expected)
		}
	}
}

// Test 2: Hardware-aware Worker Calculation
func TestOptimalWorkers(t *testing.T) {
	if w := getOptimalWorkers(10); w != 10 {
		t.Errorf("Expected 10 workers (override), got %d", w)
	}

	autoW := getOptimalWorkers(0)
	if autoW < 4 || autoW > 32 {
		t.Errorf("Auto-calculated workers %d outside bounds (4-32)", autoW)
	}
}

// Test 3: Bubble Tea State Machine Transitions
func TestModelUpdate(t *testing.T) {
	cfg := Config{DefaultWorkspace: "/tmp"}
	m := initialModel(cfg, "/tmp")

	if m.state != StateDashboard {
		t.Errorf("Expected initial state to be StateDashboard, got %v", m.state)
	}

	enterMsg := tea.KeyMsg{Type: tea.KeyEnter}
	newModel, _ := m.Update(enterMsg)
	updatedM := newModel.(mainModel)

	if updatedM.state != StateSwarming {
		t.Errorf("Expected state to transition to StateSwarming, got %v", updatedM.state)
	}

	qMsg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}
	_, cmd := updatedM.Update(qMsg)

	if cmd == nil {
		t.Error("Expected tea.Quit command on pressing 'q', got nil")
	}
}

// Test 4: Config Fallback Behavior
func TestLoadConfigFallback(t *testing.T) {
	tempHome := t.TempDir()
	t.Setenv("HOME", tempHome)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tempHome, ".config"))

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	if cfg.MaxWorkers != 0 {
		t.Errorf("Expected default MaxWorkers to be 0, got %d", cfg.MaxWorkers)
	}
}

func TestValidateConfigRejectsUnsafeValues(t *testing.T) {
	for _, cfg := range []Config{
		{DefaultWorkspace: "/tmp", MaxWorkers: -1},
		{DefaultWorkspace: "/tmp", MaxWorkers: maxWorkersLimit + 1},
		{DefaultWorkspace: "/tmp", IgnoreList: []string{"../secrets"}},
		{DefaultWorkspace: "/tmp", IgnoreList: []string{"nested/path"}},
	} {
		if err := validateConfig(&cfg); err == nil {
			t.Fatalf("validateConfig(%+v) accepted an unsafe configuration", cfg)
		}
	}
}

func TestValidateConfigAppliesSafeDefaults(t *testing.T) {
	cfg := Config{}
	if err := validateConfig(&cfg); err != nil {
		t.Fatalf("validateConfig returned error for empty configuration: %v", err)
	}
	if cfg.DefaultWorkspace == "" || len(cfg.IgnoreList) == 0 {
		t.Fatalf("validateConfig did not apply defaults: %+v", cfg)
	}
}

func TestPruneGoneBranchesUsesNativeGitArguments(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required for this integration test")
	}
	root := t.TempDir()
	remote := filepath.Join(root, "remote.git")
	repo := filepath.Join(root, "repo")
	for _, command := range [][]string{
		{"init", "-q", "--bare", remote},
		{"init", "-q", "-b", "main", repo},
	} {
		if output, err := exec.Command("git", command...).CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v (%s)", command, err, output)
		}
	}
	for _, args := range [][]string{
		{"config", "user.email", "test@example.invalid"},
		{"config", "user.name", "GitFleet Test"},
		{"commit", "--allow-empty", "-m", "initial"},
		{"branch", "stale"},
		{"remote", "add", "origin", remote},
		{"push", "-u", "origin", "main", "stale"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v (%s)", args, err, output)
		}
	}
	if output, err := exec.Command("git", "--git-dir", remote, "branch", "-D", "stale").CombinedOutput(); err != nil {
		t.Fatalf("delete remote branch: %v (%s)", err, output)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := pruneGoneBranches(ctx, repo); err != nil {
		t.Fatalf("pruneGoneBranches failed: %v", err)
	}
	if output, err := runGit(ctx, repo, "branch", "--list", "stale"); err != nil || output != "" {
		t.Fatalf("stale branch still exists: output=%q err=%v", output, err)
	}
}
