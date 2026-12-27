package platform

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ActiveProcess represents a running process whose CWD is inside a project directory.
type ActiveProcess struct {
	PID  int32
	Name string
	CWD  string
}

// ProcessSnapshot captures all running process CWDs once so checking hundreds
// of projects is an instant in-memory scan instead of spawning OS queries per project.
type ProcessSnapshot struct {
	procs []ActiveProcess
}

// NewProcessSnapshotFromList constructs a snapshot from pre-collected processes (useful for tests).
func NewProcessSnapshotFromList(procs []ActiveProcess) *ProcessSnapshot {
	cleaned := make([]ActiveProcess, 0, len(procs))
	for _, p := range procs {
		if p.CWD == "" {
			continue
		}
		if abs, err := filepath.Abs(p.CWD); err == nil {
			p.CWD = filepath.Clean(abs)
		} else {
			p.CWD = filepath.Clean(p.CWD)
		}
		cleaned = append(cleaned, p)
	}
	return &ProcessSnapshot{procs: cleaned}
}

// InPath returns all processes in the snapshot whose CWD is equal to or nested inside targetPath.
// Matching is path-boundary aware so /work/app never falsely matches /work/app-2.
func (s *ProcessSnapshot) InPath(targetPath string) []ActiveProcess {
	if s == nil || len(s.procs) == 0 || targetPath == "" {
		return nil
	}

	absTarget := targetPath
	if abs, err := filepath.Abs(targetPath); err == nil {
		absTarget = abs
	}
	absTarget = filepath.Clean(absTarget)

	myPID := int32(os.Getpid())
	var matches []ActiveProcess
	for _, p := range s.procs {
		if p.PID == myPID {
			continue
		}
		if pathWithin(p.CWD, absTarget) {
			matches = append(matches, p)
		}
	}
	return matches
}

func pathWithin(candidate, root string) bool {
	if runtime.GOOS == "windows" {
		candidate = strings.ToLower(candidate)
		root = strings.ToLower(root)
	}
	if candidate == root {
		return true
	}
	sep := string(filepath.Separator)
	if !strings.HasSuffix(root, sep) {
		root += sep
	}
	return strings.HasPrefix(candidate, root)
}
