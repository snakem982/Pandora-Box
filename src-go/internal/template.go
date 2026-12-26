package internal

import (
	"fmt"
	"strings"

	"github.com/metacubex/mihomo/config"
	"gopkg.in/yaml.v3"
)

type templateExtension struct {
	Pandora struct {
		InheritProfileRules bool `yaml:"inherit-profile-rules"`
	} `yaml:"pandora"`
}

// applyTemplateProfileOptions applies profile-aware adjustments after a template
// has replaced the subscription config. It keeps the template portable and
// optionally lets the template inherit rules from the bound profile.
func applyTemplateProfileOptions(profileOrder string, templateBuf []byte, rawCfg *config.RawConfig, profileRules []string) {
	if rawCfg == nil {
		return
	}
	alignTemplateProfilePaths(profileOrder, rawCfg)
	if templateInheritsProfileRules(templateBuf) {
		rawCfg.Rule = mergeProfileRules(rawCfg.Rule, profileRules)
	}
}

func templateInheritsProfileRules(templateBuf []byte) bool {
	var ext templateExtension
	if err := yaml.Unmarshal(templateBuf, &ext); err != nil {
		return false
	}
	return ext.Pandora.InheritProfileRules
}

// alignTemplateProfilePaths rewrites file-based provider paths such as
// ./profiles/<old-order>/ruleset/foo.yaml to the active profile's directory.
// This keeps a template usable after the subscription is re-imported with a
// new snowflake order or when the template is shared with another profile.
func alignTemplateProfilePaths(profileOrder string, rawCfg *config.RawConfig) {
	if rawCfg == nil || profileOrder == "" {
		return
	}
	for _, providers := range []map[string]map[string]any{rawCfg.ProxyProvider, rawCfg.RuleProvider} {
		for _, provider := range providers {
			if providerType, _ := provider["type"].(string); providerType != "file" {
				continue
			}
			providerPath, ok := provider["path"].(string)
			if !ok {
				continue
			}
			if newPath, changed := rebaseProfilePath(providerPath, profileOrder); changed {
				provider["path"] = newPath
			}
		}
	}
}

func rebaseProfilePath(providerPath, profileOrder string) (string, bool) {
	if profileOrder == "" {
		return providerPath, false
	}
	normalized := strings.ReplaceAll(strings.TrimSpace(providerPath), "\\", "/")
	trimmed := strings.TrimPrefix(normalized, "./")
	parts := strings.SplitN(trimmed, "/", 4)
	if len(parts) != 4 || parts[0] != "profiles" || !isDigits(parts[1]) {
		return providerPath, false
	}
	if parts[1] == profileOrder || parts[2] == "" || parts[3] == "" {
		return providerPath, false
	}
	return fmt.Sprintf("./profiles/%s/%s/%s", profileOrder, parts[2], parts[3]), true
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// mergeProfileRules keeps template rules first so explicit template overrides
// win, then inserts profile rules whose rule key is not declared by the
// template before the template's last MATCH rule.
func mergeProfileRules(templateRules, profileRules []string) []string {
	merged := append([]string(nil), templateRules...)
	seen := make(map[string]struct{}, len(templateRules)+len(profileRules))
	for _, rule := range templateRules {
		seen[ruleKey(rule)] = struct{}{}
	}

	insertAt := len(merged)
	for i := len(merged) - 1; i >= 0; i-- {
		if ruleKey(merged[i]) == "MATCH" {
			insertAt = i
			break
		}
	}

	additions := make([]string, 0)
	for _, rule := range profileRules {
		key := ruleKey(rule)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		additions = append(additions, rule)
	}
	if len(additions) == 0 {
		return merged
	}

	out := make([]string, 0, len(merged)+len(additions))
	out = append(out, merged[:insertAt]...)
	out = append(out, additions...)
	out = append(out, merged[insertAt:]...)
	return out
}

func ruleKey(rule string) string {
	parts := strings.Split(rule, ",")
	typ := strings.ToUpper(strings.TrimSpace(parts[0]))
	if typ == "MATCH" {
		return typ
	}
	if len(parts) < 2 {
		return typ
	}
	return typ + "," + strings.ToLower(strings.TrimSpace(parts[1]))
}
