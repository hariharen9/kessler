package cmd

import "testing"

func TestStartupAction(t *testing.T) {
	tests := []struct {
		name string
		args []string
		in   startup
		want startupStep
	}{
		{"menu entry on older Windows", []string{"review", "X"}, startup{fromExplorer: true, hasConsole: true}, closeConsole},
		{"menu entry", []string{"review", "X"}, startup{fromExplorer: true}, leaveConsole},
		{"review typed in a terminal", []string{"review", "X"}, startup{hasConsole: true, hasOutput: true}, leaveConsole},
		{"dashboard from the dialog", []string{"--new-console", "--", "X"}, startup{hasOutput: true}, openConsole},
		{"double-click", nil, startup{fromExplorer: true}, openConsole},
		{"another launcher", []string{"X"}, startup{}, openConsole},
		{"scheduled daemon", []string{"daemon", "--run"}, startup{}, leaveConsole},
		{"daemon typed into Win+R", []string{"daemon", "--start"}, startup{fromExplorer: true}, openConsole},
		{"output captured by a program", []string{"scan", "--json"}, startup{hasOutput: true}, leaveConsole},
		{"terminal", []string{"scan"}, startup{hasConsole: true, hasOutput: true}, leaveConsole},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := startupAction(tt.args, tt.in); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
