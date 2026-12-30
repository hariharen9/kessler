package tui

import (
	"context"
	"fmt"
	"math/rand"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/hariharen9/kessler/engine"
	"github.com/hariharen9/kessler/internal/platform"
)

type state int

const (
	stateScanning state = iota
	stateResults
	stateConfirmNuke
	stateConfirmActive
	stateConfirmGlobal
	stateCleaning
	stateConfirmFallback
	stateQuitting
)

// SortMode controls project ordering in Projects & Launchpad tabs.
type SortMode int

const (
	SortSize SortMode = iota
	SortName
	SortAge
	SortType
)

func (s SortMode) Label() string {
	switch s {
	case SortName:
		return "Name"
	case SortAge:
		return "Age"
	case SortType:
		return "Ecosystem"
	default:
		return "Size"
	}
}

type tabIndex int

const (
	tabProjects tabIndex = iota
	tabGlobal
	tabDoctor
	tabHistory
	tabLaunchpad
	tabCount = 5
)

// Options configures the TUI model from cmd/root.go or tests.
type Options struct {
	ScanPaths            []string
	IncludeDeep          bool
	ShowIgnored          bool
	IncludeGlobalTargets bool
	StaleDays            int
	Editor               string
	Theme                string
	RulesData            []byte
	CommunityRulesData   []byte
	UserRulesData        []byte
	Exclusions           []string
	ParentCtx            context.Context
}

// UIModel is the top-level Bubble Tea model for Kessler's dashboard.
type UIModel struct {
	ctx        context.Context
	cancelScan context.CancelFunc

	theme   Theme
	spinner spinner.Model
	search  textinput.Model

	state     state
	activeTab tabIndex
	width     int
	height    int

	// Config
	scanPaths            []string
	includeDeep          bool
	showIgnored          bool
	includeGlobalTargets bool
	categoryFilter       engine.Category // "" means all
	staleDays            int
	editor               string
	rulesData            []byte
	communityRulesData   []byte
	userRulesData        []byte
	exclusions           []string
	dangerZone           []string

	// Projects & selection
	projects            []engine.Project
	cursor              int
	selected            map[string]bool // projectPath -> selected
	deselectedArtifacts map[string]bool // artifactPath -> explicitly unchecked inside Inspector
	sortMode            SortMode

	// Modals
	showPreviewModal bool
	previewCursor    int
	showHelpModal    bool

	// Telemetry (cached off View())
	diskInfo       platform.DiskInfo
	hasDiskInfo    bool
	history        engine.ScanHistory
	lastFreedSpace int64
	lastScanDur    time.Duration
	scanErr        error
	unverified     []string // repositories git could not check

	// Live scan telemetry
	scanDirsChecked   int
	scanProjectsFound int
	scanCurrentDir    string
	scanLatestProject string
	scanTotalSize     int64
	scanElapsed       time.Duration
	scanQuoteIndex    int

	// Cleaning state
	wasNukeRequest   bool
	permanent        bool
	totalToClean     int
	cleanedCount     int
	freedSpace       int64
	currentCleaning  string
	cleaningQueue    []engine.CleanItem
	failedTrashItems []engine.CleanItem
	cleanSnap        *engine.ProcessSnapshot
	activeProjects   map[string][]engine.ActiveProcess
	blockedCount     int

	// Global Caches (Tab 2)
	globalCaches       []engine.GlobalCache
	globalSelected     map[int]bool
	globalCursor       int
	globalScanning     bool
	globalCleaning     bool
	globalProcessed    int
	globalTotal        int
	globalCurrentCache string
	globalTotalSize    int64

	// Environmental Doctor (Tab 3)
	toolchains     []engine.Toolchain
	doctorScanning bool
	doctorCursor   int

	// History (Tab 4)
	historyScroll int

	// Toast notification
	toast    string
	toastErr bool
	toastSeq int
}

// --- Messages ---

type scanProgressMsg struct {
	engine.ScanProgress
	ch chan tea.Msg
}

type scanCompleteMsg struct {
	projects   []engine.Project
	unverified []string
	dangerZone []string
	elapsed    time.Duration
	err        error
}

type diskInfoMsg struct {
	info platform.DiskInfo
	err  error
}

type globalProgressMsg struct {
	engine.GlobalScanProgress
	ch chan tea.Msg
}

type globalCompleteMsg struct {
	caches []engine.GlobalCache
}

type globalCleanDoneMsg struct {
	freed    int64
	cleaned  int
	failed   int
	firstErr string
}

type doctorCompleteMsg struct {
	toolchains []engine.Toolchain
}

type cleanStepMsg struct {
	item       engine.CleanItem
	result     engine.ItemResult
	isFallback bool
}

type cleanFinishedMsg struct {
	freed       int64
	failed      []engine.CleanItem
	blocked     int
	wasFallback bool
}

type actionToastMsg struct {
	text string
	err  bool
}

