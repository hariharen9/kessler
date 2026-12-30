package review

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/hariharen9/kessler/engine"
	"github.com/hariharen9/kessler/internal/taskdialog"
)

// UI is the open dialog.
type UI interface {
	Show(taskdialog.Page)
	Progress(percent int, text string)
}

// Deps are the parts of the flow that touch the outside world.
type Deps struct {
	Refuse    func(folder string) string // why the folder must not be cleaned, or ""
	Scan      func(ctx context.Context, folder string) (Scan, error)
	Snapshot  func() *engine.ProcessSnapshot
	Trash     func(absPath string) error
	Dashboard func(folder string) error
	Save      func(engine.ScanHistoryEntry)
}

type flow struct {
	folder  string
	ui      UI
	deps    Deps
	started time.Time
	scan    Scan

	// Used only by page callbacks, which all run on the dialog's thread.
	deep     bool
	cleaning bool

	mu       sync.Mutex // orders the "Stopping…" page before the result page
	finished bool
	stop     context.CancelFunc
}

// Start returns the first page and scans in the background. Later pages go to ui.
func Start(ctx context.Context, folder string, ui UI, d Deps) taskdialog.Page {
	folder = filepath.Clean(folder)
	if reason := d.Refuse(folder); reason != "" {
		return MessagePage("Kessler does not clean this folder", reason)
	}
	f := &flow{folder: folder, ui: ui, deps: d, started: time.Now()}

	scanCtx, stop := context.WithCancel(ctx)
	go func() {
		defer stop()
		scan, err := d.Scan(scanCtx, folder)
		switch {
		case scanCtx.Err() != nil: // the user closed the dialog
		case err != nil:
			ui.Show(MessagePage("Kessler could not scan this folder", err.Error()))
		default:
			f.scan = scan
			ui.Show(f.reviewPage(ctx, false))
		}
	}()

	page := ScanningPage(folder)
	page.OnButton = func(int) bool {
		stop()
		return false
	}
	return page
}

func (f *flow) reviewPage(ctx context.Context, deep bool) taskdialog.Page {
	page := ReviewPage(f.scan, deep)
	page.OnCheck = func(checked bool) {
		f.deep = checked
		f.ui.Show(f.reviewPage(ctx, checked))
	}
	page.OnButton = func(id int) bool {
		if f.cleaning { // this page stays up for a moment after Clean is pressed
			if id != ButtonClean && id != ButtonDetails {
				f.stopCleaning()
			}
			return true
		}
		switch id {
		case ButtonClean:
			if deep != f.deep { // the box has changed, but the list has not caught up yet
				return true
			}
			f.cleaning = true
			f.startCleaning(ctx, f.scan.Plan(deep))
			return true
		case ButtonDetails:
			if err := f.deps.Dashboard(f.folder); err != nil {
				f.ui.Show(MessagePage("Kessler could not open the dashboard", err.Error()))
				return true
			}
		}
		return false
	}
	return page
}

func (f *flow) startCleaning(ctx context.Context, plan Plan) {
	ctx, f.stop = context.WithCancel(ctx)
	page := CleaningPage()
	page.OnButton = func(int) bool {
		f.stopCleaning()
		return true
	}
	f.ui.Show(page)

	go func() {
		defer f.stop()
		res := plan.Clean(ctx, f.scan.DangerZone, f.deps.Snapshot(), f.deps.Trash, func(done, total int, name string) {
			f.ui.Progress(done*100/total, progressText(done, total, name))
		})
		f.deps.Save(engine.ScanHistoryEntry{
			Timestamp:    time.Now(),
			Action:       engine.ActionClean,
			ScanPath:     f.folder,
			ProjectCount: len(plan.Projects),
			TotalSize:    plan.Total,
			FreedSpace:   res.FreedSpace,
			DurationMs:   time.Since(f.started).Milliseconds(),
		})
		cancelled := slices.ContainsFunc(res.Items, func(r engine.ItemResult) bool { return r.Reason == reasonCancelled })
		f.mu.Lock()
		defer f.mu.Unlock()
		f.finished = true
		f.ui.Show(ResultPage(f.folder, res, cancelled))
	}()
}

// stopCleaning does nothing once the result is on its way: "Stopping…" would replace it for good.
func (f *flow) stopCleaning() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.finished {
		return
	}
	f.stop()
	page := CleaningPage()
	page.Heading = "Stopping after the current item…"
	page.Body = ""
	page.Progress = taskdialog.Marquee
	page.OnButton = func(int) bool { return true }
	f.ui.Show(page)
}
