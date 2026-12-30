package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/gen2brain/beeep"
	"github.com/hariharen9/kessler/engine"
	"github.com/hariharen9/kessler/internal/platform"
	"github.com/spf13/cobra"
)

var (
	daemonStart  bool
	daemonStop   bool
	daemonStatus bool
	daemonRun    bool
	daemonDryRun bool
)

var daemonCmd = &cobra.Command{
	Use:   "daemon",
	Short: "Manage Kessler's background sweep daemon",
	Long: `Kessler can run silently once a week to monitor stale safe-tier debris
and sweep (or notify, when daemon.dry_run is true in config.yaml) once the
configured threshold is exceeded. Active projects are always protected.`,
	RunE: runDaemon,
}

func init() {
	daemonCmd.Flags().BoolVar(&daemonStart, "start", false, "Install and start the background daemon")
	daemonCmd.Flags().BoolVar(&daemonStop, "stop", false, "Stop and uninstall the background daemon")
	daemonCmd.Flags().BoolVar(&daemonStatus, "status", false, "Show current schedule status")
	daemonCmd.Flags().BoolVar(&daemonDryRun, "dry-run", false, "Run a check without deleting anything")
	daemonCmd.Flags().BoolVar(&daemonRun, "run", false, "Internal use only: execute scheduled check")
	_ = daemonCmd.Flags().MarkHidden("run")
	rootCmd.AddCommand(daemonCmd)
}

func runDaemon(cmd *cobra.Command, args []string) error {
	if daemonRun || daemonDryRun {
		return runDaemonCheck(daemonDryRun || userConfig.Daemon.DryRun)
	}
	if daemonStop {
		return uninstallDaemon()
	}
	if daemonStart {
		return installDaemon()
	}
	return showDaemonStatus()
}

func runDaemonCheck(dryRun bool) error {
	ctx, stop := signalContext()
	defer stop()

	scanner, err := newScanner()
	if err != nil {
		return err
	}

	paths := userConfig.Daemon.Paths
	if len(paths) == 0 {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		paths = []string{home}
	}

	staleDays := userConfig.Daemon.StaleDays
	if staleDays <= 0 {
		staleDays = 10
	}
	threshold := int64(userConfig.Daemon.ThresholdGB * 1024 * 1024 * 1024)
	if threshold <= 0 {
		threshold = 1 * 1024 * 1024 * 1024
	}

	start := time.Now()
	projects, err := scanner.Scan(ctx, paths, engine.ScanOptions{}, nil)
	if err != nil {
		return err
	}
	warnUnverified(scanner.UnverifiedRepos())

	opts := engine.FilterOptions{
		IncludeDeep: false,
		ShowIgnored: false,
		OlderThan:   time.Duration(staleDays) * 24 * time.Hour,
	}
	filtered := engine.FilterProjects(projects, opts)

	var totalDebris int64
	var items []engine.CleanItem
	for _, p := range filtered {
		totalDebris += p.TotalSize
		for _, a := range p.Artifacts {
			items = append(items, engine.CleanItem{
				ProjectRoot: p.Path,
				Artifact:    a,
			})
		}
	}

	if totalDebris < threshold {
		return nil
	}

	if dryRun {
		msg := fmt.Sprintf("Found %s of stale debris (untouched %d+ days). Run 'kessler clean' to reclaim.",
			engine.FormatBytes(totalDebris), staleDays)
		_ = beeep.Notify("🛰️ Kessler Auto-Pilot (Dry Run)", msg, "")
		fmt.Println(" ", msg)
		return nil
	}

	// Safe sweep with active-process protection enabled (never disrupts running dev servers).
	res := engine.Clean(ctx, engine.CleanRequest{
		Items:       items,
		Mode:        engine.CleanModeTrash,
		AllowActive: false,
		DangerZone:  scanner.Config.DangerZone,
	})

	if res.FreedSpace > 0 {
		sizeStr := engine.FormatBytes(res.FreedSpace)
		_ = beeep.Notify(
			"🛰️ Kessler Auto-Pilot",
			fmt.Sprintf("Safely cleared %s of stale debris (untouched %d+ days).", sizeStr, staleDays),
			"",
		)
		engine.SaveEntry(engine.ScanHistoryEntry{
			Timestamp:    time.Now(),
			Action:       engine.ActionDaemon,
			ScanPath:     "Auto-Pilot Sweep",
			ProjectCount: len(filtered),
			TotalSize:    totalDebris,
			FreedSpace:   res.FreedSpace,
			DurationMs:   time.Since(start).Milliseconds(),
		})
	}
	return nil
}

