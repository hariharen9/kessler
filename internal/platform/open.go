package platform

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

var editorCandidates = []string{"cursor", "code", "zed", "windsurf", "codium", "subl"}

// DetectEditor returns the preferred editor if installed, otherwise the first available editor.
func DetectEditor(preferred string) (string, bool) {
	if preferred != "" && !strings.EqualFold(preferred, "auto") {
		if _, err := exec.LookPath(preferred); err == nil {
			return preferred, true
		}
	}
	for _, candidate := range editorCandidates {
		if _, err := exec.LookPath(candidate); err == nil {
			return candidate, true
		}
	}
	return "", false
}

// OpenInEditor launches a single editor (preferred or first detected) on path without blocking.
func OpenInEditor(path, preferred string) (string, error) {
	editor, ok := DetectEditor(preferred)
	if !ok {
		return "", fmt.Errorf("no supported editor found in PATH (tried %s)", strings.Join(editorCandidates, ", "))
	}

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/c", "start", "", editor, path)
	} else {
		cmd = exec.Command(editor, path)
	}
	if err := cmd.Start(); err != nil {
		return editor, fmt.Errorf("failed to launch %s: %w", editor, err)
	}
	go func() { _ = cmd.Wait() }()
	return editor, nil
}

// OpenInTerminal opens a terminal window at path without blocking.
func OpenInTerminal(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		if _, err := exec.LookPath("ghostty"); err == nil {
			cmd = exec.Command("open", "-a", "Ghostty", path)
		} else if _, err := os.Stat("/Applications/iTerm.app"); err == nil {
			cmd = exec.Command("open", "-a", "iTerm", path)
		} else {
			cmd = exec.Command("open", "-a", "Terminal", path)
		}
	case "windows":
		if _, err := exec.LookPath("wt.exe"); err == nil {
			cmd = exec.Command("wt.exe", "-d", path)
		} else {
			cmd = exec.Command("cmd", "/c", "start", "cmd", "/K", "cd /d \""+path+"\"")
		}
	default:
		// Linux: try common terminal emulators in order
		switch {
		case hasCmd("ghostty"):
			cmd = exec.Command("ghostty", "--working-directory="+path)
		case hasCmd("kitty"):
			cmd = exec.Command("kitty", "--directory", path)
		case hasCmd("alacritty"):
			cmd = exec.Command("alacritty", "--working-directory", path)
		case hasCmd("wezterm"):
			cmd = exec.Command("wezterm", "start", "--cwd", path)
		case hasCmd("gnome-terminal"):
			cmd = exec.Command("gnome-terminal", "--working-directory="+path)
		case hasCmd("konsole"):
			cmd = exec.Command("konsole", "--workdir", path)
		case hasCmd("x-terminal-emulator"):
			cmd = exec.Command("x-terminal-emulator")
			cmd.Dir = path
		default:
			cmd = exec.Command("xdg-open", path)
		}
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to open terminal: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// OpenInFileManager reveals path in the OS file manager without blocking.
func OpenInFileManager(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("explorer.exe", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to open file manager: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func hasCmd(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
