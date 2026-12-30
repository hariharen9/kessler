package review

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/hariharen9/kessler/engine"
	"github.com/hariharen9/kessler/internal/platform"
)

const (
	mb = int64(1024 * 1024)
	gb = 1024 * mb
)

// fakeProject creates the named artifact folders on disk and describes them with made-up sizes.
func fakeProject(t *testing.T, dir string, artifacts ...engine.Artifact) engine.Project {
	t.Helper()
	p := engine.Project{Path: dir, Type: "Node.js", Types: []string{"Node.js"}}
	for _, a := range artifacts {
		a.Path = filepath.Join(dir, a.RelPath)
		if err := os.MkdirAll(a.Path, 0o755); err != nil {
			t.Fatal(err)
		}
		p.Artifacts = append(p.Artifacts, a)
		p.TotalSize += a.Size
	}
	return p
}

func safe(rel string, size int64) engine.Artifact {
	return engine.Artifact{RelPath: rel, Size: size, Tier: engine.TierSafe, Category: engine.CategoryDeps}
}

func deepItem(rel string, size int64) engine.Artifact {
	return engine.Artifact{RelPath: rel, Size: size, Tier: engine.TierDeep, Category: engine.CategoryBuild}
}

func running(name string, pid int32, dir string) platform.ActiveProcess {
	return platform.ActiveProcess{PID: pid, Name: name, CWD: dir}
}

func procs(list ...platform.ActiveProcess) *engine.ProcessSnapshot {
	return platform.NewProcessSnapshotFromList(list)
}

func itemNames(p Plan) []string {
	var out []string
	for _, it := range p.Items {
		out = append(out, it.Artifact.RelPath)
	}
	return out
}

func TestPlanDeepAddsBuilds(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my-app")
	ignored := engine.Artifact{RelPath: "data", Size: gb, Tier: engine.TierIgnored, Category: engine.CategoryIgnored}
	s := Scan{Folder: dir, Procs: procs(), Projects: []engine.Project{
		fakeProject(t, dir, safe("node_modules", gb), deepItem("dist", 100*mb), ignored),
	}}

	if got := itemNames(s.Plan(false)); len(got) != 1 || got[0] != "node_modules" {
		t.Errorf("safe plan = %q", got)
	}
	if got := itemNames(s.Plan(true)); len(got) != 2 || got[1] != "dist" {
		t.Errorf("deep plan = %q, want node_modules and dist but never ignored data", got)
	}
	if got := s.Plan(true).Total; got != gb+100*mb {
		t.Errorf("deep total = %d", got)
	}
}

func TestCleanAllowsOnlyProcessesTheUserSaw(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	s := Scan{Folder: root, Procs: procs(running("node.exe", 900001, a)), Projects: []engine.Project{
		fakeProject(t, a, safe("node_modules", 2*mb)),
		fakeProject(t, b, safe("node_modules", mb)),
	}}
	now := procs(running("node.exe", 900001, a), running("vite.exe", 900002, b))

	var trashed []string
	res := s.Plan(false).Clean(context.Background(), nil, now,
		func(path string) error { trashed = append(trashed, path); return nil }, nil)

	if len(trashed) != 1 || trashed[0] != filepath.Join(a, "node_modules") {
		t.Errorf("trashed %q, want only project a", trashed)
	}
	if res.CleanedCount != 1 || res.BlockedCount != 1 || res.FreedSpace != 2*mb {
		t.Errorf("result = %+v", res)
	}
}

func TestCleanReportsVanishedItem(t *testing.T) {
	dir := t.TempDir()
	s := Scan{Folder: dir, Procs: procs(), Projects: []engine.Project{fakeProject(t, dir, safe("node_modules", mb))}}
	plan := s.Plan(false)
	if err := os.RemoveAll(filepath.Join(dir, "node_modules")); err != nil {
		t.Fatal(err)
	}

	res := plan.Clean(context.Background(), nil, procs(),
		func(path string) error { t.Errorf("tried to delete %s", path); return nil }, nil)

	if len(res.Items) != 1 || res.Items[0].Status != engine.StatusBlocked || res.Items[0].Reason != "already gone" {
		t.Errorf("items = %+v", res.Items)
	}
	if res.FailedCount != 0 || res.FreedSpace != 0 || res.BlockedCount != 1 {
		t.Errorf("counts = %+v", res)
	}
}

func TestCleanStopsWhenCancelled(t *testing.T) {
	root := t.TempDir()
	s := Scan{Folder: root, Procs: procs(), Projects: []engine.Project{
		fakeProject(t, filepath.Join(root, "a"), safe("node_modules", 3*mb), safe(".next", 2*mb)),
		fakeProject(t, filepath.Join(root, "b"), safe("node_modules", mb)),
	}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var announced []string
	res := s.Plan(false).Clean(ctx, nil, procs(),
		func(string) error { cancel(); return nil },
		func(done, total int, name string) {
			if done != 0 || total != 3 {
				t.Errorf("progress = %d of %d", done, total)
			}
			announced = append(announced, name)
		})

	if res.CleanedCount != 1 || res.BlockedCount != 2 || res.Items[2].Reason != "cancelled" {
		t.Errorf("result = %+v", res)
	}
	if len(announced) != 1 || announced[0] != filepath.Join("a", "node_modules") {
		t.Errorf("announced %q", announced)
	}
}
