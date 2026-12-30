package cmd

import (
	"fmt"
	"os"
	"slices"

	"github.com/charmbracelet/lipgloss"
	"github.com/hariharen9/kessler/internal/platform"
	"github.com/inconshreveable/mousetrap"
	"github.com/muesli/termenv"
	"github.com/spf13/cobra"
)

const newConsoleFlag = "new-console"

func init() {
	rootCmd.PersistentFlags().Bool(newConsoleFlag, false, "Internal use only: open a console window")
	_ = rootCmd.PersistentFlags().MarkHidden(newConsoleFlag)
}

type startup struct {
	fromExplorer bool // started by Explorer: menu entry, double-click, Win+R
	hasConsole   bool
	hasOutput    bool // standard output leads somewhere, such as a console or a pipe
}

type startupStep int

const (
	leaveConsole startupStep = iota
	openConsole
	closeConsole
)

// startupAction decides what to do about the console. The manifest stops Windows 11 24H2 and later
// from giving Kessler a console window, so the menu entry shows only its dialog. Every other
// command still needs one; older Windows always opens one, even for the menu entry.
func startupAction(args []string, s startup) startupStep {
	command := ""
	if len(args) > 0 {
		command = args[0]
	}
	switch {
	case command == "review":
		if s.fromExplorer && s.hasConsole {
			return closeConsole
		}
		return leaveConsole
	case command == "--"+newConsoleFlag:
		return openConsole
	case command == "daemon" && slices.Contains(args, "--run"): // scheduled runs stay invisible
		return leaveConsole
	case !s.hasConsole && !s.hasOutput:
		return openConsole
	}
	return leaveConsole
}

func prepareConsole(args []string) {
	if len(args) > 0 && args[0] == "review" {
		cobra.MousetrapHelpText = "" // otherwise Cobra refuses to run when Explorer starts us
	}
	step := startupAction(args, startup{
		fromExplorer: mousetrap.StartedByExplorer(),
		hasConsole:   platform.HasConsole(),
		hasOutput:    platform.HasOutput(),
	})
	switch step {
	case closeConsole:
		platform.CloseConsole()
	case openConsole:
		if err := platform.OpenConsole(); err != nil {
			fmt.Fprintln(os.Stderr, "Error: could not open a console window:", err)
			return
		}
		// Colour detection was bound to the old output when the program started.
		lipgloss.DefaultRenderer().SetOutput(termenv.NewOutput(os.Stdout))
	}
}
