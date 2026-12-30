package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// HardcodedDangerZone is the non-overridable floor of paths Kessler never deletes,
// even if a user or community config omits danger_zone entirely.
var HardcodedDangerZone = []string{
	".env",
	".env.local",
	".env.development",
	".env.production",
	".env.test",
	".env.staging",
	"package-lock.json",
	"yarn.lock",
	"pnpm-lock.yaml",
	"bun.lockb",
	"bun.lock",
	"Cargo.lock",
	"poetry.lock",
	"Pipfile.lock",
	"uv.lock",
	"Gemfile.lock",
	"composer.lock",
	"mix.lock",
	"go.sum",
	"flake.lock",
	".git",
	".ssh",
	"id_rsa",
	"id_ed25519",
	"credentials.json",
	"*.pem",
	"*.key",
}

// ParseConfig unmarshals raw YAML rule data into a Config and applies defaults.
func ParseConfig(data []byte) (Config, error) {
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	cfg = normalizeConfig(cfg)
	return cfg, nil
}

// ValidateConfig checks rule syntax, tiers, categories, and glob patterns.
func ValidateConfig(cfg Config) error {
	for i, rule := range cfg.Rules {
		if strings.TrimSpace(rule.Name) == "" {
			return fmt.Errorf("rule #%d has an empty name", i+1)
		}
		for _, trig := range rule.Triggers {
			if strings.TrimSpace(trig) == "" {
				return fmt.Errorf("rule %q contains an empty trigger", rule.Name)
			}
			if hasGlobMeta(trig) {
				if _, err := filepath.Match(trig, "test"); err != nil {
					return fmt.Errorf("rule %q has invalid trigger glob %q: %w", rule.Name, trig, err)
				}
			}
		}
		if err := validateTargets(rule.Name, rule.Targets); err != nil {
			return err
		}
	}
	if err := validateTargets("global_targets", cfg.GlobalTargets); err != nil {
		return err
	}
	return nil
}

func validateTargets(scope string, targets []RuleTarget) error {
	for _, t := range targets {
		norm := NormalizeTargetPath(t.Path)
		if norm == "" || norm == "." || norm == ".." || strings.HasPrefix(norm, "../") || strings.HasPrefix(norm, "/") {
			return fmt.Errorf("rule %q has unsafe target path %q", scope, t.Path)
		}
		switch t.Tier {
		case TierSafe, TierDeep, TierDanger:
		case "":
			return fmt.Errorf("rule %q target %q is missing tier", scope, t.Path)
		default:
			return fmt.Errorf("rule %q target %q has invalid tier %q (expected safe, deep, or danger)", scope, t.Path, t.Tier)
		}
		if t.Category != "" {
			switch t.Category {
			case CategoryCache, CategoryDeps, CategoryBuild, CategoryTemp:
			default:
				return fmt.Errorf("rule %q target %q has invalid category %q", scope, t.Path, t.Category)
			}
		}
		if hasGlobMeta(norm) {
			if _, err := filepath.Match(filepath.Base(norm), "test"); err != nil {
				return fmt.Errorf("rule %q target %q has invalid glob: %w", scope, t.Path, err)
			}
		}
		if _, err := filepath.Match(t.EachDirHas, "test"); err != nil {
			return fmt.Errorf("rule %q target %q has invalid each_dir_has %q: %w", scope, t.Path, t.EachDirHas, err)
		}
	}
	return nil
}

