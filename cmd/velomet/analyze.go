package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

const (
	defaultPreset   = "auto"
	defaultStrategy = "mobile"
	defaultFormat   = "pretty"
	defaultTimeout  = 60 * time.Second
	keyFileMaxMode  = 0o600
)

// analyzeConfig is the resolved flag surface for `velomet analyze`.
type analyzeConfig struct {
	URL      string
	Preset   string
	Strategy string
	Format   string
	APIKey   string
	FileKey  string
	Timeout  time.Duration
}

var validPresets = map[string]bool{
	"auto": true, "wordpress": true, "nextjs": true, "vue": true, "laravel": true,
}

var validStrategies = map[string]bool{"mobile": true, "desktop": true}

var validFormats = map[string]bool{"pretty": true, "json": true, "md": true}

// parseAnalyze parses and validates the analyze arguments. Flags may appear
// before or after the positional URL (flag stops at the first non-flag token).
func parseAnalyze(args []string, stderr io.Writer) (analyzeConfig, error) {
	cfg := analyzeConfig{Preset: defaultPreset, Strategy: defaultStrategy, Format: defaultFormat, Timeout: defaultTimeout}
	flags, positional, err := splitArgs(args)
	if err != nil {
		return cfg, err
	}

	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var apiKey, apiKeyFile string
	fs.StringVar(&cfg.Preset, "preset", cfg.Preset, "auto|wordpress|nextjs|vue|laravel")
	fs.StringVar(&cfg.Strategy, "strategy", cfg.Strategy, "mobile|desktop")
	fs.StringVar(&cfg.Format, "format", cfg.Format, "pretty|json|md")
	fs.StringVar(&apiKey, "api-key", "", "PSI API key (deprecated)")
	fs.StringVar(&apiKeyFile, "api-key-file", "", "path to a 0600 PSI API key file")
	fs.DurationVar(&cfg.Timeout, "timeout", cfg.Timeout, "request timeout")
	if err := fs.Parse(flags); err != nil {
		return cfg, err
	}
	if len(positional) != 1 {
		return cfg, fmt.Errorf("analyze requires exactly one URL argument, got %d", len(positional))
	}
	cfg.URL = positional[0]
	if err := validateConfig(&cfg); err != nil {
		return cfg, err
	}
	fileKey, err := resolveKeyFile(apiKeyFile)
	if err != nil {
		return cfg, err
	}
	cfg.FileKey = fileKey
	cfg.APIKey = apiKey
	return cfg, nil
}

// validateConfig rejects values outside the frozen flag surface.
func validateConfig(cfg *analyzeConfig) error {
	if !validPresets[cfg.Preset] {
		return fmt.Errorf("invalid --preset %q: want auto|wordpress|nextjs|vue|laravel", cfg.Preset)
	}
	if !validStrategies[cfg.Strategy] {
		return fmt.Errorf("invalid --strategy %q: want mobile|desktop", cfg.Strategy)
	}
	if !validFormats[cfg.Format] {
		return fmt.Errorf("invalid --format %q: want pretty|json|md", cfg.Format)
	}
	if cfg.Timeout <= 0 {
		return errors.New("invalid --timeout: must be positive")
	}
	return nil
}

// resolveKeyFile reads a key file, rejecting any group/world-accessible mode.
// The key value is never included in returned errors.
func resolveKeyFile(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("--api-key-file: cannot stat file: %w", err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("--api-key-file: permissions %04o are too open; require 0600", info.Mode().Perm())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("--api-key-file: cannot read file: %w", err)
	}
	key := strings.TrimSpace(string(data))
	if key == "" {
		return "", errors.New("--api-key-file: file is empty")
	}
	return key, nil
}

// splitArgs separates flags from positional arguments so flags may follow the
// URL. Every analyze flag takes a value; `--name=value` is honored as-is.
func splitArgs(args []string) ([]string, []string, error) {
	flags := make([]string, 0, len(args))
	positional := make([]string, 0, 1)
	for i := 0; i < len(args); i++ {
		token := args[i]
		if token == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(token, "-") || token == "-" {
			positional = append(positional, token)
			continue
		}
		flags = append(flags, token)
		if strings.Contains(token, "=") || i+1 >= len(args) {
			continue
		}
		if strings.HasPrefix(args[i+1], "-") {
			continue
		}
		flags = append(flags, args[i+1])
		i++
	}
	return flags, positional, nil
}