type toastClearMsg struct {
	seq int
}

var spaceQuotes = []string{
	"Space debris travels at 17,500 mph. Your node_modules aren't far behind.",
	"Houston, we have a storage problem.",
	"One small sweep for dev, one giant save for disk space.",
	"In space, no one can hear your SSD scream.",
	"The universe is expanding. So is your target/ folder.",
	"Ground control to Major Dev... let's clear the orbit.",
	"Ad astra per aspera — through caches to the stars.",
	"Keep your source tracked and your caches disposable.",
}

// InitialModel creates a ready-to-run TUI model.
func InitialModel(opts Options) UIModel {
	parent := opts.ParentCtx
	if parent == nil {
		parent = context.Background()
	}
	staleDays := opts.StaleDays
	if staleDays <= 0 {
		staleDays = 30
	}
	theme := ThemeByName(opts.Theme)

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(theme.Primary)

	ti := textinput.New()
	ti.Placeholder = "Filter projects... (/ to search, esc to clear)"
	ti.CharLimit = 128
	ti.Width = 42

	paths := opts.ScanPaths
	if len(paths) == 0 {
		paths = []string{"."}
	}

	return UIModel{
		ctx:                  parent,
		theme:                theme,
		spinner:              sp,
		search:               ti,
		state:                stateScanning,
		activeTab:            tabProjects,
		scanPaths:            paths,
		includeDeep:          opts.IncludeDeep,
		showIgnored:          opts.ShowIgnored,
		includeGlobalTargets: opts.IncludeGlobalTargets,
		staleDays:            staleDays,
		editor:               opts.Editor,
		rulesData:            opts.RulesData,
		communityRulesData:   opts.CommunityRulesData,
		userRulesData:        opts.UserRulesData,
		exclusions:           opts.Exclusions,
		selected:             make(map[string]bool),
		deselectedArtifacts:  make(map[string]bool),
		globalSelected:       make(map[int]bool),
		activeProjects:       make(map[string][]engine.ActiveProcess),
		history:              engine.LoadHistory(),
		scanQuoteIndex:       rand.Intn(len(spaceQuotes)),
	}
}

func (m UIModel) Init() tea.Cmd {
	return tea.Batch(
		m.spinner.Tick,
		m.startScanCmd(),
		m.loadDiskInfoCmd(),
	)
}

