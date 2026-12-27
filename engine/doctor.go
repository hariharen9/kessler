package engine

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// ToolchainVersion describes one installed (and unused) runtime version with its measured size.
type ToolchainVersion struct {
	Name         string `json:"name"`
	Path         string `json:"path"`
	Size         int64  `json:"size"`
	UninstallCmd string `json:"uninstallCmd"`
}

// Toolchain summarizes installed vs. used vs. unused versions for a runtime manager.
type Toolchain struct {
	Name           string             `json:"name"`
	Manager        string             `json:"manager"`
	Description    string             `json:"description"`
	Path           string             `json:"path"`
	ActiveVersion  string             `json:"activeVersion,omitempty"`
	Installed      []string           `json:"installed"`
	InUse          []string           `json:"inUse,omitempty"`
	Unused         []string           `json:"unused"`
	UnusedVersions []ToolchainVersion `json:"unusedVersions"`
	Reclaimable    int64              `json:"reclaimable"`
}

// GetUnusedToolchains audits installed runtime versions across nvm, fnm, rustup, pyenv,
// rbenv, SDKMAN, asdf, and mise, cross-referenced against the scanned projects, and computes
// real disk sizes for every unused version concurrently.
func GetUnusedToolchains(ctx context.Context, projects []Project) []Toolchain {
	if ctx == nil {
		ctx = context.Background()
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return auditToolchains(ctx, home, projects)
}

func auditToolchains(ctx context.Context, home string, projects []Project) []Toolchain {
	var raw []Toolchain

	if tc := auditNodeNVM(ctx, home, projects); tc != nil {
		raw = append(raw, *tc)
	}
	if tc := auditNodeFNM(ctx, home, projects); tc != nil {
		raw = append(raw, *tc)
	}
	if tc := auditRustup(ctx, home, projects); tc != nil {
		raw = append(raw, *tc)
	}
	if tc := auditPyenv(ctx, home, projects); tc != nil {
		raw = append(raw, *tc)
	}
	if tc := auditRbenv(ctx, home, projects); tc != nil {
		raw = append(raw, *tc)
	}
	if tc := auditSDKMANJava(ctx, home, projects); tc != nil {
		raw = append(raw, *tc)
	}
	if tc := auditMulti(home, projects); tc != nil {
		raw = append(raw, *tc)
	}

	// Calculate sizes for all unused versions concurrently (capped workers).
	type sizeJob struct {
		ti int
		vi int
		p  string
	}
	var jobs []sizeJob
	for i := range raw {
		for j := range raw[i].UnusedVersions {
			jobs = append(jobs, sizeJob{ti: i, vi: j, p: raw[i].UnusedVersions[j].Path})
		}
	}
	if len(jobs) > 0 {
		ch := make(chan sizeJob, len(jobs))
		for _, job := range jobs {
			ch <- job
		}
		close(ch)
		workers := 6
		if workers > len(jobs) {
			workers = len(jobs)
		}
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for job := range ch {
					if ctx.Err() != nil {
						return
					}
					raw[job.ti].UnusedVersions[job.vi].Size = dirSizeCtx(ctx, job.p)
				}
			}()
		}
		wg.Wait()
	}

	for i := range raw {
		var total int64
		for _, v := range raw[i].UnusedVersions {
			total += v.Size
		}
		raw[i].Reclaimable = total
		sort.Slice(raw[i].UnusedVersions, func(a, b int) bool {
			return raw[i].UnusedVersions[a].Size > raw[i].UnusedVersions[b].Size
		})
	}

	sort.Slice(raw, func(i, j int) bool {
		return raw[i].Reclaimable > raw[j].Reclaimable
	})
	return raw
}

func auditNodeNVM(ctx context.Context, home string, projects []Project) *Toolchain {
	nvmPath := filepath.Join(home, ".nvm", "versions", "node")
	if v := os.Getenv("NVM_HOME"); v != "" {
		nvmPath = v
	} else if runtime.GOOS == "windows" {
		if appdata := os.Getenv("APPDATA"); appdata != "" {
			nvmPath = filepath.Join(appdata, "nvm")
		}
	}

	installed := listSubdirs(nvmPath, nil)
	if len(installed) == 0 {
		return nil
	}

	pins := collectFilePins(projects, ".nvmrc", ".node-version")
	active := commandOutput(ctx, "node", "-v")

	return buildToolchain("Node.js", "nvm", "Node.js versions managed by nvm", nvmPath, active, installed, pins, nodeVersionMatches, func(ver string) string {
		return fmt.Sprintf("nvm uninstall %s", ver)
	})
}

