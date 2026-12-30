package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hariharen9/kessler/internal/taskdialog"
)

func TestReviewShowsConfigError(t *testing.T) {
	appData := t.TempDir()
	t.Setenv("APPDATA", appData)
	path := filepath.Join(appData, "kessler", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("deep: [not, a, bool]\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	page := reviewStartPage(reviewCmd, t.TempDir(), taskdialog.New())
	if page.Heading != "Kessler could not read its settings" || !strings.Contains(page.Body, "config") {
		t.Errorf("page = %q / %q", page.Heading, page.Body)
	}
}
