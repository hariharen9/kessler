package main

import (
	_ "embed"

	"github.com/hariharen9/kessler/cmd"
)

//go:embed assets/default-rules.yaml
var defaultRules []byte

var (
	version = "dev"
	commit  = "none"
)

func main() {
	cmd.RulesData = defaultRules
	cmd.Version = version
	cmd.Commit = commit
	cmd.Execute()
}
