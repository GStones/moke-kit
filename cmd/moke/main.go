package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

const kitModule = "github.com/gstones/moke-kit"

var (
	namePattern   = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	modulePattern = regexp.MustCompile(`^[A-Za-z0-9.-]+(/[A-Za-z0-9._-]+)+$`)
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "moke:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] != "new" {
		if err := printUsage(stderr); err != nil {
			return fmt.Errorf("writing usage: %w", err)
		}
		return errors.New("expected command: new")
	}

	flags := flag.NewFlagSet("moke new", flag.ContinueOnError)
	flags.SetOutput(stderr)
	name := flags.String("name", "", "project name")
	modulePath := flags.String("module", "", "Go module path (defaults to example.com/<name>)")
	outputDir := flags.String("dir", "", "project directory (defaults to ./<name>)")
	preset := flags.String("preset", "game", "project preset: game, core, or local-worker")
	withPlatform := flags.Bool("with-platform", false, "include optional platform stubs in the game service")
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments; use --name")
	}
	if !namePattern.MatchString(*name) {
		return errors.New("--name must be lowercase alphanumeric or underscore, starting with a letter")
	}
	if *modulePath == "" {
		*modulePath = "example.com/" + *name
		if _, err := fmt.Fprintf(stderr, "Using default Go module path %q; set --module to customize it.\n", *modulePath); err != nil {
			return fmt.Errorf("writing default module notice: %w", err)
		}
	}
	if !validModulePath(*modulePath) {
		return fmt.Errorf("invalid Go module path %q", *modulePath)
	}
	if *outputDir == "" {
		*outputDir = "./" + *name
	}
	if *preset != "game" && *preset != "core" && *preset != "local-worker" {
		return fmt.Errorf("unknown preset %q (choose game, core, or local-worker)", *preset)
	}
	if *withPlatform && *preset != "game" {
		return errors.New("--with-platform is only supported by the game preset")
	}

	root, err := repositoryRoot()
	if err != nil {
		return err
	}
	out, err := filepath.Abs(*outputDir)
	if err != nil {
		return err
	}
	if err := ensureEmptyOutput(out); err != nil {
		return err
	}

	switch *preset {
	case "game":
		script := filepath.Join(root, ".agents", "skills", "create-game", "scripts", "scaffold.sh")
		scriptArgs := []string{"--module", *modulePath, "--name", *name, "--out", out}
		if *withPlatform {
			scriptArgs = append(scriptArgs, "--with-platform")
		}
		cmd := exec.Command("bash", append([]string{script}, scriptArgs...)...)
		cmd.Env = setEnv(os.Environ(), "MOKE_KIT_REPLACE", root)
		cmd.Stdout, cmd.Stderr = stdout, stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("scaffolding game project: %w", err)
		}
	case "core", "local-worker":
		if err := generateExample(root, out, *name, *modulePath, *preset); err != nil {
			return err
		}
		if err := configureAndValidate(out, root, stdout, stderr); err != nil {
			return err
		}
	}

	if *preset == "game" {
		if err := runGo(out, stdout, stderr, "test", "./..."); err != nil {
			return fmt.Errorf("validating generated project: %w", err)
		}
	}
	if _, err := fmt.Fprintf(stdout, "\nValidation passed (go test ./...): %s\n", out); err != nil {
		return fmt.Errorf("writing validation result: %w", err)
	}
	return nil
}

func printUsage(w io.Writer) error {
	_, err := fmt.Fprintln(w, `Create a project from a validated moke-kit preset.

Usage:
  go run ./cmd/moke new --name <name> [--module <go-module>] [--dir <path>] [--preset <preset>]

Presets:
  game         Full game service with database and messaging modules (default)
  core         Minimal Fx application
  local-worker Worker using the in-process message queue

The generated project uses this checkout of moke-kit. Remove its local replace directive
when switching to a released moke-kit version.`)
	return err
}

func validModulePath(value string) bool {
	if !modulePattern.MatchString(value) || strings.Contains(value, "//") {
		return false
	}
	for _, part := range strings.Split(value, "/") {
		if part == "." || part == ".." {
			return false
		}
	}
	return true
}

func repositoryRoot() (string, error) {
	if cwd, err := os.Getwd(); err == nil {
		if root, ok := findRepositoryRoot(cwd); ok {
			return root, nil
		}
	}
	_, source, _, ok := runtime.Caller(0)
	if ok {
		root := filepath.Clean(filepath.Join(filepath.Dir(source), "..", ".."))
		if isRepositoryRoot(root) {
			return root, nil
		}
	}
	return "", errors.New("run moke new from a moke-kit checkout")
}

func findRepositoryRoot(start string) (string, bool) {
	for dir := filepath.Clean(start); ; dir = filepath.Dir(dir) {
		if isRepositoryRoot(dir) {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
	}
}

func isRepositoryRoot(dir string) bool {
	_, goModErr := os.Stat(filepath.Join(dir, "go.mod"))
	_, scaffoldErr := os.Stat(filepath.Join(dir, ".agents", "skills", "create-game", "scripts", "scaffold.sh"))
	return goModErr == nil && scaffoldErr == nil
}

func ensureEmptyOutput(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("output path must not be a symlink: %s", path)
	}
	if !info.IsDir() {
		return fmt.Errorf("output path is not a directory: %s", path)
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("output directory is not empty: %s", path)
	}
	return nil
}

func generateExample(root, out, name, modulePath, preset string) error {
	source := filepath.Join(root, "examples", preset, "main.go")
	content, err := os.ReadFile(source)
	if err != nil {
		return fmt.Errorf("read %s preset: %w", preset, err)
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	goMod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return err
	}
	goVersion := "1.27.4"
	for _, line := range strings.Split(string(goMod), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "go" {
			goVersion = fields[1]
			break
		}
	}
	modFile := fmt.Sprintf("module %s\n\ngo %s\n\nrequire %s v0.0.0\n", modulePath, goVersion, kitModule)
	readme := fmt.Sprintf("# %s\n\nGenerated from the moke-kit `%s` preset.\n\nRun with `go run .`.\n", name, preset)
	for path, data := range map[string][]byte{
		"main.go":   content,
		"go.mod":    []byte(modFile),
		"README.md": []byte(readme),
	} {
		if err := os.WriteFile(filepath.Join(out, path), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func configureAndValidate(out, root string, stdout, stderr io.Writer) error {
	if err := runGo(out, stdout, stderr, "mod", "edit", "-replace="+kitModule+"="+root); err != nil {
		return fmt.Errorf("linking local moke-kit checkout: %w", err)
	}
	if err := runGo(out, stdout, stderr, "mod", "tidy"); err != nil {
		return fmt.Errorf("resolving project dependencies: %w", err)
	}
	return runGo(out, stdout, stderr, "test", "./...")
}

func runGo(dir string, stdout, stderr io.Writer, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = stdout, stderr
	return cmd.Run()
}

func setEnv(env []string, key, value string) []string {
	prefix := key + "="
	filtered := env[:0]
	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			filtered = append(filtered, entry)
		}
	}
	return append(filtered, prefix+value)
}
