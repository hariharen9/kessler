//go:build !windows

package platform

import "github.com/laurent22/go-trash"

// MoveToTrash moves a file or directory to the native OS trash.
func MoveToTrash(absPath string) error {
	_, err := trash.MoveToTrash(absPath)
	return err
}
