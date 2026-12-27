//go:build !darwin

package platform

import (
	"github.com/shirou/gopsutil/v3/process"
)

// SnapshotActiveProcesses collects all running process CWDs once via gopsutil.
func SnapshotActiveProcesses() *ProcessSnapshot {
	list, err := process.Processes()
	if err != nil {
		return NewProcessSnapshotFromList(nil)
	}

	procs := make([]ActiveProcess, 0, len(list))
	for _, p := range list {
		cwd, err := p.Cwd()
		if err != nil || cwd == "" {
			continue
		}
		name, _ := p.Name()
		procs = append(procs, ActiveProcess{
			PID:  p.Pid,
			Name: name,
			CWD:  cwd,
		})
	}
	return NewProcessSnapshotFromList(procs)
}