// MergeConfigs deep-copies base and overlays rules/targets/danger_zone from overlay.
// - Never mutates base or overlay slices.
// - Rules with empty triggers (legacy v1 global rules) are promoted into GlobalTargets.
// - Matching rule names union triggers and merge targets (never downgrading TierDanger).
// - HardcodedDangerZone is always preserved.
func MergeConfigs(base, overlay Config) Config {
	merged := cloneConfig(normalizeConfig(base))
	ov := normalizeConfig(overlay)

	for _, ovRule := range ov.Rules {
		// Promote legacy trigger-less rules into global targets.
		if len(ovRule.Triggers) == 0 {
			merged.GlobalTargets = mergeTargetSlices(merged.GlobalTargets, ovRule.Targets, true)
			continue
		}

		idx := -1
		for i, br := range merged.Rules {
			if br.Name == ovRule.Name {
				idx = i
				break
			}
		}
		if idx == -1 {
			merged.Rules = append(merged.Rules, cloneRule(ovRule))
			continue
		}

		// Union triggers
		trigSet := make(map[string]bool, len(merged.Rules[idx].Triggers))
		for _, t := range merged.Rules[idx].Triggers {
			trigSet[t] = true
		}
		for _, t := range ovRule.Triggers {
			if !trigSet[t] {
				merged.Rules[idx].Triggers = append(merged.Rules[idx].Triggers, t)
				trigSet[t] = true
			}
		}

		// Merge targets (overlay wins unless base is TierDanger)
		merged.Rules[idx].Targets = mergeTargetSlices(merged.Rules[idx].Targets, ovRule.Targets, true)
	}

	merged.GlobalTargets = mergeTargetSlices(merged.GlobalTargets, ov.GlobalTargets, true)
	merged.DangerZone = unionStrings(merged.DangerZone, ov.DangerZone)
	merged.DangerZone = unionStrings(merged.DangerZone, HardcodedDangerZone)

	if ov.SchemaVersion > merged.SchemaVersion {
		merged.SchemaVersion = ov.SchemaVersion
	}
	return merged
}

func normalizeConfig(cfg Config) Config {
	out := Config{
		SchemaVersion: cfg.SchemaVersion,
		DangerZone:    unionStrings(nil, cfg.DangerZone),
	}
	for _, r := range cfg.Rules {
		normTargets := make([]RuleTarget, 0, len(r.Targets))
		for _, t := range r.Targets {
			nt := t
			nt.Path = NormalizeTargetPath(t.Path)
			if nt.Category == "" {
				nt.Category = InferCategory(nt)
			}
			normTargets = append(normTargets, nt)
		}
		if len(r.Triggers) == 0 {
			out.GlobalTargets = mergeTargetSlices(out.GlobalTargets, normTargets, true)
			continue
		}
		nr := Rule{
			Name:     r.Name,
			Triggers: append([]string(nil), r.Triggers...),
			Targets:  normTargets,
		}
		out.Rules = append(out.Rules, nr)
	}
	for _, gt := range cfg.GlobalTargets {
		nt := gt
		nt.Path = NormalizeTargetPath(gt.Path)
		if nt.Category == "" {
			nt.Category = InferCategory(nt)
		}
		out.GlobalTargets = append(out.GlobalTargets, nt)
	}
	out.DangerZone = unionStrings(out.DangerZone, HardcodedDangerZone)
	return out
}

func cloneConfig(cfg Config) Config {
	out := Config{
		SchemaVersion: cfg.SchemaVersion,
		Rules:         make([]Rule, len(cfg.Rules)),
		GlobalTargets: append([]RuleTarget(nil), cfg.GlobalTargets...),
		DangerZone:    append([]string(nil), cfg.DangerZone...),
	}
	for i, r := range cfg.Rules {
		out.Rules[i] = cloneRule(r)
	}
	return out
}

func cloneRule(r Rule) Rule {
	return Rule{
		Name:     r.Name,
		Triggers: append([]string(nil), r.Triggers...),
		Targets:  append([]RuleTarget(nil), r.Targets...),
	}
}

func mergeTargetSlices(base, overlay []RuleTarget, overlayWins bool) []RuleTarget {
	out := append([]RuleTarget(nil), base...)
	for _, ov := range overlay {
		normPath := NormalizeTargetPath(ov.Path)
		if ov.Category == "" {
			ov.Category = InferCategory(ov)
		}
		found := false
		for i, b := range out {
			if NormalizeTargetPath(b.Path) == normPath {
				found = true
				if b.Tier == TierDanger {
					break // Never downgrade danger
				}
				if b.EachDirHas == "" { // an override may add this guard, never remove it
					out[i].EachDirHas = ov.EachDirHas
				}
				if overlayWins {
					out[i].Tier = ov.Tier
					if ov.Category != "" {
						out[i].Category = ov.Category
					}
				} else if tierRank(ov.Tier) > tierRank(b.Tier) {
					out[i].Tier = ov.Tier
				}
				break
			}
		}
		if !found {
			ov.Path = normPath
			out = append(out, ov)
		}
	}
	return out
}

