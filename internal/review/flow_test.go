package review

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hariharen9/kessler/engine"
	"github.com/hariharen9/kessler/internal/taskdialog"
)

type fakeUI struct{ pages chan taskdialog.Page }

func (u *fakeUI) Show(p taskdialog.Page) { u.pages <- p }
func (u *fakeUI) Progress(int, string)   {}

func (u *fakeUI) next(t *testing.T) taskdialog.Page {
	t.Helper()
	select {
	case p := <-u.pages:
		return p
	case <-time.After(5 * time.Second):
		t.Fatal("no new page appeared")
		return taskdialog.Page{}
	}
}

func (u *fakeUI) expectQuiet(t *testing.T) {
	t.Helper()
	select {
	case p := <-u.pages:
		t.Fatalf("unexpected page %q", p.Heading)
	case <-time.After(50 * time.Millisecond):
	}
}

type fixture struct {
	folder string
	ui     *fakeUI
	deps   Deps
	scans  atomic.Int32
	saved  chan engine.ScanHistoryEntry
}

// newFixture has one project with 2 MB of node_modules and 1 MB of dist.
func newFixture(t *testing.T) *fixture {
	folder := filepath.Join(t.TempDir(), "my-app")
	project := fakeProject(t, folder, safe("node_modules", 2*mb), deepItem("dist", mb))
	f := &fixture{
		folder: folder,
		ui:     &fakeUI{pages: make(chan taskdialog.Page, 10)},
		saved:  make(chan engine.ScanHistoryEntry, 10),
	}
	f.deps = Deps{
		Refuse: func(string) string { return "" },
		Scan: func(_ context.Context, folder string) (Scan, error) {
			f.scans.Add(1)
			return Scan{Folder: folder, Projects: []engine.Project{project}, Procs: procs()}, nil
		},
		Snapshot:  func() *engine.ProcessSnapshot { return procs() },
		Trash:     func(string) error { return nil },
		Dashboard: func(string) error { return nil },
		Save:      func(e engine.ScanHistoryEntry) { f.saved <- e },
	}
	return f
}

func (f *fixture) start() taskdialog.Page { return Start(context.Background(), f.folder, f.ui, f.deps) }

func TestFlowRefusedFolderIsNeverScanned(t *testing.T) {
	f := newFixture(t)
	f.deps.Refuse = func(string) string { return "Because." }
	p := f.start()
	expectPage(t, p, "Kessler does not clean this folder", "Because.", "")
	f.ui.expectQuiet(t)
	if f.scans.Load() != 0 {
		t.Error("the folder was scanned")
	}
}

// The menu entry passes the folder with `\.` at the end.
func TestFlowTidiesTheMenuArgument(t *testing.T) {
	f := newFixture(t)
	f.folder += string(filepath.Separator) + "."
	if p := f.start(); p.Heading != `Scanning "my-app"…` {
		t.Errorf("first page = %q", p.Heading)
	}
	if p := f.ui.next(t); p.Heading != `Clean 2.0 MB from "my-app"?` {
		t.Errorf("review page = %q", p.Heading)
	}
}

func TestFlowCleans(t *testing.T) {
	f := newFixture(t)
	if p := f.start(); p.Heading != `Scanning "my-app"…` {
		t.Errorf("first page = %q", p.Heading)
	}
	review := f.ui.next(t)
	if !review.OnButton(ButtonClean) {
		t.Fatal("the dialog closed instead of cleaning")
	}
	if p := f.ui.next(t); p.Heading != "Cleaning…" {
		t.Errorf("page = %q", p.Heading)
	}
	if p := f.ui.next(t); p.Heading != "Cleaned 2.0 MB" {
		t.Errorf("page = %q", p.Heading)
	}
	e := <-f.saved
	if e.Action != engine.ActionClean || e.ScanPath != f.folder || e.FreedSpace != 2*mb || e.TotalSize != 2*mb || e.ProjectCount != 1 {
		t.Errorf("history entry = %+v", e)
	}
	if len(f.saved) != 0 {
		t.Error("saved twice")
	}
}

func TestFlowCancelWhileScanning(t *testing.T) {
	f := newFixture(t)
	stopped := make(chan struct{})
	f.deps.Scan = func(ctx context.Context, _ string) (Scan, error) {
		<-ctx.Done()
		close(stopped)
		return Scan{}, ctx.Err()
	}
	if f.start().OnButton(taskdialog.ButtonCancel) {
		t.Error("the dialog stayed open")
	}
	<-stopped
	f.ui.expectQuiet(t)
}