func (m *UIModel) startScanCmd() tea.Cmd {
	if m.cancelScan != nil {
		m.cancelScan()
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancelScan = cancel

	ch := make(chan tea.Msg, 64)
	scanPaths := append([]string(nil), m.scanPaths...)
	rulesData := m.rulesData
	communityData := m.communityRulesData
	userData := m.userRulesData
	exclusions := append([]string(nil), m.exclusions...)
	includeGlobals := m.includeGlobalTargets

	go func() {
		defer close(ch)
		start := time.Now()
		scanner, err := engine.NewScannerMerged(rulesData, communityData, userData, exclusions)
		if err != nil {
			ch <- scanCompleteMsg{err: err}
			return
		}
		projects, err := scanner.Scan(ctx, scanPaths, engine.ScanOptions{
			IncludeGlobalTargets: includeGlobals,
		}, func(p engine.ScanProgress) {
			// Non-blocking send so a slow terminal never throttles the scanner.
			select {
			case ch <- scanProgressMsg{ScanProgress: p, ch: ch}:
			default:
			}
		})
		ch <- scanCompleteMsg{
			projects:   projects,
			unverified: scanner.UnverifiedRepos(),
			dangerZone: scanner.Config.DangerZone,
			elapsed:    time.Since(start),
			err:        err,
		}
	}()

	return waitForMsg(ch)
}

func (m UIModel) loadDiskInfoCmd() tea.Cmd {
	target := "."
	if len(m.scanPaths) > 0 {
		target = m.scanPaths[0]
	}
	return func() tea.Msg {
		info, err := platform.DiskUsage(target)
		return diskInfoMsg{info: info, err: err}
	}
}

func (m UIModel) scanGlobalCachesCmd() tea.Cmd {
	ch := make(chan tea.Msg, 32)
	ctx := m.ctx
	go func() {
		defer close(ch)
		caches := engine.ScanGlobalCaches(ctx, func(p engine.GlobalScanProgress) {
			select {
			case ch <- globalProgressMsg{GlobalScanProgress: p, ch: ch}:
			default:
			}
		})
		ch <- globalCompleteMsg{caches: caches}
	}()
	return waitForMsg(ch)
}

func (m UIModel) scanDoctorCmd(projects []engine.Project) tea.Cmd {
	ctx := m.ctx
	copied := append([]engine.Project(nil), projects...)
	return func() tea.Msg {
		tcs := engine.GetUnusedToolchains(ctx, copied)
		return doctorCompleteMsg{toolchains: tcs}
	}
}

func (m UIModel) cleanGlobalCachesCmd(caches []engine.GlobalCache) tea.Cmd {
	ctx := m.ctx
	return func() tea.Msg {
		var freed int64
		cleaned, failed := 0, 0
		firstErr := ""
		for _, c := range caches {
			if err := engine.CleanGlobalCache(ctx, c); err != nil {
				failed++
				if firstErr == "" {
					firstErr = fmt.Sprintf("%s: %v", c.Name, err)
				}
				continue
			}
			cleaned++
			freed += c.Size
			engine.SaveCleanEntry(c.Name, c.Size)
		}
		return globalCleanDoneMsg{freed: freed, cleaned: cleaned, failed: failed, firstErr: firstErr}
	}
}

func waitForMsg(ch <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

func (m *UIModel) showToast(text string, isErr bool) tea.Cmd {
	m.toast = text
	m.toastErr = isErr
	m.toastSeq++
	seq := m.toastSeq
	return tea.Tick(4*time.Second, func(time.Time) tea.Msg {
		return toastClearMsg{seq: seq}
	})
}

func (m UIModel) isArtifactSelected(projectPath string, a engine.Artifact) bool {
	if !m.selected[projectPath] {
		return false
	}
	return !m.deselectedArtifacts[a.Path]
}

func (m UIModel) visibleArtifactsForProject(p engine.Project) []engine.Artifact {
	var out []engine.Artifact
	for _, a := range p.Artifacts {
		if a.Tier == engine.TierIgnored && !m.showIgnored {
			continue
		}
		if a.Tier == engine.TierDeep && !m.includeDeep {
			continue
		}
		if a.Tier == engine.TierDanger {
			continue
		}
		if m.categoryFilter != "" && a.Category != m.categoryFilter {
			continue
		}
		out = append(out, a)
	}
	return out
}

func (m UIModel) getFilteredProjects() []engine.Project {
	query := strings.ToLower(strings.TrimSpace(m.search.Value()))
	var out []engine.Project

	for _, p := range m.projects {
		arts := m.visibleArtifactsForProject(p)
		if len(arts) == 0 {
			continue
		}
		var size int64
		for _, a := range arts {
			size += a.Size
		}
		if query != "" {
			name := strings.ToLower(projectDisplayName(p))
			typ := strings.ToLower(strings.Join(p.Types, " "))
			pathL := strings.ToLower(p.Path)
			if !strings.Contains(name, query) && !strings.Contains(typ, query) && !strings.Contains(pathL, query) {
				continue
			}
		}
		cp := p
		cp.Artifacts = arts
		cp.TotalSize = size
		out = append(out, cp)
	}

	switch m.sortMode {
	case SortName:
		sort.Slice(out, func(i, j int) bool {
			return strings.ToLower(projectDisplayName(out[i])) < strings.ToLower(projectDisplayName(out[j]))
		})
	case SortAge:
		sort.Slice(out, func(i, j int) bool {
			return out[i].LastModTime.Before(out[j].LastModTime)
		})
	case SortType:
		sort.Slice(out, func(i, j int) bool {
			if out[i].Type != out[j].Type {
				return out[i].Type < out[j].Type
			}
			return out[i].TotalSize > out[j].TotalSize
		})
	default:
		sort.Slice(out, func(i, j int) bool {
			return out[i].TotalSize > out[j].TotalSize
		})
	}
	return out
}

func (m UIModel) selectedItems() ([]engine.CleanItem, int64) {
	var items []engine.CleanItem
	var total int64
	for _, p := range m.projects {
		if !m.selected[p.Path] {
			continue
		}
		for _, a := range m.visibleArtifactsForProject(p) {
			if m.deselectedArtifacts[a.Path] {
				continue
			}
			items = append(items, engine.CleanItem{
				ProjectRoot: p.Path,
				Artifact:    a,
			})
			total += a.Size
		}
	}
	return items, total
}

func (m *UIModel) checkActiveForSelection() bool {
	m.activeProjects = make(map[string][]engine.ActiveProcess)
	snap := engine.SnapshotActiveProcesses()
	m.cleanSnap = snap

	found := false
	for path, sel := range m.selected {
		if !sel {
			continue
		}
		if procs := snap.InPath(path); len(procs) > 0 {
			m.activeProjects[path] = procs
			found = true
		}
	}
	return found
}

func (m *UIModel) startCleaning(permanent bool) tea.Cmd {
	items, _ := m.selectedItems()
	if len(items) == 0 {
		m.state = stateResults
		return m.showToast("No artifacts selected", true)
	}
	m.permanent = permanent
	m.cleaningQueue = items
	m.totalToClean = len(items)
	m.cleanedCount = 0
	m.freedSpace = 0
	m.blockedCount = 0
	m.failedTrashItems = nil
	m.state = stateCleaning
	return m.cleanNextCmd(false)
}

func (m *UIModel) startFallbackCleaning() tea.Cmd {
	m.permanent = true
	m.cleaningQueue = append([]engine.CleanItem(nil), m.failedTrashItems...)
	m.failedTrashItems = nil
	m.totalToClean = len(m.cleaningQueue)
	m.cleanedCount = 0
	m.state = stateCleaning
	return m.cleanNextCmd(true)
}

func (m *UIModel) cleanNextCmd(isFallback bool) tea.Cmd {
	if len(m.cleaningQueue) == 0 {
		freed := m.freedSpace
		failed := append([]engine.CleanItem(nil), m.failedTrashItems...)
		blocked := m.blockedCount
		return func() tea.Msg {
			return cleanFinishedMsg{
				freed:       freed,
				failed:      failed,
				blocked:     blocked,
				wasFallback: isFallback,
			}
		}
	}
	item := m.cleaningQueue[0]
	m.cleaningQueue = m.cleaningQueue[1:]
	m.currentCleaning = item.Artifact.Path

	mode := engine.CleanModeTrash
	if m.permanent {
		mode = engine.CleanModePermanent
	}
	dangerZone := m.dangerZone
	snap := m.cleanSnap
	ctx := m.ctx

	return func() tea.Msg {
		res := engine.Clean(ctx, engine.CleanRequest{
			Items:           []engine.CleanItem{item},
			Mode:            mode,
			AllowActive:     true, // Active-process prompt was already handled before entering stateCleaning.
			DangerZone:      dangerZone,
			ProcessSnapshot: snap,
		})
		itemRes := engine.ItemResult{Item: item, Status: engine.StatusFailed, Reason: "no result"}
		if len(res.Items) > 0 {
			itemRes = res.Items[0]
		}
		return cleanStepMsg{item: item, result: itemRes, isFallback: isFallback}
	}
}

func (m UIModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case toastClearMsg:
		if msg.seq == m.toastSeq {
			m.toast = ""
			m.toastErr = false
		}
		return m, nil

	case actionToastMsg:
		return m, m.showToast(msg.text, msg.err)

	case diskInfoMsg:
		if msg.err == nil {
			m.diskInfo = msg.info
			m.hasDiskInfo = true
		}
		return m, nil

	case scanProgressMsg:
		m.scanDirsChecked = msg.DirsChecked
		m.scanProjectsFound = msg.ProjectsFound
		m.scanCurrentDir = msg.CurrentDir
		m.scanTotalSize = msg.TotalSize
		m.scanElapsed = msg.Elapsed
		if msg.LatestProject != "" {
			m.scanLatestProject = msg.LatestProject
		}
		return m, waitForMsg(msg.ch)

	case scanCompleteMsg:
		if msg.err != nil {
			m.scanErr = msg.err
			m.state = stateResults
			return m, m.showToast("Scan error: "+msg.err.Error(), true)
		}
		m.scanErr = nil
		m.projects = msg.projects
		m.unverified = msg.unverified
		m.dangerZone = msg.dangerZone
		m.lastScanDur = msg.elapsed
		m.state = stateResults
		m.cursor = 0

		var totalSize int64
		for _, p := range msg.projects {
			totalSize += p.TotalSize
		}
		engine.SaveEntry(engine.ScanHistoryEntry{
			Timestamp:    time.Now(),
			Action:       engine.ActionScan,
			ScanPath:     strings.Join(m.scanPaths, ", "),
			ProjectCount: len(msg.projects),
			TotalSize:    totalSize,
			DurationMs:   msg.elapsed.Milliseconds(),
		})
		m.history = engine.LoadHistory()
		m.doctorScanning = true
		return m, tea.Batch(m.scanDoctorCmd(msg.projects), m.loadDiskInfoCmd(), m.spinner.Tick)

	case doctorCompleteMsg:
		m.toolchains = msg.toolchains
		m.doctorScanning = false
		return m, nil

	case globalProgressMsg:
		m.globalProcessed = msg.CachesProcessed
		m.globalTotal = msg.TotalCaches
		m.globalCurrentCache = msg.CurrentCache
		m.globalTotalSize = msg.TotalSize
		return m, waitForMsg(msg.ch)

	case globalCompleteMsg:
		m.globalCaches = msg.caches
		m.globalScanning = false
		if m.globalCursor >= len(m.globalCaches) {
			m.globalCursor = maxInt(0, len(m.globalCaches)-1)
		}
		return m, nil

	case globalCleanDoneMsg:
		m.globalCleaning = false
		m.globalSelected = make(map[int]bool)
		m.history = engine.LoadHistory()
		m.globalScanning = true
		var toastCmd tea.Cmd
		if msg.failed > 0 {
			toastCmd = m.showToast(fmt.Sprintf("Cleaned %d (%s), %d failed: %s", msg.cleaned, engine.FormatBytes(msg.freed), msg.failed, msg.firstErr), true)
		} else {
			toastCmd = m.showToast(fmt.Sprintf("Cleared ~%s across %d global cache(s)", engine.FormatBytes(msg.freed), msg.cleaned), false)
		}
		return m, tea.Batch(toastCmd, m.scanGlobalCachesCmd(), m.loadDiskInfoCmd(), m.spinner.Tick)

	case cleanStepMsg:
		m.cleanedCount++
		switch msg.result.Status {
		case engine.StatusCleaned:
			m.freedSpace += msg.item.Artifact.Size
		case engine.StatusBlocked:
			m.blockedCount++
		case engine.StatusFailed:
			if !msg.isFallback {
				m.failedTrashItems = append(m.failedTrashItems, msg.item)
			}
		}
		return m, m.cleanNextCmd(msg.isFallback)

	case cleanFinishedMsg:
		m.lastFreedSpace = msg.freed
		if len(msg.failed) > 0 && !msg.wasFallback && !m.permanent {
			m.failedTrashItems = msg.failed
			m.state = stateConfirmFallback
			return m, nil
		}

		action := engine.ActionClean
		engine.SaveEntry(engine.ScanHistoryEntry{
			Timestamp:    time.Now(),
			Action:       action,
			ScanPath:     strings.Join(m.scanPaths, ", "),
			ProjectCount: len(m.selected),
			FreedSpace:   msg.freed,
		})
		m.history = engine.LoadHistory()
		m.selected = make(map[string]bool)
		m.deselectedArtifacts = make(map[string]bool)
		m.cursor = 0
		m.state = stateScanning
		m.scanDirsChecked = 0
		m.scanProjectsFound = 0
		m.scanTotalSize = 0
		toast := m.showToast(fmt.Sprintf("Swept %s (%d blocked)", engine.FormatBytes(msg.freed), msg.blocked), msg.blocked > 0 && msg.freed == 0)
		return m, tea.Batch(toast, m.startScanCmd(), m.loadDiskInfoCmd(), m.spinner.Tick)

	case spinner.TickMsg:
		if m.state == stateScanning || m.state == stateCleaning || m.globalScanning || m.globalCleaning || m.doctorScanning {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m UIModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Search box focus mode
	if m.state == stateResults && m.search.Focused() {
		switch msg.String() {
		case "ctrl+c":
			m.cleanupAndQuit()
			return m, tea.Quit
		case "enter":
			m.search.Blur()
			return m, nil
		case "esc":
			m.search.SetValue("")
			m.search.Blur()
			m.cursor = 0
			return m, nil
		default:
			var cmd tea.Cmd
			m.search, cmd = m.search.Update(msg)
			m.cursor = 0
			return m, cmd
		}
	}

	// Confirm modals
	switch m.state {
	case stateConfirmActive:
		switch strings.ToLower(msg.String()) {
		case "y":
			if m.wasNukeRequest {
				m.state = stateConfirmNuke
				return m, nil
			}
			cmd := m.startCleaning(false)
			return m, tea.Batch(cmd, m.spinner.Tick)
		case "n", "esc", "q":
			m.state = stateResults
		}
		return m, nil

	case stateConfirmNuke:
		switch strings.ToLower(msg.String()) {
		case "y":
			cmd := m.startCleaning(true)
			return m, tea.Batch(cmd, m.spinner.Tick)
		case "n", "esc", "q":
			m.state = stateResults
		}
		return m, nil

	case stateConfirmGlobal:
		switch strings.ToLower(msg.String()) {
		case "y":
			var chosen []engine.GlobalCache
			for idx, sel := range m.globalSelected {
				if sel && idx < len(m.globalCaches) {
					chosen = append(chosen, m.globalCaches[idx])
				}
			}
			m.state = stateResults
			if len(chosen) == 0 {
				return m, nil
			}
			m.globalCleaning = true
			return m, tea.Batch(m.cleanGlobalCachesCmd(chosen), m.spinner.Tick)
		case "n", "esc", "q":
			m.state = stateResults
		}
		return m, nil

	case stateConfirmFallback:
		switch strings.ToLower(msg.String()) {
		case "y":
			cmd := m.startFallbackCleaning()
			return m, tea.Batch(cmd, m.spinner.Tick)
		case "n", "esc", "q":
			m.selected = make(map[string]bool)
			m.deselectedArtifacts = make(map[string]bool)
			m.state = stateScanning
			return m, tea.Batch(m.startScanCmd(), m.spinner.Tick)
		case "ctrl+c":
			m.cleanupAndQuit()
			return m, tea.Quit
		}
		return m, nil
	}

	// Help modal overlay
	if m.showHelpModal {
		switch msg.String() {
		case "?", "esc", "q", "enter":
			m.showHelpModal = false
		case "ctrl+c":
			m.cleanupAndQuit()
			return m, tea.Quit
		}
		return m, nil
	}

	// Quick-look preview modal overlay
	if m.showPreviewModal && m.state == stateResults {
		filtered := m.getFilteredProjects()
		if len(filtered) == 0 || m.cursor >= len(filtered) {
			m.showPreviewModal = false
			return m, nil
		}
		proj := filtered[m.cursor]
		switch {
		case key.Matches(msg, keys.Quit):
			if msg.String() == "ctrl+c" {
				m.cleanupAndQuit()
				return m, tea.Quit
			}
			m.showPreviewModal = false
		case msg.String() == "esc" || key.Matches(msg, keys.Preview):
			m.showPreviewModal = false
		case key.Matches(msg, keys.Up):
			if m.previewCursor > 0 {
				m.previewCursor--
			}
		case key.Matches(msg, keys.Down):
			if m.previewCursor < len(proj.Artifacts)-1 {
				m.previewCursor++
			}
		case key.Matches(msg, keys.Select):
			if m.previewCursor < len(proj.Artifacts) {
				art := proj.Artifacts[m.previewCursor]
				if !m.selected[proj.Path] {
					// Selecting one artifact selects the project with ONLY that artifact checked.
					m.selected[proj.Path] = true
					for _, other := range proj.Artifacts {
						if other.Path != art.Path {
							m.deselectedArtifacts[other.Path] = true
						}
					}
					delete(m.deselectedArtifacts, art.Path)
				} else if m.deselectedArtifacts[art.Path] {
					delete(m.deselectedArtifacts, art.Path)
				} else {
					m.deselectedArtifacts[art.Path] = true
					// If every visible artifact is now unchecked, deselect the project cleanly.
					anyLeft := false
					for _, other := range proj.Artifacts {
						if !m.deselectedArtifacts[other.Path] {
							anyLeft = true
							break
						}
					}
					if !anyLeft {
						delete(m.selected, proj.Path)
					}
				}
			}
		}
		return m, nil
	}

	// Global keys
	if key.Matches(msg, keys.Quit) {
		m.cleanupAndQuit()
		return m, tea.Quit
	}
	if m.state != stateResults {
		return m, nil
	}

	switch {
	case key.Matches(msg, keys.Help):
		m.showHelpModal = true
		return m, nil
	case key.Matches(msg, keys.CycleTheme):
		next := NextThemeName(m.theme.Name)
		m.theme = ThemeByName(next)
		m.spinner.Style = lipgloss.NewStyle().Foreground(m.theme.Primary)
		return m, m.showToast("Theme: "+next, false)
	case key.Matches(msg, keys.TabNext):
		return m.switchTab((m.activeTab + 1) % tabCount)
	case key.Matches(msg, keys.TabPrev):
		return m.switchTab((m.activeTab + tabCount - 1) % tabCount)
	case msg.String() == "1":
		return m.switchTab(tabProjects)
	case msg.String() == "2":
		return m.switchTab(tabGlobal)
	case msg.String() == "3":
		return m.switchTab(tabDoctor)
	case msg.String() == "4":
		return m.switchTab(tabHistory)
	case msg.String() == "5":
		return m.switchTab(tabLaunchpad)
	case key.Matches(msg, keys.Rescan):
		if m.activeTab == tabGlobal {
			m.globalScanning = true
			return m, tea.Batch(m.scanGlobalCachesCmd(), m.spinner.Tick)
		}
		m.state = stateScanning
		m.scanDirsChecked = 0
		m.scanProjectsFound = 0
		m.scanTotalSize = 0
		return m, tea.Batch(m.startScanCmd(), m.loadDiskInfoCmd(), m.spinner.Tick)
	}

	// Tab-specific navigation & actions
	switch m.activeTab {
	case tabProjects:
		return m.handleProjectsKey(msg)
	case tabGlobal:
		return m.handleGlobalKey(msg)
	case tabDoctor:
		return m.handleDoctorKey(msg)
	case tabHistory:
		return m.handleHistoryKey(msg)
	case tabLaunchpad:
		return m.handleLaunchpadKey(msg)
	}
	return m, nil
}

func (m UIModel) switchTab(target tabIndex) (tea.Model, tea.Cmd) {
	m.activeTab = target
	if target == tabGlobal && m.globalCaches == nil && !m.globalScanning {
		m.globalScanning = true
		return m, tea.Batch(m.scanGlobalCachesCmd(), m.spinner.Tick)
	}
	if target == tabHistory {
		m.history = engine.LoadHistory()
	}
	return m, nil
}

func (m UIModel) handleProjectsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	filtered := m.getFilteredProjects()
	page := maxInt(5, m.effectiveHeight()-14)

	switch {
	case key.Matches(msg, keys.Up):
		if m.cursor > 0 {
			m.cursor--
		}
	case key.Matches(msg, keys.Down):
		if m.cursor < len(filtered)-1 {
			m.cursor++
		}
	case key.Matches(msg, keys.PageUp):
		m.cursor = maxInt(0, m.cursor-page)
	case key.Matches(msg, keys.PageDown):
		if len(filtered) > 0 {
			m.cursor = minInt(len(filtered)-1, m.cursor+page)
		}
	case key.Matches(msg, keys.Search):
		m.search.Focus()
		return m, textinput.Blink
	case key.Matches(msg, keys.Sort):
		m.sortMode = (m.sortMode + 1) % 4
		m.cursor = 0
		return m, m.showToast("Sort: "+m.sortMode.Label(), false)
	case key.Matches(msg, keys.ToggleTier):
		m.includeDeep = !m.includeDeep
		m.cursor = 0
	case key.Matches(msg, keys.ToggleIgnore):
		m.showIgnored = !m.showIgnored
		m.cursor = 0
	case key.Matches(msg, keys.CycleCat):
		order := []engine.Category{"", engine.CategoryCache, engine.CategoryDeps, engine.CategoryBuild, engine.CategoryTemp}
		next := engine.Category("")
		for i, c := range order {
			if c == m.categoryFilter {
				next = order[(i+1)%len(order)]
				break
			}
		}
		m.categoryFilter = next
		m.cursor = 0
		return m, m.showToast("Category: "+categoryLabel(next), false)
	case key.Matches(msg, keys.Preview):
		if len(filtered) > 0 && m.cursor < len(filtered) {
			m.showPreviewModal = true
			m.previewCursor = 0
		}
	case key.Matches(msg, keys.Select):
		if len(filtered) > 0 && m.cursor < len(filtered) {
			p := filtered[m.cursor]
			if m.selected[p.Path] {
				delete(m.selected, p.Path)
			} else {
				m.selected[p.Path] = true
				for _, a := range p.Artifacts {
					delete(m.deselectedArtifacts, a.Path)
				}
			}
		}
	case key.Matches(msg, keys.SelectAll):
		allSel := len(filtered) > 0
		for _, p := range filtered {
			if !m.selected[p.Path] {
				allSel = false
				break
			}
		}
		for _, p := range filtered {
			if allSel {
				delete(m.selected, p.Path)
			} else {
				m.selected[p.Path] = true
				for _, a := range p.Artifacts {
					delete(m.deselectedArtifacts, a.Path)
				}
			}
		}
	case key.Matches(msg, keys.SelectEco):
		if len(filtered) > 0 && m.cursor < len(filtered) {
			target := filtered[m.cursor].Type
			count := 0
			for _, p := range filtered {
				if p.Type == target {
					m.selected[p.Path] = true
					for _, a := range p.Artifacts {
						delete(m.deselectedArtifacts, a.Path)
					}
					count++
				}
			}
			return m, m.showToast(fmt.Sprintf("Selected %d %s project(s)", count, target), false)
		}
	case key.Matches(msg, keys.SelectStale):
		thresh := time.Duration(m.staleDays) * 24 * time.Hour
		count := 0
		for _, p := range filtered {
			if !p.LastModTime.IsZero() && time.Since(p.LastModTime) > thresh {
				m.selected[p.Path] = true
				for _, a := range p.Artifacts {
					delete(m.deselectedArtifacts, a.Path)
				}
				count++
			}
		}
		return m, m.showToast(fmt.Sprintf("Selected %d stale project(s) (>%dd)", count, m.staleDays), false)
	case key.Matches(msg, keys.Trash):
		items, _ := m.selectedItems()
		if len(items) == 0 {
			return m, m.showToast("Select at least one project with Space", true)
		}
		m.wasNukeRequest = false
		if m.checkActiveForSelection() {
			m.state = stateConfirmActive
			return m, nil
		}
		cmd := m.startCleaning(false)
		return m, tea.Batch(cmd, m.spinner.Tick)
	case key.Matches(msg, keys.Nuke):
		items, _ := m.selectedItems()
		if len(items) == 0 {
			return m, m.showToast("Select at least one project with Space", true)
		}
		m.wasNukeRequest = true
		if m.checkActiveForSelection() {
			m.state = stateConfirmActive
			return m, nil
		}
		m.state = stateConfirmNuke
	}
	return m, nil
}

func (m UIModel) handleGlobalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, keys.Up):
		if m.globalCursor > 0 {
			m.globalCursor--
		}
	case key.Matches(msg, keys.Down):
		if m.globalCursor < len(m.globalCaches)-1 {
			m.globalCursor++
		}
	case key.Matches(msg, keys.Select):
		if m.globalCursor < len(m.globalCaches) {
			if m.globalSelected[m.globalCursor] {
				delete(m.globalSelected, m.globalCursor)
			} else {
				m.globalSelected[m.globalCursor] = true
			}
		}
	case key.Matches(msg, keys.Trash):
		if len(m.globalSelected) > 0 {
			m.state = stateConfirmGlobal
		}
	}
	return m, nil
}

