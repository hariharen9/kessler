// Package review decides what the "Clean with Kessler" dialog offers, says and does.
package review

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/hariharen9/kessler/internal/platform"
)

const (
	refuseDrive       = "This is a whole drive. Pick a project folder instead."
	refuseSystem      = "This folder belongs to Windows or your installed apps."
	refuseHome        = "This is your home folder. Pick a project folder inside it."
	refuseTools       = "This folder holds installed tools, not a project."
	refuseNodeModules = "This is inside node_modules. Pick the project folder that contains it."
	refuseMissing     = "This folder no longer exists."
)

// SystemFolders are the places the dialog must not clean.
type SystemFolders struct {
	Home      string
	Protected []string // each folder and everything inside it
}

// CheckFolder returns why folder must not be cleaned, or "" when it is fine.
func CheckFolder(folder string, sys SystemFolders) string {
	folder = filepath.Clean(folder)
	if isRoot(folder) {
		return refuseDrive
	}
	info, err := os.Stat(folder)
	if err != nil || !info.IsDir() {
		return refuseMissing
	}
	if reason := checkLocation(folder, sys); reason != "" {
		return reason
	}
	// The folder may be a link to somewhere that must be refused.
	real, err := platform.RealPath(folder)
	if err != nil {
		return refuseMissing
	}
	return checkLocation(real, sys.resolved())
}

// resolved follows links in the system folders themselves, such as a profile moved to another drive.
func (sys SystemFolders) resolved() SystemFolders {
	resolve := func(dir string) string {
		if real, err := platform.RealPath(dir); err == nil {
			return real
		}
		return dir
	}
	out := SystemFolders{Home: resolve(sys.Home)}
	for _, dir := range sys.Protected {
		out.Protected = append(out.Protected, resolve(dir))
	}
	return out
}

func checkLocation(folder string, sys SystemFolders) string {
	if isRoot(folder) {
		return refuseDrive
	}
	for _, protected := range sys.Protected {
		if _, ok := pathInside(protected, folder); ok {
			return refuseSystem
		}
	}
	if _, ok := pathInside(folder, sys.Home); ok {
		return refuseHome
	}
	if rel, ok := pathInside(sys.Home, folder); ok && strings.HasPrefix(rel, ".") {
		return refuseTools
	}
	for _, part := range strings.Split(filepath.ToSlash(folder), "/") {
		if strings.EqualFold(part, "node_modules") {
			return refuseNodeModules
		}
	}
	return ""
}

func isRoot(folder string) bool { return filepath.Dir(folder) == folder }

// pathInside reports whether target is parent or below it, and its path relative to parent.
// Case is ignored, as Windows does.
func pathInside(parent, target string) (rel string, ok bool) {
	if parent == "" || target == "" {
		return "", false
	}
	parent, target = filepath.Clean(parent), filepath.Clean(target)
	if strings.EqualFold(parent, target) {
		return "", true
	}
	if !strings.HasSuffix(parent, string(filepath.Separator)) {
		parent += string(filepath.Separator)
	}
	if len(target) > len(parent) && strings.EqualFold(target[:len(parent)], parent) {
		return target[len(parent):], true
	}
	return "", false
}