func unionStrings(base, extra []string) []string {
	seen := make(map[string]bool, len(base)+len(extra))
	out := make([]string, 0, len(base)+len(extra))
	for _, s := range base {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, s := range extra {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func tierRank(t Tier) int {
	switch t {
	case TierSafe:
		return 1
	case TierDeep:
		return 2
	case TierDanger:
		return 3
	default:
		return 0
	}
}

// InferCategory assigns a sensible category to legacy v1 targets that omit one.
func InferCategory(t RuleTarget) Category {
	if t.Tier == TierIgnored {
		return CategoryIgnored
	}
	p := strings.ToLower(NormalizeTargetPath(t.Path))
	base := strings.ToLower(filepath.Base(p))

	switch {
	case base == "node_modules" || base == "bower_components" || base == "venv" || base == ".venv" ||
		base == "env" || base == "vendor" || base == "deps" || base == "pods" || base == "packages" ||
		base == ".pub-cache" || strings.Contains(p, "vendor/bundle"):
		return CategoryDeps
	case strings.Contains(base, "cache") || base == "__pycache__" || base == ".next" || base == ".nuxt" ||
		base == ".svelte-kit" || base == ".turbo" || base == ".vite" || base == ".swc" ||
		base == ".gradle" || base == ".terraform" || base == ".astro" || base == ".docusaurus" ||
		base == ".godot" || base == ".idea" || base == ".vscode" || base == ".bundle" ||
		base == ".elixir_ls" || base == ".bsp" || base == ".metals" || base == ".dart_tool" ||
		base == ".tox" || base == ".nox" || base == ".wrangler" || base == ".sst" || base == ".amplify" ||
		strings.HasSuffix(base, "tsbuildinfo") || base == ".pnp.cjs":
		return CategoryCache
	case base == ".ds_store" || base == "__macosx" || base == "thumbs.db" || base == "desktop.ini" ||
		base == "crashreports" || base == "temp" || base == "logs" || base == "saved" ||
		strings.HasSuffix(base, ".temp") || strings.HasSuffix(base, ".tmp") ||
		strings.HasSuffix(base, ".aux") || strings.HasSuffix(base, ".log") ||
		strings.HasSuffix(base, ".synctex.gz"):
		return CategoryTemp
	default:
		return CategoryBuild
	}
}

type matchedRuleInfo struct {
	rule     *Rule
	triggers []string
}

// matchRules returns ALL rules whose triggers match entries inside dir (supports nested triggers like "ProjectSettings/ProjectVersion.txt").
func (s *Scanner) matchRules(dir string, entries []os.DirEntry) []matchedRuleInfo {
	if len(entries) == 0 {
		return nil
	}
	entryMap := make(map[string]bool, len(entries))
	for _, e := range entries {
		entryMap[e.Name()] = true
	}

	var matches []matchedRuleInfo
	for i := range s.Config.Rules {
		rule := &s.Config.Rules[i]
		if len(rule.Triggers) == 0 {
			continue
		}
		var hitTriggers []string
		for _, trig := range rule.Triggers {
			if strings.Contains(trig, "/") {
				if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(trig))); err == nil {
					hitTriggers = append(hitTriggers, trig)
				}
				continue
			}
			if hasGlobMeta(trig) {
				for name := range entryMap {
					if matched, _ := filepath.Match(trig, name); matched {
						hitTriggers = append(hitTriggers, trig)
						break
					}
				}
				continue
			}
			if entryMap[trig] {
				hitTriggers = append(hitTriggers, trig)
			}
		}
		if len(hitTriggers) > 0 {
			matches = append(matches, matchedRuleInfo{
				rule:     rule,
				triggers: hitTriggers,
			})
		}
	}
	return matches
}

func hasGlobMeta(s string) bool {
	return strings.ContainsAny(s, "*?[")
}
