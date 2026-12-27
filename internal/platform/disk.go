package platform

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/shirou/gopsutil/v3/disk"
)

// DiskInfo captures disk usage for the volume backing a scanned path.
type DiskInfo struct {
	Mount       string
	Total       uint64
	Used        uint64
	Free        uint64
	UsedPercent float64
}

// DiskUsage returns usage statistics for the drive/volume containing targetPath.
func DiskUsage(targetPath string) (DiskInfo, error) {
	probe := targetPath
	if probe == "" {
		probe = "."
	}
	if abs, err := filepath.Abs(probe); err == nil {
		probe = abs
	}

	// Walk upward until we hit an existing directory (in case targetPath doesn't exist yet).
	for {
		if _, err := os.Stat(probe); err == nil {
			break
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			break
		}
		probe = parent
	}

	mount := probe
	if runtime.GOOS == "windows" {
		if vol := filepath.VolumeName(probe); vol != "" {
			mount = vol + `\`
		}
	}

	usage, err := disk.Usage(mount)
	if err != nil && runtime.GOOS != "windows" {
		mount = "/"
		usage, err = disk.Usage(mount)
	}
	if err != nil {
		return DiskInfo{}, err
	}

	displayMount := mount
	if runtime.GOOS != "windows" && len(displayMount) > 28 {
		displayMount = filepath.Base(displayMount)
	}

	return DiskInfo{
		Mount:       displayMount,
		Total:       usage.Total,
		Used:        usage.Used,
		Free:        usage.Free,
		UsedPercent: usage.UsedPercent,
	}, nil
}
