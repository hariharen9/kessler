package cmd

import (
	"context"
	"os"

	"github.com/hariharen9/kessler/engine"
	"github.com/hariharen9/kessler/internal/platform"
	"github.com/hariharen9/kessler/internal/review"
	"github.com/hariharen9/kessler/internal/taskdialog"
	"github.com/spf13/cobra"
	"golang.org/x/sys/windows"
)

// reviewCmd is what the "Clean with Kessler" menu entry runs. There is no console to print to, so
// every problem has to be shown in a window.
var reviewCmd = &cobra.Command{
	Use:    "review <folder>",
	Short:  "Review and clean one folder in a dialog",
	Hidden: true,
	Args:   cobra.ExactArgs(1),
	// Replaces the root's version, whose errors would go unseen. reviewStartPage loads the settings.
	PersistentPreRunE: func(*cobra.Command, []string) error { return nil },
	RunE: func(cmd *cobra.Command, args []string) error {
		dialog := taskdialog.New()
		err := dialog.Run(reviewStartPage(cmd, args[0], dialog))
		if err != nil {
			text, _ := windows.UTF16PtrFromString(err.Error())
			title, _ := windows.UTF16PtrFromString("Kessler")
			_, _ = windows.MessageBox(0, text, title, windows.MB_ICONERROR)
		}
		return err
	},
}

func init() { rootCmd.AddCommand(reviewCmd) }

func reviewStartPage(cmd *cobra.Command, folder string, dialog *taskdialog.Dialog) taskdialog.Page {
	if err := loadSettings(cmd); err != nil {
		return review.MessagePage("Kessler could not read its settings", err.Error())
	}
	return review.Start(context.Background(), folder, dialog, review.Deps{
		Refuse:   func(folder string) string { return review.CheckFolder(folder, review.Folders()) },
		Scan:     scanForReview,
		Snapshot: engine.SnapshotActiveProcesses,
		Trash:    func(path string) error { return platform.MoveToTrashConfirm(path, dialog.Handle()) },
		Dashboard: func(folder string) error {
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			return platform.DashboardCommand(exe, folder).Start()
		},
		Save: engine.SaveEntry,
	})
}

func scanForReview(ctx context.Context, folder string) (review.Scan, error) {
	scanner, err := newScanner()
	if err != nil {
		return review.Scan{}, err
	}
	projects, err := scanner.Scan(ctx, []string{folder}, engine.ScanOptions{}, nil)
	if err != nil {
		return review.Scan{}, err
	}
	return review.Scan{
		Folder:     folder,
		Projects:   projects,
		Unverified: scanner.UnverifiedRepos(),
		Procs:      engine.SnapshotActiveProcesses(),
		DangerZone: scanner.Config.DangerZone,
	}, nil
}
