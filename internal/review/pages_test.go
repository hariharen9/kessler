package review

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hariharen9/kessler/engine"
	"github.com/hariharen9/kessler/internal/taskdialog"
)

func buttonTexts(p taskdialog.Page) string {
	var out []string
	for _, b := range p.Buttons {
		out = append(out, b.Text)
	}
	return strings.Join(out, ", ")
}

func expectPage(t *testing.T, got taskdialog.Page, heading, body, buttons string) {
	t.Helper()
	if got.Heading != heading {
		t.Errorf("heading = %q\n      want %q", got.Heading, heading)
	}
	if got.Body != body {
		t.Errorf("body = %q\n   want %q", got.Body, body)
	}
	if b := buttonTexts(got); b != buttons {
		t.Errorf("buttons = %q, want %q", b, buttons)
	}
}

func TestReviewOneProject(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my-app")
	s := Scan{Folder: dir, Procs: procs(), Projects: []engine.Project{
		fakeProject(t, dir, safe("node_modules", gb), safe(".next", 512*mb), deepItem("dist", 512*mb)),
	}}

	p := ReviewPage(s, false)
	expectPage(t, p, `Clean 1.5 GB from "my-app"?`, "node_modules – 1.0 GB\n.next – 512.0 MB", "Move to Recycle Bin, Details")
	if p.Dismiss != taskdialog.ButtonCancel || p.Warning || p.Checked || p.Checkbox != "Include builds and binaries (deep)" {
		t.Errorf("page = %+v", p)
	}

	p = ReviewPage(s, true)
	expectPage(t, p, `Clean 2.0 GB from "my-app"?`, "node_modules – 1.0 GB\n.next – 512.0 MB\ndist – 512.0 MB", "Move to Recycle Bin, Details")
	if !p.Checked {
		t.Error("the box must stay ticked")
	}
}

func TestReviewHidesCheckboxThatAddsNothing(t *testing.T) {
	dir := t.TempDir()
	s := Scan{Folder: dir, Procs: procs(), Projects: []engine.Project{fakeProject(t, dir, safe("node_modules", mb))}}
	if p := ReviewPage(s, false); p.Checkbox != "" {
		t.Errorf("checkbox = %q", p.Checkbox)
	}
}

func TestReviewListsFiveLargestProjects(t *testing.T) {
	root := t.TempDir()
	s := Scan{Folder: root, Procs: procs()}
	for i := 1; i <= 7; i++ {
		s.Projects = append(s.Projects, fakeProject(t, filepath.Join(root, fmt.Sprintf("app-%d", i)), safe("node_modules", int64(i)*mb)))
	}
	expectPage(t, ReviewPage(s, false), fmt.Sprintf("Clean 28.0 MB from %q?", filepath.Base(root)),
		"app-7 – 7.0 MB\napp-6 – 6.0 MB\napp-5 – 5.0 MB\napp-4 – 4.0 MB\napp-3 – 3.0 MB\nand 2 more",
		"Move to Recycle Bin, Details")
}

