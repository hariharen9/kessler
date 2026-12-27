package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestNodeVersionMatchesFuzzy(t *testing.T) {
	if !nodeVersionMatches("v18.20.4", "18") {
		t.Fatalf("expected 18 to match v18.20.4")
	}
	if !nodeVersionMatches("v20.11.0", "v20.11") {
		t.Fatalf("expected v20.11 to match v20.11.0")
	}
	if nodeVersionMatches("v18.20.4", "20") {
		t.Fatalf("did not expect 20 to match v18.20.4")
	}
}

func TestParseRustToolchainChannel(t *testing.T) {
	toml := "[toolchain]\nchannel = \"1.79.0\"\ncomponents = [\"clippy\"]\n"
	if got := parseRustToolchainChannel(toml); got != "1.79.0" {
		t.Fatalf("expected 1.79.0, got %q", got)
	}
}

func TestAuditToolchainsSizesUnusedVersions(t *testing.T) {
	home := t.TempDir()
	proj := t.TempDir()
	_ = os.WriteFile(filepath.Join(proj, ".python-version"), []byte("3.12.1\n"), 0o644)

	t.Setenv("PYENV_ROOT", filepath.Join(home, ".pyenv"))
	t.Setenv("NVM_HOME", filepath.Join(home, "no-nvm"))
	t.Setenv("RUSTUP_HOME", filepath.Join(home, "no-rustup"))
	t.Setenv("RBENV_ROOT", filepath.Join(home, "no-rbenv"))
	t.Setenv("SDKMAN_DIR", filepath.Join(home, "no-sdkman"))
	t.Setenv("FNM_DIR", filepath.Join(home, "no-fnm"))

	usedDir := filepath.Join(home, ".pyenv", "versions", "3.12.1")
	oldDir := filepath.Join(home, ".pyenv", "versions", "3.9.10")
	_ = os.MkdirAll(usedDir, 0o755)
	_ = os.MkdirAll(oldDir, 0o755)
	_ = os.WriteFile(filepath.Join(oldDir, "python.bin"), make([]byte, 2048), 0o644)

	tcs := auditToolchains(context.Background(), home, []Project{{Path: proj}})
	var py *Toolchain
	for i := range tcs {
		if tcs[i].Manager == "pyenv" {
			py = &tcs[i]
		}
	}
	if py == nil {
		t.Fatalf("expected pyenv toolchain in audit results, got %+v", tcs)
	}
	foundOld := false
	for _, v := range py.UnusedVersions {
		if v.Name == "3.9.10" {
			foundOld = true
			if v.Size != 2048 {
				t.Fatalf("expected measured size 2048, got %d", v.Size)
			}
		}
		if v.Name == "3.12.1" {
			t.Fatalf("pinned 3.12.1 should not be flagged as unused")
		}
	}
	if !foundOld {
		t.Fatalf("expected 3.9.10 in unused versions, got %+v", py.UnusedVersions)
	}
}
