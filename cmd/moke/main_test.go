package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidModulePath(t *testing.T) {
	for _, path := range []string{
		"github.com/acme/arena",
		"example.com/game/worker",
	} {
		if !validModulePath(path) {
			t.Errorf("validModulePath(%q) = false", path)
		}
	}
	for _, path := range []string{
		"",
		"arena",
		"github.com//arena",
		"github.com/acme/../arena",
		"github.com/acme/arena name",
	} {
		if validModulePath(path) {
			t.Errorf("validModulePath(%q) = true", path)
		}
	}
}

func TestGenerateExamplePresets(t *testing.T) {
	root, err := repositoryRoot()
	if err != nil {
		t.Fatal(err)
	}

	for _, preset := range []string{"core", "local-worker"} {
		t.Run(preset, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "project")
			if err := generateExample(root, out, "arena", "github.com/acme/arena", preset); err != nil {
				t.Fatal(err)
			}
			for path, want := range map[string]string{
				"main.go":   filepath.Join(root, "examples", preset, "main.go"),
				"go.mod":    "module github.com/acme/arena",
				"README.md": "# arena",
			} {
				got, err := os.ReadFile(filepath.Join(out, path))
				if err != nil {
					t.Fatal(err)
				}
				if strings.HasSuffix(want, ".go") {
					source, err := os.ReadFile(want)
					if err != nil {
						t.Fatal(err)
					}
					if string(got) != string(source) {
						t.Errorf("%s does not match its example source", path)
					}
					continue
				}
				if !strings.Contains(string(got), want) {
					t.Errorf("%s does not contain %q", path, want)
				}
			}
		})
	}
}

func TestEnsureEmptyOutputRejectsExistingFiles(t *testing.T) {
	out := t.TempDir()
	if err := os.WriteFile(filepath.Join(out, "keep.txt"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ensureEmptyOutput(out); err == nil {
		t.Fatal("ensureEmptyOutput() succeeded for a non-empty directory")
	}
}

func TestRunCreatesAndValidatesLocalWorker(t *testing.T) {
	out := filepath.Join(t.TempDir(), "worker")
	err := run([]string{
		"new",
		"--name", "worker",
		"--module", "example.com/worker",
		"--preset", "local-worker",
		"--dir", out,
	}, io.Discard, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "main.go")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "go.sum")); err != nil {
		t.Fatal(err)
	}
}
