package cmd

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// captureOutput returns what run writes to stdout and stderr.
func captureOutput(t *testing.T, run func() error) (stdout, stderr string) {
	t.Helper()
	oldOut, oldErr := os.Stdout, os.Stderr
	defer func() { os.Stdout, os.Stderr = oldOut, oldErr }()

	var files [2]*os.File
	for i := range files {
		f, err := os.CreateTemp(t.TempDir(), "out")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		files[i] = f
	}
	os.Stdout, os.Stderr = files[0], files[1]
	if err := run(); err != nil {
		t.Fatal(err)
	}
	var text [2]string
	for i, f := range files {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(f)
		if err != nil {
			t.Fatal(err)
		}
		text[i] = string(data)
	}
	return text[0], text[1]
}

func TestCommandsSayWhenGitCouldNotCheck(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	rules, err := os.ReadFile(filepath.Join("..", "assets", "default-rules.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	oldRules, oldConfig := RulesData, userConfig
	t.Cleanup(func() { RulesData, userConfig, scanJSON, cleanJSON = oldRules, oldConfig, false, false })
	RulesData = rules

	config := t.TempDir() // scans are saved to the history
	for _, name := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME", "USERPROFILE"} {
		t.Setenv(name, config)
	}
	repo := filepath.Join(t.TempDir(), "my-repo")
	if err := os.MkdirAll(filepath.Join(repo, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	for name, content := range map[string]string{
		"package.json": "{}", "node_modules/a.js": "x", ".git/index": "not a git index",
	} {
		if err := os.WriteFile(filepath.Join(repo, filepath.FromSlash(name)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	userConfig.Daemon.Paths = []string{repo}

	for _, tt := range []struct {
		name string
		json bool
		run  func() error
	}{
		{"scan", false, func() error { return runScan(scanCmd, []string{repo}) }},
		{"scan --json", true, func() error { return runScan(scanCmd, []string{repo}) }},
		{"clean", false, func() error { return runClean(cleanCmd, []string{repo}) }},
		{"clean --json", true, func() error { return runClean(cleanCmd, []string{repo}) }},
		{"daemon", false, func() error { return runDaemonCheck(false) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			scanJSON, cleanJSON = tt.json, tt.json
			stdout, stderr := captureOutput(t, tt.run)
			if !strings.Contains(stderr, "Git could not check "+repo) {
				t.Errorf("no warning about the repository; stderr = %q", stderr)
			}
			if strings.Contains(stdout, "Orbit is clear") {
				t.Error("says all is clear, but the repository was not checked")
			}
			if tt.json && strings.Contains(stdout, "Git could not check") {
				t.Error("the warning is mixed into the JSON")
			}
		})
	}
}
