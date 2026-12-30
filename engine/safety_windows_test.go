package engine

import (
	"context"
	"testing"
)

func TestGitRunsWithoutWindow(t *testing.T) {
	cmd := gitCommand(context.Background(), `C:\`, "status")
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.CreationFlags&0x08000000 == 0 {
		t.Fatal("git would open a console window when Kessler has none")
	}
}