func (m UIModel) handleDoctorKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	total := 0
	for _, tc := range m.toolchains {
		total += len(tc.UnusedVersions)
	}
	switch {
	case key.Matches(msg, keys.Up):
		if m.doctorCursor > 0 {
			m.doctorCursor--
		}
	case key.Matches(msg, keys.Down):
		if m.doctorCursor < total-1 {
			m.doctorCursor++
		}
	}
	return m, nil
}

func (m UIModel) handleHistoryKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	maxScroll := maxInt(0, len(m.history.Entries)-8)
	switch {
	case key.Matches(msg, keys.Up):
		if m.historyScroll > 0 {
			m.historyScroll--
		}
	case key.Matches(msg, keys.Down):
		if m.historyScroll < maxScroll {
			m.historyScroll++
		}
	}
	return m, nil
}

func (m UIModel) handleLaunchpadKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	filtered := m.getFilteredProjects()
	switch {
	case key.Matches(msg, keys.Up):
		if m.cursor > 0 {
			m.cursor--
		}
	case key.Matches(msg, keys.Down):
		if m.cursor < len(filtered)-1 {
			m.cursor++
		}
	case key.Matches(msg, keys.Search):
		m.search.Focus()
		return m, textinput.Blink
	case key.Matches(msg, keys.OpenEditor):
		if len(filtered) > 0 && m.cursor < len(filtered) {
			path := filtered[m.cursor].Path
			pref := m.editor
			return m, func() tea.Msg {
				ed, err := platform.OpenInEditor(path, pref)
				if err != nil {
					return actionToastMsg{text: err.Error(), err: true}
				}
				return actionToastMsg{text: fmt.Sprintf("Opened %s in %s", filepath.Base(path), ed)}
			}
		}
	case key.Matches(msg, keys.OpenTerminal):
		if len(filtered) > 0 && m.cursor < len(filtered) {
			path := filtered[m.cursor].Path
			return m, func() tea.Msg {
				if err := platform.OpenInTerminal(path); err != nil {
					return actionToastMsg{text: err.Error(), err: true}
				}
				return actionToastMsg{text: "Opened terminal at " + filepath.Base(path)}
			}
		}
	case key.Matches(msg, keys.OpenFiles):
		if len(filtered) > 0 && m.cursor < len(filtered) {
			path := filtered[m.cursor].Path
			return m, func() tea.Msg {
				if err := platform.OpenInFileManager(path); err != nil {
					return actionToastMsg{text: err.Error(), err: true}
				}
				return actionToastMsg{text: "Revealed " + filepath.Base(path)}
			}
		}
	case key.Matches(msg, keys.Trash):
		// In Launchpad, Enter inspects that project back on Tab 1.
		m.activeTab = tabProjects
		m.showPreviewModal = true
		m.previewCursor = 0
	}
	return m, nil
}

