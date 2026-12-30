// Package shellmenu manages Kessler's entry in File Explorer's right-click menu.
package shellmenu

import (
	"errors"
	"os"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Classes is where Windows looks for the current user's menu entries, relative to HKEY_CURRENT_USER.
const Classes = `Software\Classes`

const label = "Clean with Kessler"

var entries = []struct {
	key         string
	placeholder string // Explorer replaces it with the folder
	single      bool   // hide the entry when several folders are selected
}{
	{`\Directory\shell\Kessler`, "%1", true},
	{`\Directory\Background\shell\Kessler`, "%V", false}, // empty space inside an open folder
}

// State describes the menu entry.
type State int

const (
	NotInstalled State = iota
	Installed
	NeedsRepair
)

// command builds what Explorer runs. The \. keeps a drive root such as E:\ from escaping the
// closing quote.
func command(exe, placeholder string) string {
	return `"` + exe + `" review "` + placeholder + `\."`
}

// Install adds the entry, or points an existing one at exe.
func Install(classes, exe string) error {
	for _, e := range entries {
		vals := map[string]string{"MUIVerb": label}
		if e.single {
			vals["MultiSelectModel"] = "Single"
		}
		if err := write(classes+e.key, vals); err != nil {
			return err
		}
		if err := write(classes+e.key+`\command`, map[string]string{"": command(exe, e.placeholder)}); err != nil {
			return err
		}
	}
	return nil
}

// Uninstall removes the entry. It is not an error if there is none.
func Uninstall(classes string) error {
	for _, e := range entries {
		if err := deleteTree(classes + e.key); err != nil {
			return err
		}
	}
	return nil
}

// Status reports whether the entry works and runs exe. target is the program it runs now.
func Status(classes, exe string) (state State, target string, err error) {
	found, healthy := 0, 0
	for _, e := range entries {
		line, err := readCommand(classes + e.key + `\command`)
		if errors.Is(err, registry.ErrNotExist) {
			continue
		}
		if err != nil {
			return NotInstalled, "", err
		}
		found++
		program := line
		if args, err := windows.DecomposeCommandLine(line); err == nil && len(args) > 0 {
			program = args[0]
		}
		if target == "" {
			target = program
		}
		if _, err := os.Stat(program); err == nil && strings.EqualFold(line, command(exe, e.placeholder)) {
			healthy++
		}
	}
	switch {
	case found == 0:
		return NotInstalled, "", nil
	case healthy == len(entries):
		return Installed, target, nil
	default:
		return NeedsRepair, target, nil
	}
}

func write(path string, vals map[string]string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for name, value := range vals {
		if err := k.SetStringValue(name, value); err != nil {
			return err
		}
	}
	return nil
}

func readCommand(path string) (string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	line, _, err := k.GetStringValue("")
	return line, err
}

// deleteTree removes a key and everything below it, because Windows only deletes empty keys.
func deleteTree(path string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.ENUMERATE_SUB_KEYS)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	children, err := k.ReadSubKeyNames(-1)
	k.Close()
	if err != nil {
		return err
	}
	for _, child := range children {
		if err := deleteTree(path + `\` + child); err != nil {
			return err
		}
	}
	return registry.DeleteKey(registry.CURRENT_USER, path)
}
