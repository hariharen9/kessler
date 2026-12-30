package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/hariharen9/kessler/internal/shellmenu"
	"github.com/spf13/cobra"
)

var (
	menuInstall   bool
	menuUninstall bool
	menuStatus    bool
)

var contextMenuCmd = &cobra.Command{
	Use:   "context-menu",
	Short: "Add \"Clean with Kessler\" to File Explorer's right-click menu",
	Long: `Right-click a folder, review what Kessler would clean, and move it to the Recycle Bin.

The entry is added for your user only and needs no administrator rights.
On Windows 11 it is under "Show more options" (Shift+F10).`,
	Args: cobra.NoArgs,
	RunE: runContextMenu,
}

func init() {
	contextMenuCmd.Flags().BoolVar(&menuInstall, "install", false, "Add the menu entry, or repair it after moving Kessler")
	contextMenuCmd.Flags().BoolVar(&menuUninstall, "uninstall", false, "Remove the menu entry")
	contextMenuCmd.Flags().BoolVar(&menuStatus, "status", false, "Show whether the menu entry is installed")
	contextMenuCmd.MarkFlagsMutuallyExclusive("install", "uninstall", "status")
	rootCmd.AddCommand(contextMenuCmd)
}

func runContextMenu(*cobra.Command, []string) error {
	if menuUninstall {
		if err := shellmenu.Uninstall(shellmenu.Classes); err != nil {
			return fmt.Errorf("could not remove the menu entry: %w", err)
		}
		fmt.Println("  Removed \"Clean with Kessler\" from the right-click menu.")
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if menuInstall {
		if err := checkInstallable(exe, os.TempDir()); err != nil {
			return err
		}
		if err := shellmenu.Install(shellmenu.Classes, exe); err != nil {
			return fmt.Errorf("could not add the menu entry: %w", err)
		}
		fmt.Println("  Right-click a folder and choose \"Clean with Kessler\". On Windows 11 it is under \"Show more options\" (Shift+F10).")
		return nil
	}

	state, target, err := shellmenu.Status(shellmenu.Classes, exe)
	if err != nil {
		return err
	}
	switch state {
	case shellmenu.Installed:
		fmt.Println("  Installed. It runs", target)
	case shellmenu.NeedsRepair:
		fmt.Println("  Needs repair. It runs", target)
		fmt.Println("  Run 'kessler context-menu --install' to point it at", exe)
	default:
		fmt.Println("  Not installed. Run 'kessler context-menu --install' to add it.")
	}
	return nil
}

// goBuildDir matches Go's build cache and its temporary folders.
var goBuildDir = regexp.MustCompile(`(?i)^go-build\d*$`)

// checkInstallable rejects copies that will not be there tomorrow, such as those from 'go run' and npx.
func checkInstallable(exe, tempDir string) error {
	rel, err := filepath.Rel(tempDir, exe)
	temporary := err == nil && rel != ".." && !strings.HasPrefix(rel, `..\`)
	for _, part := range strings.Split(filepath.ToSlash(exe), "/") {
		temporary = temporary || goBuildDir.MatchString(part) || strings.EqualFold(part, "_npx")
	}
	if temporary {
		return fmt.Errorf("%s is a temporary copy, so the menu entry would stop working; install Kessler first", exe)
	}
	return nil
}
