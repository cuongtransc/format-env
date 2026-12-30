package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"testing"
)

// Test helpers: the shapes the first tests were written against.

// Test helpers: the shapes the first tests were written against.

// readConfigFile reads the key-value pairs from a .env file; a missing file reads as empty.
func readConfigFile(filePath string) (map[string]string, error) {
	content, err := os.ReadFile(filePath)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	config, _ := parseEnv(string(content))
	return config, nil
}

// formatEnv renders <envDir>/_template.env into <envDir>/<stage>.env.
func formatEnv(envDir string, stage string) error {
	return renderStage(envDir, stage, false, io.Discard)
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}