func installDaemon() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if absExe, err := filepath.Abs(exe); err == nil {
		exe = absExe
	}
	if err := os.MkdirAll(platform.LogDir(), 0o755); err != nil {
		return fmt.Errorf("failed to create log dir: %w", err)
	}

	switch runtime.GOOS {
	case "darwin":
		return installMacLaunchAgent(exe)
	case "windows":
		return installWindowsTask(exe)
	default:
		return installLinuxCron(exe)
	}
}

func uninstallDaemon() error {
	switch runtime.GOOS {
	case "darwin":
		return uninstallMacLaunchAgent()
	case "windows":
		return uninstallWindowsTask()
	default:
		return uninstallLinuxCron()
	}
}

func showDaemonStatus() error {
	fmt.Println("\n  🛰️  KESSLER DAEMON STATUS")
	fmt.Println("  " + strings.Repeat("─", 34))

	var active bool
	switch runtime.GOOS {
	case "darwin":
		home, _ := os.UserHomeDir()
		plistPath := filepath.Join(home, "Library", "LaunchAgents", "kessler.debris.monitor.plist")
		_, err := os.Stat(plistPath)
		active = err == nil
	case "windows":
		out, err := exec.Command("schtasks", "/query", "/tn", "KesslerDebrisMonitor").CombinedOutput()
		active = err == nil && !strings.Contains(string(out), "ERROR")
	default:
		out, _ := exec.Command("crontab", "-l").Output()
		active = strings.Contains(string(out), "kessler daemon --run")
	}

	if active {
		fmt.Println("  Status    : ✅ ACTIVE")
		fmt.Println("  Schedule  : Every Sunday at 00:00")
		fmt.Printf("  Trigger   : > %.1f GB of %d-day stale debris\n", userConfig.Daemon.ThresholdGB, userConfig.Daemon.StaleDays)
		mode := "Safe Trash (active projects skipped)"
		if userConfig.Daemon.DryRun {
			mode = "Notify Only (dry_run: true)"
		}
		fmt.Printf("  Mode      : %s\n", mode)
		fmt.Printf("  Logs      : %s\n", platform.LogDir())
	} else {
		fmt.Println("  Status    : 🔭 INACTIVE")
		fmt.Println("\n  Run 'kessler daemon --start' to enable background monitoring.")
	}
	fmt.Println()
	return nil
}

