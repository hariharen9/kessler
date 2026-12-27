//go:build darwin

package platform

import (
	"bufio"
	"bytes"
	"os/exec"
	"strconv"
)

// SnapshotActiveProcesses collects all running process CWDs once on macOS using lsof
// (avoiding CGO overhead from gopsutil).
func SnapshotActiveProcesses() *ProcessSnapshot {
	cmd := exec.Command("lsof", "-d", "cwd", "-F", "pcn")
	var out bytes.Buffer
	cmd.Stdout = &out
	_ = cmd.Run()

	var procs []ActiveProcess
	var current ActiveProcess
	scanner := bufio.NewScanner(&out)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) < 2 {
			continue
		}
		prefix := line[0]
		value := line[1:]
		switch prefix {
		case 'p':
			if current.PID != 0 && current.CWD != "" {
				procs = append(procs, current)
			}
			pid, _ := strconv.ParseInt(value, 10, 32)
			current = ActiveProcess{PID: int32(pid)}
		case 'c':
			current.Name = value
		case 'n':
			current.CWD = value
		}
	}
	if current.PID != 0 && current.CWD != "" {
		procs = append(procs, current)
	}
	return NewProcessSnapshotFromList(procs)
}
