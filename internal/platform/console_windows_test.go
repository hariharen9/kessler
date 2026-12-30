package platform

import (
	"slices"
	"testing"
)

func TestDashboardCommandKeepsFolderExact(t *testing.T) {
	for _, folder := range []string{`E:\a & b;c %PATH% ü 文`, `-odd`} {
		cmd := DashboardCommand(`C:\k\kessler.exe`, folder)
		if want := []string{"--new-console", "--", folder}; !slices.Equal(cmd.Args[1:], want) {
			t.Errorf("args = %q, want %q", cmd.Args[1:], want)
		}
		if cmd.SysProcAttr == nil || cmd.SysProcAttr.CreationFlags != 0x8 {
			t.Errorf("%s: the dashboard must start without our console", folder)
		}
	}
}
