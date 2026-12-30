//go:build !windows

package platform

import "path/filepath"

// RealPath returns where path really is, with every link followed.
func RealPath(path string) (string, error) { return filepath.EvalSymlinks(path) }