func (m *UIModel) cleanupAndQuit() {
	if m.cancelScan != nil {
		m.cancelScan()
	}
	m.state = stateQuitting
}

// View renders the active screen or modal cleanly.
func (m UIModel) View() string {
	switch m.state {
	case stateScanning:
		return m.viewScanning()
	case stateCleaning:
		return m.viewCleaning()
	case stateConfirmNuke:
		return m.viewConfirmNuke()
	case stateConfirmActive:
		return m.viewConfirmActive()
	case stateConfirmGlobal:
		return m.viewConfirmGlobal()
	case stateConfirmFallback:
		return m.viewConfirmFallback()
	case stateQuitting:
		return "\n  Orbit clear. Catch you on the next sweep! 🛰️\n\n"
	}

	if m.showHelpModal {
		return m.viewHelpModal()
	}
	if m.showPreviewModal && m.activeTab == tabProjects {
		return m.viewPreviewModal()
	}

	header := m.renderHeader()
	var body string
	var hints string

	switch m.activeTab {
	case tabProjects:
		body = m.viewProjectsTab()
		hints = "↑/↓ nav • space select • a all • e eco • S stale • t safe/deep • c cat • i ignored • s sort • / search • p inspect • enter trash • X nuke • r rescan • T theme • ? help • q quit"
	case tabGlobal:
		body = m.viewGlobalTab()
		hints = "↑/↓ nav • space select • enter clean selected • r rescan • tab switch • T theme • ? help • q quit"
	case tabDoctor:
		body = m.viewDoctorTab()
		hints = "↑/↓ nav • r rescan • 1-5/tab switch • T theme • ? help • q quit"
	case tabHistory:
		body = m.viewHistoryTab()
		hints = "↑/↓ scroll • 1-5/tab switch • T theme • ? help • q quit"
	case tabLaunchpad:
		body = m.viewLaunchpadTab()
		hints = "↑/↓ nav • o editor • t terminal • f reveal • enter inspect • / search • 1-5/tab switch • T theme • q quit"
	}

	return header + body + "\n" + m.renderFooter(hints)
}
