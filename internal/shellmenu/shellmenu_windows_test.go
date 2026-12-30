package shellmenu

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// testClasses is a private stand-in for Software\Classes, so the real menu is never touched.
func testClasses(t *testing.T) string {
	t.Helper()
	classes := fmt.Sprintf(`Software\KesslerTest-%d-%s`, os.Getpid(), t.Name())
	t.Cleanup(func() {
		if err := deleteTree(classes); err != nil {
			t.Errorf("cleaning up %s: %v", classes, err)
		}
	})
	return classes
}

func fakeExe(t *testing.T, name string) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(exe, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	return exe
}

func values(t *testing.T, path string) map[string]string {
	t.Helper()
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer k.Close()
	names, err := k.ReadValueNames(-1)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, n := range names {
		if out[n], _, err = k.GetStringValue(n); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestInstallWritesBothEntries(t *testing.T) {
	classes := testClasses(t)
	for _, exe := range []string{`C:\old\kessler.exe`, `C:\my tools\kessler.exe`} { // the second repairs the first
		if err := Install(classes, exe); err != nil {
			t.Fatal(err)
		}
		want := map[string]map[string]string{
			`\Directory\shell\Kessler`:                    {"MUIVerb": "Clean with Kessler", "MultiSelectModel": "Single"},
			`\Directory\shell\Kessler\command`:            {"": `"` + exe + `" review "%1\."`},
			`\Directory\Background\shell\Kessler`:         {"MUIVerb": "Clean with Kessler"},
			`\Directory\Background\shell\Kessler\command`: {"": `"` + exe + `" review "%V\."`},
		}
		for path, vals := range want {
			if got := values(t, classes+path); fmt.Sprint(got) != fmt.Sprint(vals) {
				t.Errorf("%s = %q, want %q", path, got, vals)
			}
		}
	}
}

func TestUninstallLeavesOtherEntries(t *testing.T) {
	classes := testClasses(t)
	if err := Install(classes, `C:\kessler.exe`); err != nil {
		t.Fatal(err)
	}
	other := classes + `\Directory\shell\Other`
	k, _, err := registry.CreateKey(registry.CURRENT_USER, other, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	if err := k.SetStringValue("MUIVerb", "Other"); err != nil {
		t.Fatal(err)
	}
	k.Close()

	for range 2 { // removing an absent entry is fine
		if err := Uninstall(classes); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{`\Directory\shell\Kessler`, `\Directory\Background\shell\Kessler`} {
		if _, err := registry.OpenKey(registry.CURRENT_USER, classes+path, registry.QUERY_VALUE); !errors.Is(err, registry.ErrNotExist) {
			t.Errorf("%s still exists (%v)", path, err)
		}
	}
	if got := values(t, other)["MUIVerb"]; got != "Other" {
		t.Errorf("another program's entry was damaged: %q", got)
	}
}

func TestStatus(t *testing.T) {
	classes := testClasses(t)
	exe, moved := fakeExe(t, "kessler.exe"), fakeExe(t, "kessler.exe")
	expect := func(when string, exe string, want State, wantTarget string) {
		t.Helper()
		state, target, err := Status(classes, exe)
		if err != nil || state != want || target != wantTarget {
			t.Errorf("%s: %v, %q, %v; want %v, %q", when, state, target, err, want, wantTarget)
		}
	}

	expect("before install", exe, NotInstalled, "")
	if err := Install(classes, exe); err != nil {
		t.Fatal(err)
	}
	expect("installed", exe, Installed, exe)
	expect("installed, other letter case", strings.ToUpper(exe), Installed, exe)
	expect("run from another copy", moved, NeedsRepair, exe)

	if err := deleteTree(classes + `\Directory\Background\shell\Kessler`); err != nil {
		t.Fatal(err)
	}
	expect("half removed", exe, NeedsRepair, exe)

	if err := Install(classes, exe); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(exe); err != nil {
		t.Fatal(err)
	}
	expect("program deleted", exe, NeedsRepair, exe)
}

func TestMenuCommandArgumentSurvivesDriveRoot(t *testing.T) {
	for _, e := range entries {
		for _, folder := range []string{`E:\`, `E:\a b`, `E:\a & b`, `\\server\share`} {
			line := command(`C:\my tools\kessler.exe`, e.placeholder)
			line = strings.ReplaceAll(line, e.placeholder, folder)
			args, err := windows.DecomposeCommandLine(line)
			if err != nil {
				t.Fatal(err)
			}
			if len(args) != 3 || args[1] != "review" || filepath.Clean(args[2]) != filepath.Clean(folder+`\`) && filepath.Clean(args[2]) != folder {
				t.Errorf("%s becomes %q", folder, args)
			}
		}
	}
}