func installMacLaunchAgent(exePath string) error {
	home, _ := os.UserHomeDir()
	plistPath := filepath.Join(home, "Library", "LaunchAgents", "kessler.debris.monitor.plist")
	logDir := platform.LogDir()

	plistContent := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>kessler.debris.monitor</string>
    <key>ProgramArguments</key>
    <array>
        <string>%s</string>
        <string>daemon</string>
        <string>--run</string>
    </array>
    <key>StartCalendarInterval</key>
    <dict>
        <key>Hour</key>
        <integer>0</integer>
        <key>Minute</key>
        <integer>0</integer>
        <key>Weekday</key>
        <integer>7</integer>
    </dict>
    <key>StandardErrorPath</key>
    <string>%s/daemon.err</string>
    <key>StandardOutPath</key>
    <string>%s/daemon.out</string>
</dict>
</plist>`, exePath, logDir, logDir)

	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		return err
	}
	if err := platform.AtomicWriteFile(plistPath, []byte(plistContent), 0o644); err != nil {
		return err
	}
	_ = exec.Command("launchctl", "unload", plistPath).Run()
	if out, err := exec.Command("launchctl", "load", plistPath).CombinedOutput(); err != nil {
		return fmt.Errorf("launchctl load failed: %s", string(out))
	}
	fmt.Print("\n  ✨ Kessler Daemon installed as a macOS LaunchAgent. See you on Sunday!\n\n")
	return nil
}

func uninstallMacLaunchAgent() error {
	home, _ := os.UserHomeDir()
	plistPath := filepath.Join(home, "Library", "LaunchAgents", "kessler.debris.monitor.plist")
	_ = exec.Command("launchctl", "unload", plistPath).Run()
	_ = os.Remove(plistPath)
	fmt.Print("\n  🧹 Kessler Daemon uninstalled.\n\n")
	return nil
}

func installWindowsTask(exePath string) error {
	args := []string{
		"/create", "/sc", "weekly", "/d", "SUN", "/st", "00:00",
		"/tn", "KesslerDebrisMonitor",
		"/tr", fmt.Sprintf("\"%s\" daemon --run", exePath),
		"/f",
	}
	if out, err := exec.Command("schtasks", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("failed to schedule task: %s", string(out))
	}
	fmt.Print("\n  ✨ Kessler Daemon scheduled as a Windows Task. See you on Sunday!\n\n")
	return nil
}

func uninstallWindowsTask() error {
	if out, err := exec.Command("schtasks", "/delete", "/tn", "KesslerDebrisMonitor", "/f").CombinedOutput(); err != nil {
		return fmt.Errorf("failed to remove task: %s", string(out))
	}
	fmt.Print("\n  🧹 Kessler Daemon uninstalled.\n\n")
	return nil
}

func installLinuxCron(exePath string) error {
	logPath := filepath.Join(platform.LogDir(), "daemon.log")
	cronLine := fmt.Sprintf("0 0 * * 0 %q daemon --run >> %q 2>&1", exePath, logPath)

	current, _ := exec.Command("crontab", "-l").Output()
	lines := strings.Split(string(current), "\n")
	var newLines []string
	for _, line := range lines {
		if strings.TrimSpace(line) != "" && !strings.Contains(line, "kessler daemon --run") {
			newLines = append(newLines, line)
		}
	}
	newLines = append(newLines, cronLine)
	content := strings.Join(newLines, "\n") + "\n"

	tmpFile, err := os.CreateTemp("", "kessler-cron-*")
	if err != nil {
		return err
	}
	tmpName := tmpFile.Name()
	defer os.Remove(tmpName)
	if _, err := tmpFile.WriteString(content); err != nil {
		_ = tmpFile.Close()
		return err
	}
	_ = tmpFile.Close()

	if out, err := exec.Command("crontab", tmpName).CombinedOutput(); err != nil {
		return fmt.Errorf("crontab update failed: %s", string(out))
	}
	fmt.Print("\n  ✨ Kessler Daemon added to crontab. See you on Sunday!\n\n")
	return nil
}

func uninstallLinuxCron() error {
	current, err := exec.Command("crontab", "-l").Output()
	if err != nil {
		return nil
	}
	lines := strings.Split(string(current), "\n")
	var newLines []string
	found := false
	for _, line := range lines {
		if strings.Contains(line, "kessler daemon --run") {
			found = true
			continue
		}
		if strings.TrimSpace(line) != "" {
			newLines = append(newLines, line)
		}
	}
	if !found {
		fmt.Print("\n  🔭 No Kessler daemon schedule found.\n\n")
		return nil
	}
	if len(newLines) == 0 {
		_ = exec.Command("crontab", "-r").Run()
		fmt.Print("\n  🧹 Kessler Daemon uninstalled.\n\n")
		return nil
	}
	tmpFile, err := os.CreateTemp("", "kessler-cron-*")
	if err != nil {
		return err
	}
	tmpName := tmpFile.Name()
	defer os.Remove(tmpName)
	_, _ = tmpFile.WriteString(strings.Join(newLines, "\n") + "\n")
	_ = tmpFile.Close()
	_ = exec.Command("crontab", tmpName).Run()
	fmt.Print("\n  🧹 Kessler Daemon uninstalled.\n\n")
	return nil
}