func auditNodeFNM(ctx context.Context, home string, projects []Project) *Toolchain {
	fnmDir := envOr("FNM_DIR", filepath.Join(home, ".local", "share", "fnm"))
	if runtime.GOOS == "darwin" && os.Getenv("FNM_DIR") == "" {
		if _, err := os.Stat(filepath.Join(home, "Library", "Application Support", "fnm", "node-versions")); err == nil {
			fnmDir = filepath.Join(home, "Library", "Application Support", "fnm")
		}
	} else if runtime.GOOS == "windows" && os.Getenv("FNM_DIR") == "" {
		if appdata := os.Getenv("APPDATA"); appdata != "" {
			fnmDir = filepath.Join(appdata, "fnm")
		}
	}
	versionsDir := filepath.Join(fnmDir, "node-versions")
	installed := listSubdirs(versionsDir, func(name string) bool { return name != "aliases" })
	if len(installed) == 0 {
		return nil
	}

	pins := collectFilePins(projects, ".nvmrc", ".node-version")
	active := commandOutput(ctx, "node", "-v")
	return buildToolchain("Node.js", "fnm", "Node.js versions managed by fnm", versionsDir, active, installed, pins, nodeVersionMatches, func(ver string) string {
		return fmt.Sprintf("fnm uninstall %s", ver)
	})
}

func auditRustup(ctx context.Context, home string, projects []Project) *Toolchain {
	rustupHome := envOr("RUSTUP_HOME", filepath.Join(home, ".rustup"))
	tcPath := filepath.Join(rustupHome, "toolchains")
	installed := listSubdirs(tcPath, nil)
	if len(installed) == 0 {
		return nil
	}

	var pins []string
	for _, p := range projects {
		if data, err := os.ReadFile(filepath.Join(p.Path, "rust-toolchain")); err == nil {
			if v := strings.TrimSpace(string(data)); v != "" {
				pins = append(pins, v)
			}
		}
		if data, err := os.ReadFile(filepath.Join(p.Path, "rust-toolchain.toml")); err == nil {
			if ch := parseRustToolchainChannel(string(data)); ch != "" {
				pins = append(pins, ch)
			}
		}
	}
	active := commandOutput(ctx, "rustup", "show", "active-toolchain")
	if active == "" {
		active = commandOutput(ctx, "rustc", "--version")
	}
	matcher := func(installedVer, pin string) bool {
		return installedVer == pin || strings.HasPrefix(installedVer, pin+"-") || strings.Contains(installedVer, pin)
	}
	return buildToolchain("Rust", "rustup", "Toolchains managed by rustup", tcPath, active, installed, pins, matcher, func(ver string) string {
		return fmt.Sprintf("rustup toolchain uninstall %s", ver)
	})
}

func auditPyenv(ctx context.Context, home string, projects []Project) *Toolchain {
	pyenvRoot := envOr("PYENV_ROOT", filepath.Join(home, ".pyenv"))
	versionsDir := filepath.Join(pyenvRoot, "versions")
	installed := listSubdirs(versionsDir, nil)
	if len(installed) == 0 {
		return nil
	}
	pins := collectFilePins(projects, ".python-version")
	active := commandOutput(ctx, "python", "--version")
	if active == "" {
		active = commandOutput(ctx, "python3", "--version")
	}
	matcher := func(inst, pin string) bool {
		return inst == pin || strings.HasPrefix(inst, pin+".") || strings.Contains(pin, inst)
	}
	return buildToolchain("Python", "pyenv", "Python versions managed by pyenv", versionsDir, active, installed, pins, matcher, func(ver string) string {
		return fmt.Sprintf("pyenv uninstall -f %s", ver)
	})
}

func auditRbenv(ctx context.Context, home string, projects []Project) *Toolchain {
	rbenvRoot := envOr("RBENV_ROOT", filepath.Join(home, ".rbenv"))
	versionsDir := filepath.Join(rbenvRoot, "versions")
	installed := listSubdirs(versionsDir, nil)
	if len(installed) == 0 {
		return nil
	}
	pins := collectFilePins(projects, ".ruby-version")
	active := commandOutput(ctx, "ruby", "-v")
	matcher := func(inst, pin string) bool {
		cleanPin := strings.TrimPrefix(pin, "ruby-")
		return inst == cleanPin || strings.HasPrefix(inst, cleanPin+".") || strings.HasPrefix(inst, cleanPin+"-")
	}
	return buildToolchain("Ruby", "rbenv", "Ruby versions managed by rbenv", versionsDir, active, installed, pins, matcher, func(ver string) string {
		return fmt.Sprintf("rbenv uninstall -f %s", ver)
	})
}

func auditSDKMANJava(ctx context.Context, home string, projects []Project) *Toolchain {
	sdkDir := filepath.Join(envOr("SDKMAN_DIR", filepath.Join(home, ".sdkman")), "candidates", "java")
	installed := listSubdirs(sdkDir, func(name string) bool { return name != "current" })
	if len(installed) == 0 {
		return nil
	}
	var pins []string
	for _, p := range projects {
		if data, err := os.ReadFile(filepath.Join(p.Path, ".sdkmanrc")); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "java=") {
					pins = append(pins, strings.TrimSpace(strings.TrimPrefix(line, "java=")))
				}
			}
		}
	}
	active := commandOutput(ctx, "java", "-version")
	matcher := func(inst, pin string) bool { return inst == pin || strings.HasPrefix(inst, pin) }
	return buildToolchain("Java", "sdkman", "Java SDKs managed by SDKMAN", sdkDir, active, installed, pins, matcher, func(ver string) string {
		return fmt.Sprintf("sdk uninstall java %s", ver)
	})
}

