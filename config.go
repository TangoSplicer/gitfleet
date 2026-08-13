package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	configDirMode   os.FileMode = 0o700
	configFileMode  os.FileMode = 0o600
	maxWorkersLimit             = 256
)

// Config represents the user's universal settings.
type Config struct {
	DefaultWorkspace string   `yaml:"default_workspace"`
	IgnoreList       []string `yaml:"ignore_directories"`
	MaxWorkers       int      `yaml:"max_workers"` // 0 means auto-calculate based on CPU
}

var defaultIgnoreList = []string{"node_modules", "target", "vendor", ".cache"}

func defaultConfig() Config {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return Config{
		DefaultWorkspace: filepath.Join(home, "clones"),
		IgnoreList:       append([]string(nil), defaultIgnoreList...),
		MaxWorkers:       0,
	}
}

func validateConfig(cfg *Config) error {
	if cfg.DefaultWorkspace == "" {
		cfg.DefaultWorkspace = defaultConfig().DefaultWorkspace
	}
	if cfg.MaxWorkers < 0 || cfg.MaxWorkers > maxWorkersLimit {
		return fmt.Errorf("max_workers must be between 0 and %d", maxWorkersLimit)
	}
	if cfg.IgnoreList == nil {
		cfg.IgnoreList = append([]string(nil), defaultIgnoreList...)
	}
	for _, name := range cfg.IgnoreList {
		if name == "" || name == "." || name == ".." || filepath.Base(name) != name || strings.ContainsAny(name, `/\\`) {
			return fmt.Errorf("ignore_directories entries must be simple directory names: %q", name)
		}
	}
	return nil
}

// LoadConfig fetches settings from the OS-aware config directory.
func LoadConfig() (Config, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return Config{}, fmt.Errorf("could not find user config dir: %w", err)
	}

	appConfigDir := filepath.Join(configDir, "gitfleet")
	configPath := filepath.Join(appConfigDir, "config.yaml")

	if _, err := os.Stat(configPath); err != nil {
		if !os.IsNotExist(err) {
			return Config{}, fmt.Errorf("could not inspect config file: %w", err)
		}
		if err := os.MkdirAll(appConfigDir, configDirMode); err != nil {
			return Config{}, fmt.Errorf("could not create config directory: %w", err)
		}
		if err := os.Chmod(appConfigDir, configDirMode); err != nil {
			return Config{}, fmt.Errorf("could not protect config directory: %w", err)
		}
		cfg := defaultConfig()
		data, err := yaml.Marshal(&cfg)
		if err != nil {
			return Config{}, fmt.Errorf("could not encode default config: %w", err)
		}
		if err := os.WriteFile(configPath, data, configFileMode); err != nil {
			return Config{}, fmt.Errorf("could not write default config: %w", err)
		}
		return cfg, nil
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return Config{}, fmt.Errorf("could not read config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("could not parse config: %w", err)
	}
	if err := validateConfig(&cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
