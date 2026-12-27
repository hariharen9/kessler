package platform

import (
	"os"
	"path/filepath"
	"runtime"
)

const appDirName = "kessler"

// ConfigDir returns the OS-standard configuration directory for Kessler
// (e.g. ~/.config/kessler on Linux, ~/Library/Application Support/kessler on macOS,
// %APPDATA%\kessler on Windows).
func ConfigDir() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		if home, herr := os.UserHomeDir(); herr == nil {
			return filepath.Join(home, ".config", appDirName)
		}
		return filepath.Join(os.TempDir(), appDirName)
	}
	return filepath.Join(dir, appDirName)
}

// LegacyConfigDir returns the older ~/.config/kessler path used before v2
// so existing user/community rules continue to load seamlessly on macOS/Windows.
func LegacyConfigDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", appDirName)
}

// ConfigFilePath returns the path to Kessler's optional config.yaml.
func ConfigFilePath() string {
	return filepath.Join(ConfigDir(), "config.yaml")
}

// UserRulesPath returns the path to custom user rules.yaml.
func UserRulesPath() string {
	return filepath.Join(ConfigDir(), "rules.yaml")
}

// CommunityRulesPath returns the path to downloaded community-rules.yaml.
func CommunityRulesPath() string {
	return filepath.Join(ConfigDir(), "community-rules.yaml")
}

// HistoryPath returns the path to the persistent sweep history ledger (JSONL).
func HistoryPath() string {
	return filepath.Join(ConfigDir(), "history.jsonl")
}

// LegacyHistoryPath returns the pre-v2 history.json location.
func LegacyHistoryPath() string {
	return filepath.Join(ConfigDir(), "history.json")
}

// CommunityMetaPath returns the path storing ETag / last update metadata for community rules.
func CommunityMetaPath() string {
	return filepath.Join(ConfigDir(), "community-rules.meta.json")
}

// LogDir returns the OS-appropriate directory for daemon logs.
func LogDir() string {
	switch runtime.GOOS {
	case "darwin":
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, "Library", "Logs", appDirName)
		}
	case "linux":
		if xdg := os.Getenv("XDG_STATE_HOME"); xdg != "" {
			return filepath.Join(xdg, appDirName)
		}
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, ".local", "state", appDirName)
		}
	}
	return filepath.Join(ConfigDir(), "logs")
}

// ResolveExistingFile checks the primary OS-standard path first, then falls back
// to the legacy ~/.config/kessler/<filename> path if present.
func ResolveExistingFile(filename string) (string, bool) {
	primary := filepath.Join(ConfigDir(), filename)
	if info, err := os.Stat(primary); err == nil && !info.IsDir() {
		return primary, true
	}
	legacyDir := LegacyConfigDir()
	if legacyDir != "" && legacyDir != ConfigDir() {
		legacy := filepath.Join(legacyDir, filename)
		if info, err := os.Stat(legacy); err == nil && !info.IsDir() {
			return legacy, true
		}
	}
	return primary, false
}

// ReadConfigFile reads a config file from ConfigDir, falling back to LegacyConfigDir.
func ReadConfigFile(filename string) ([]byte, string, error) {
	path, ok := ResolveExistingFile(filename)
	if !ok {
		return nil, path, os.ErrNotExist
	}
	data, err := os.ReadFile(path)
	return data, path, err
}

// AtomicWriteFile writes data to a temporary file in the same directory and renames it into place.
func AtomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kessler-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