func TestFlowCancelWhileCleaning(t *testing.T) {
	f := newFixture(t)
	moving, release := make(chan struct{}), make(chan struct{})
	f.deps.Trash = func(string) error {
		moving <- struct{}{}
		<-release
		return nil
	}
	f.start()
	review := f.ui.next(t)
	review.OnCheck(true) // two items, so one is left to stop
	review = f.ui.next(t)
	review.OnButton(ButtonClean)
	cleaning := f.ui.next(t)
	<-moving

	if !cleaning.OnButton(taskdialog.ButtonCancel) {
		t.Fatal("the dialog closed while an item was being moved")
	}
	stopping := f.ui.next(t)
	if stopping.Heading != "Stopping after the current item…" || !stopping.OnButton(taskdialog.ButtonCancel) {
		t.Errorf("page = %q", stopping.Heading)
	}
	if stopping.Body != "" {
		t.Errorf("the stopping page says %q", stopping.Body)
	}
	close(release)
	if p := f.ui.next(t); p.Heading != "Stopped. Cleaned 2.0 MB" {
		t.Errorf("page = %q", p.Heading)
	}
	<-f.saved
}

func TestFlowIgnoresSecondPress(t *testing.T) {
	f := newFixture(t)
	f.start()
	review := f.ui.next(t)
	review.OnButton(ButtonClean)
	if !review.OnButton(ButtonClean) {
		t.Error("the second press closed the dialog")
	}
	f.ui.next(t) // cleaning
	f.ui.next(t) // result
	<-f.saved
	f.ui.expectQuiet(t)
}

func TestFlowCheckboxDoesNotRescan(t *testing.T) {
	f := newFixture(t)
	f.start()
	review := f.ui.next(t)
	review.OnCheck(true)
	if p := f.ui.next(t); p.Heading != `Clean 3.0 MB from "my-app"?` || !p.Checked {
		t.Errorf("page = %q", p.Heading)
	}
	if f.scans.Load() != 1 {
		t.Errorf("scanned %d times", f.scans.Load())
	}
}

// The page changes a moment after the box does. A press in between must not clean a list that no
// longer matches the box.
func TestFlowIgnoresPressOnOutdatedList(t *testing.T) {
	f := newFixture(t)
	f.deps.Trash = func(path string) error { t.Errorf("deleted %s", path); return nil }
	f.start()
	review := f.ui.next(t)
	review.OnCheck(true)
	deep := f.ui.next(t)
	deep.OnCheck(false)
	if !deep.OnButton(ButtonClean) {
		t.Error("the dialog closed")
	}
	if p := f.ui.next(t); p.Heading != `Clean 2.0 MB from "my-app"?` {
		t.Errorf("page = %q", p.Heading)
	}
	f.ui.expectQuiet(t)
}

func TestFlowDetails(t *testing.T) {
	f := newFixture(t)
	var opened string
	f.deps.Dashboard = func(folder string) error { opened = folder; return nil }
	f.start()
	if f.ui.next(t).OnButton(ButtonDetails) || opened != f.folder {
		t.Errorf("want the dialog closed and the dashboard open on the folder, got %q", opened)
	}

	f = newFixture(t)
	f.deps.Dashboard = func(string) error { return errors.New("no terminal") }
	f.start()
	if !f.ui.next(t).OnButton(ButtonDetails) {
		t.Error("the dialog closed, hiding the error")
	}
	expectPage(t, f.ui.next(t), "Kessler could not open the dashboard", "no terminal", "")
}

func TestFlowScanError(t *testing.T) {
	f := newFixture(t)
	f.deps.Scan = func(context.Context, string) (Scan, error) { return Scan{}, errors.New("user rules: bad tier") }
	f.start()
	expectPage(t, f.ui.next(t), "Kessler could not scan this folder", "user rules: bad tier", "")
}

// The review page stays up for a moment after Clean is pressed.
func TestFlowCancelJustAfterClean(t *testing.T) {
	f := newFixture(t)
	moving, release := make(chan struct{}), make(chan struct{})
	f.deps.Trash = func(string) error {
		moving <- struct{}{}
		<-release
		return nil
	}
	f.deps.Dashboard = func(string) error { t.Error("opened the dashboard while cleaning"); return nil }
	f.start()
	review := f.ui.next(t)
	review.OnButton(ButtonClean)
	f.ui.next(t) // cleaning
	<-moving

	if !review.OnButton(ButtonDetails) {
		t.Error("Details closed the dialog while an item was being moved")
	}
	if !review.OnButton(taskdialog.ButtonCancel) {
		t.Fatal("Cancel closed the dialog while an item was being moved")
	}
	if p := f.ui.next(t); p.Heading != "Stopping after the current item…" {
		t.Errorf("page = %q", p.Heading)
	}
	close(release)
	f.ui.next(t) // result
	<-f.saved
}

// The result replaces the cleaning page a moment after the work ends. A press in between must not
// put "Stopping…" over the result, because nothing would ever replace it.
func TestFlowCancelJustAfterCleaningEnds(t *testing.T) {
	f := newFixture(t)
	f.start()
	f.ui.next(t).OnButton(ButtonClean)
	cleaning := f.ui.next(t)
	if p := f.ui.next(t); p.Heading != "Cleaned 2.0 MB" {
		t.Fatalf("page = %q", p.Heading)
	}
	if !cleaning.OnButton(taskdialog.ButtonCancel) {
		t.Error("the dialog closed without showing the result")
	}
	f.ui.expectQuiet(t)
}