func TestReviewShowsWhereANestedProjectIs(t *testing.T) {
	root := t.TempDir()
	s := Scan{Folder: root, Procs: procs(), Projects: []engine.Project{
		fakeProject(t, filepath.Join(root, "web"), safe("node_modules", mb)),
	}}
	if got, want := ReviewPage(s, false).Body, filepath.Join("web", "node_modules")+" – 1.0 MB"; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

func TestReviewWarnsAboutRunningPrograms(t *testing.T) {
	root := t.TempDir()
	web := filepath.Join(root, "web-app")
	webProject := fakeProject(t, web, safe("node_modules", 2*mb))

	one := Scan{Folder: web, Procs: procs(running("node.exe", 900001, web), running("node.exe", 900002, web)), Projects: []engine.Project{webProject}}
	p := ReviewPage(one, false)
	expectPage(t, p, `Clean 2.0 MB from "web-app"?`, "node_modules – 2.0 MB\n\n! node.exe is running in this folder", "Clean anyway, Details")
	if !p.Warning {
		t.Error("warning icon missing")
	}

	many := Scan{Folder: root, Procs: procs(running("node.exe", 900001, web), running("pwsh.exe", 900002, web)), Projects: []engine.Project{
		webProject, fakeProject(t, filepath.Join(root, "api"), safe("vendor", mb)),
	}}
	if got := ReviewPage(many, false).Body; !strings.HasSuffix(got, "\n\n! node.exe and pwsh.exe are running in web-app") {
		t.Errorf("body = %q", got)
	}
}

func TestReviewWithNothingSafe(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my-app")
	s := Scan{Folder: dir, Procs: procs(), Projects: []engine.Project{fakeProject(t, dir, deepItem("dist", mb))}}
	p := ReviewPage(s, false)
	expectPage(t, p, `Nothing safe to clean in "my-app"`, "Tick the box to include builds and binaries.", "Details")
	if p.Checkbox == "" {
		t.Error("the checkbox is the only way forward, but it is hidden")
	}
	expectPage(t, ReviewPage(s, true), `Clean 1.0 MB from "my-app"?`, "dist – 1.0 MB", "Move to Recycle Bin, Details")
}

func TestReviewWithNothingAtAll(t *testing.T) {
	p := ReviewPage(Scan{Folder: filepath.Join(t.TempDir(), "my-app"), Procs: procs()}, false)
	expectPage(t, p, `Nothing to clean in "my-app"`, "", "Details")
	if p.Dismiss != taskdialog.ButtonClose {
		t.Error("want a Close button")
	}
}

func TestReviewSaysWhenGitCouldNotCheck(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "my-app")
	const line = `Git could not check my-app, so Kessler left it alone. Run "git status" there to see why.`

	expectPage(t, ReviewPage(Scan{Folder: app, Unverified: []string{app}, Procs: procs()}, false),
		`Could not check "my-app"`, line, "Details")

	s := Scan{Folder: root, Unverified: []string{app}, Procs: procs(), Projects: []engine.Project{
		fakeProject(t, filepath.Join(root, "other"), safe("node_modules", mb)),
	}}
	if got := ReviewPage(s, false).Body; !strings.HasSuffix(got, "\n\n"+line) {
		t.Errorf("body = %q", got)
	}
}

func TestResultPage(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "my-app")
	item := func(rel string, status engine.ItemStatus, reason string) engine.ItemResult {
		return engine.ItemResult{Status: status, Reason: reason, Item: engine.CleanItem{
			ProjectRoot: folder, Artifact: engine.Artifact{Path: filepath.Join(folder, rel), RelPath: rel},
		}}
	}
	const space = "The space comes back when you empty the Recycle Bin."

	expectPage(t, ResultPage(folder, engine.CleanResult{CleanedCount: 1, FreedSpace: gb}, false), "Cleaned 1.0 GB", space, "")

	mixed := engine.CleanResult{CleanedCount: 1, FreedSpace: gb, Items: []engine.ItemResult{
		item("node_modules", engine.StatusCleaned, ""),
		item(".next", engine.StatusBlocked, "already gone"),
		item("dist", engine.StatusFailed, "access denied"),
	}}
	expectPage(t, ResultPage(folder, mixed, false), "Cleaned 1.0 GB",
		space+"\n\nSkipped .next: already gone\nFailed dist: access denied", "")

	stopped := engine.CleanResult{CleanedCount: 1, FreedSpace: gb, Items: []engine.ItemResult{item("x", engine.StatusBlocked, "cancelled")}}
	expectPage(t, ResultPage(folder, stopped, true), "Stopped. Cleaned 1.0 GB", space, "")
	expectPage(t, ResultPage(folder, engine.CleanResult{}, true), "Stopped. Nothing was cleaned", "", "")

	var failed engine.CleanResult
	for i := range 7 {
		failed.Items = append(failed.Items, item(fmt.Sprint("f", i), engine.StatusFailed, errors.New("busy").Error()))
	}
	p := ResultPage(folder, failed, false)
	if p.Heading != "Nothing was cleaned" || !strings.HasSuffix(p.Body, "Failed f4: busy\nand 2 more") || p.Dismiss != taskdialog.ButtonClose {
		t.Errorf("page = %+v", p)
	}
}

// Windows only lets text be replaced later if the page starts with some.
func TestCleaningPageStartsWithText(t *testing.T) {
	if CleaningPage().Body == "" {
		t.Error("no text, so the names of the items being moved would never appear")
	}
}