func auditMulti(home string, projects []Project) *Toolchain {
	manager := "asdf"
	installsPath := filepath.Join(home, ".asdf", "installs")
	misePath := filepath.Join(home, ".local", "share", "mise", "installs")
	if _, err := os.Stat(misePath); err == nil {
		manager = "mise"
		installsPath = misePath
	}

	plugins := listSubdirs(installsPath, nil)
	if len(plugins) == 0 {
		return nil
	}

	inUse := make(map[string]bool)
	for _, p := range projects {
		if data, err := os.ReadFile(filepath.Join(p.Path, ".tool-versions")); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				fields := strings.Fields(line)
				if len(fields) >= 2 {
					inUse[fields[0]+":"+fields[1]] = true
				}
			}
		}
	}

	tc := &Toolchain{
		Name:        manager,
		Manager:     manager,
		Description: fmt.Sprintf("Runtimes managed by %s", manager),
		Path:        installsPath,
	}

	for _, plugin := range plugins {
		verDir := filepath.Join(installsPath, plugin)
		versions := listSubdirs(verDir, nil)
		for _, v := range versions {
			label := plugin + " " + v
			tc.Installed = append(tc.Installed, label)
			if inUse[plugin+":"+v] {
				tc.InUse = append(tc.InUse, label)
				continue
			}
			tc.Unused = append(tc.Unused, label)
			cmd := fmt.Sprintf("asdf uninstall %s %s", plugin, v)
			if manager == "mise" {
				cmd = fmt.Sprintf("mise uninstall %s@%s", plugin, v)
			}
			tc.UnusedVersions = append(tc.UnusedVersions, ToolchainVersion{
				Name:         label,
				Path:         filepath.Join(verDir, v),
				UninstallCmd: cmd,
			})
		}
	}
	if len(tc.Installed) == 0 || len(tc.Unused) == 0 {
		return nil
	}
	return tc
}

func buildToolchain(
	name, manager, desc, basePath, active string,
	installed, pins []string,
	matcher func(installed, pin string) bool,
	uninstallCmd func(ver string) string,
) *Toolchain {
	tc := &Toolchain{
		Name:          name,
		Manager:       manager,
		Description:   desc,
		Path:          basePath,
		ActiveVersion: strings.TrimSpace(active),
		Installed:     installed,
	}

	for _, inst := range installed {
		used := false
		for _, pin := range pins {
			if matcher(inst, pin) {
				used = true
				break
			}
		}
		if !used && active != "" && matcher(inst, normalizeActive(active)) {
			used = true
		}
		if !used && active != "" && strings.Contains(active, strings.TrimPrefix(inst, "v")) {
			used = true
		}
		if used {
			tc.InUse = append(tc.InUse, inst)
			continue
		}
		tc.Unused = append(tc.Unused, inst)
		tc.UnusedVersions = append(tc.UnusedVersions, ToolchainVersion{
			Name:         inst,
			Path:         filepath.Join(basePath, inst),
			UninstallCmd: uninstallCmd(inst),
		})
	}
	if len(tc.Unused) == 0 {
		return nil
	}
	return tc
}

func nodeVersionMatches(installed, pin string) bool {
	inst := strings.TrimPrefix(strings.TrimSpace(installed), "v")
	p := strings.TrimPrefix(strings.TrimSpace(pin), "v")
	if p == "" || strings.HasPrefix(p, "lts") {
		return false
	}
	if inst == p {
		return true
	}
	// Fuzzy major/minor match: "18" or "18.20" matches "18.20.4"
	return strings.HasPrefix(inst, p+".")
}

func parseRustToolchainChannel(content string) string {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "channel") {
			parts := strings.SplitN(trimmed, "=", 2)
			if len(parts) == 2 {
				val := strings.TrimSpace(parts[1])
				val = strings.Trim(val, `"'`)
				return val
			}
		}
	}
	return ""
}

func normalizeActive(active string) string {
	firstLine := strings.Split(strings.TrimSpace(active), "\n")[0]
	fields := strings.Fields(firstLine)
	if len(fields) == 0 {
		return firstLine
	}
	return fields[0]
}

func collectFilePins(projects []Project, filenames ...string) []string {
	var pins []string
	for _, p := range projects {
		for _, fn := range filenames {
			if data, err := os.ReadFile(filepath.Join(p.Path, fn)); err == nil {
				for _, line := range strings.Split(string(data), "\n") {
					line = strings.TrimSpace(line)
					if line != "" && !strings.HasPrefix(line, "#") {
						pins = append(pins, line)
						break
					}
				}
			}
		}
	}
	return pins
}

func listSubdirs(dir string, keep func(name string) bool) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if keep != nil && !keep(e.Name()) {
			continue
		}
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out
}

func commandOutput(parent context.Context, name string, args ...string) string {
	if !cmdExists(name) {
		return ""
	}
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
