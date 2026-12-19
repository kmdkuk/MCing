package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/kmdkuk/mcing/pkg/constants"
)

func TestInstallTools(t *testing.T) {
	// Given: a binary and an empty destination directory
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "bin")
	content := []byte("binary content")
	if err := os.WriteFile(src, content, 0o600); err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()

	// When: installTools is called twice, as when the init container restarts
	for range 2 {
		if err := installTools(src, dest); err != nil {
			t.Fatalf("installTools() error = %v", err)
		}
	}

	// Then: only the executable copy is in the destination
	entries, err := os.ReadDir(dest)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != constants.AgentBinName {
		t.Fatalf("entries = %v, want only %s", entries, constants.AgentBinName)
	}
	target := filepath.Join(dest, constants.AgentBinName)
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, content) {
		t.Errorf("content = %q, want %q", got, content)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != toolFileMode {
		t.Errorf("mode = %v, want %v", info.Mode().Perm(), os.FileMode(toolFileMode))
	}
}

func TestInstallToolsErrors(t *testing.T) {
	tests := []struct {
		name string
		src  string
		dest string
	}{
		{name: "missing source", src: filepath.Join(t.TempDir(), "missing"), dest: t.TempDir()},
		{name: "missing destination", src: os.Args[0], dest: filepath.Join(t.TempDir(), "missing")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When: installTools is called with a missing path
			err := installTools(tt.src, tt.dest)

			// Then: it fails
			if err == nil {
				t.Error("installTools() error = nil, want an error")
			}
		})
	}
}

func TestInstallToolsCommand(t *testing.T) {
	// Given: an empty destination directory
	dest := t.TempDir()

	// When: the install-tools command is run
	if err := runRootCmd("install-tools", "--dest", dest); err != nil {
		t.Fatalf("install-tools error = %v", err)
	}

	// Then: the running executable is copied
	if _, err := os.Stat(filepath.Join(dest, constants.AgentBinName)); err != nil {
		t.Errorf("binary not installed: %v", err)
	}
}
