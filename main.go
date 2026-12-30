package main

import (
	_ "embed"

	"github.com/hariharen9/kessler/cmd"
)

//go:generate go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --arch amd64,arm64 --out rsrc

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
