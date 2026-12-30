package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultAndCommunityRulesValid(t *testing.T) {
	for _, rel := range []string{
		filepath.Join("..", "assets", "default-rules.yaml"),
		filepath.Join("..", "community-rules.yaml"),
	} {
		data, err := os.ReadFile(rel)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		cfg, err := ParseConfig(data)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		if err := ValidateConfig(cfg); err != nil {
			t.Fatalf("validate %s: %v", rel, err)
		}
	}

	data, _ := os.ReadFile(filepath.Join("..", "assets", "default-rules.yaml"))
	cfg, _ := ParseConfig(data)
	if len(cfg.GlobalTargets) == 0 {
		t.Fatalf("expected global_targets in default-rules.yaml")
	}
}

func TestMergeConfigsDeepCopyAndSafety(t *testing.T) {
	base := Config{
		Rules: []Rule{
			{
				Name:     "Node",
				Triggers: []string{"package.json"},
				Targets: []RuleTarget{
					{Path: "node_modules", Tier: TierSafe},
					{Path: "secret", Tier: TierDanger},
				},
			},
		},
		DangerZone: []string{".env"},
	}
	overlay := Config{
		Rules: []Rule{
			{
				Name:     "Node",
				Triggers: []string{"deno.json"},
				Targets: []RuleTarget{
					{Path: "node_modules", Tier: TierDeep},
					{Path: "secret", Tier: TierSafe}, // Must NOT downgrade danger!
					{Path: ".custom-cache", Tier: TierSafe},
				},
			},
			{
				Name:     "Legacy Global",
				Triggers: nil, // Should promote to GlobalTargets
				Targets:  []RuleTarget{{Path: ".DS_Store", Tier: TierSafe}},
			},
		},
		DangerZone: []string{"keys.json"},
	}

	merged := MergeConfigs(base, overlay)

	// Base must not be mutated.
	if len(base.Rules[0].Triggers) != 1 || len(base.Rules[0].Targets) != 2 {
		t.Fatalf("MergeConfigs mutated base rule: %+v", base.Rules[0])
	}
	if base.Rules[0].Targets[0].Tier != TierSafe {
		t.Fatalf("MergeConfigs mutated base target tier: %+v", base.Rules[0].Targets[0])
	}

	// Overlay updates non-danger target, cannot downgrade danger.
	var sawSecretDanger, sawCustom, sawNodeDeep bool
	for _, tgt := range merged.Rules[0].Targets {
		switch tgt.Path {
		case "secret":
			sawSecretDanger = tgt.Tier == TierDanger
		case ".custom-cache":
			sawCustom = true
		case "node_modules":
			sawNodeDeep = tgt.Tier == TierDeep
		}
	}
	if !sawSecretDanger {
		t.Fatalf("overlay downgraded TierDanger target!")
	}
	if !sawCustom || !sawNodeDeep {
		t.Fatalf("expected merged custom target and overridden node_modules tier, got %+v", merged.Rules[0].Targets)
	}
	if len(merged.GlobalTargets) != 1 || merged.GlobalTargets[0].Path != ".DS_Store" {
		t.Fatalf("expected legacy empty-trigger rule promoted to GlobalTargets, got %+v", merged.GlobalTargets)
	}
}

func TestValidateConfigRejectsUnsafeTargets(t *testing.T) {
	badConfigs := []Config{
		{Rules: []Rule{{Name: "", Triggers: []string{"a"}, Targets: []RuleTarget{{Path: "b", Tier: TierSafe}}}}},
		{Rules: []Rule{{Name: "BadRel", Triggers: []string{"a"}, Targets: []RuleTarget{{Path: "../outside", Tier: TierSafe}}}}},
		{Rules: []Rule{{Name: "BadTier", Triggers: []string{"a"}, Targets: []RuleTarget{{Path: "dist", Tier: "yolo"}}}}},
		{Rules: []Rule{{Name: "BadGlob", Triggers: []string{"[unclosed"}, Targets: []RuleTarget{{Path: "dist", Tier: TierSafe}}}}},
	}
	for i, cfg := range badConfigs {
		if err := ValidateConfig(cfg); err == nil {
			t.Errorf("case %d: expected validation error, got nil", i)
		}
	}
}

func TestEachDirHasSurvivesOverrides(t *testing.T) {
	guarded := RuleTarget{Path: "packages", Tier: TierSafe, EachDirHas: "*.nupkg"}
	plain := RuleTarget{Path: "packages", Tier: TierDeep}
	rule := func(name string, target RuleTarget) Rule {
		return Rule{Name: name, Triggers: []string{"*.sln"}, Targets: []RuleTarget{target}}
	}

	merged := MergeConfigs(Config{Rules: []Rule{rule(".NET", guarded)}}, Config{Rules: []Rule{rule(".NET", plain)}})
	if got := merged.Rules[0].Targets[0]; got.EachDirHas != "*.nupkg" || got.Tier != TierDeep {
		t.Errorf("after a user override: %+v", got)
	}

	s := &Scanner{}
	for _, order := range [][]RuleTarget{{guarded, plain}, {plain, guarded}} {
		a, b := rule("a", order[0]), rule("b", order[1])
		got := s.collectCandidates([]matchedRuleInfo{{rule: &a}, {rule: &b}}, false)
		if len(got) != 1 || got[0].target.EachDirHas != "*.nupkg" {
			t.Errorf("two rules on one path: %+v", got)
		}
	}

	bad := Config{Rules: []Rule{rule("x", RuleTarget{Path: "p", Tier: TierSafe, EachDirHas: "[", Category: CategoryDeps})}}
	if err := ValidateConfig(bad); err == nil {
		t.Error("an invalid each_dir_has pattern was accepted")
	}
}
