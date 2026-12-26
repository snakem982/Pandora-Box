package internal

import (
	"reflect"
	"testing"

	"github.com/metacubex/mihomo/config"
)

func TestRebaseProfilePath(t *testing.T) {
	tests := []struct {
		name   string
		path   string
		order  string
		want   string
		change bool
	}{
		{
			name:   "rebase another profile order",
			path:   "./profiles/111/ruleset/hitun-ai-domains.yaml",
			order:  "222",
			want:   "./profiles/222/ruleset/hitun-ai-domains.yaml",
			change: true,
		},
		{
			name:   "keep current profile order",
			path:   "./profiles/222/ruleset/hitun-ai-domains.yaml",
			order:  "222",
			want:   "./profiles/222/ruleset/hitun-ai-domains.yaml",
			change: false,
		},
		{
			name:   "support path without leading dot slash",
			path:   "profiles/111/provider/nodes.yaml",
			order:  "222",
			want:   "./profiles/222/provider/nodes.yaml",
			change: true,
		},
		{
			name:   "support windows separators",
			path:   `.\profiles\111\ruleset\a.yaml`,
			order:  "222",
			want:   "./profiles/222/ruleset/a.yaml",
			change: true,
		},
		{
			name:   "leave custom path unchanged",
			path:   "./ruleset/custom.yaml",
			order:  "222",
			want:   "./ruleset/custom.yaml",
			change: false,
		},
		{
			name:   "reject traversal in order segment",
			path:   "./profiles/../ruleset/custom.yaml",
			order:  "222",
			want:   "./profiles/../ruleset/custom.yaml",
			change: false,
		},
		{
			name:   "leave non-numeric profile dir unchanged",
			path:   "./profiles/team/ruleset/custom.yaml",
			order:  "222",
			want:   "./profiles/team/ruleset/custom.yaml",
			change: false,
		},
		{
			name:   "empty order",
			path:   "./profiles/111/ruleset/a.yaml",
			order:  "",
			want:   "./profiles/111/ruleset/a.yaml",
			change: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, changed := rebaseProfilePath(tt.path, tt.order)
			if changed != tt.change || got != tt.want {
				t.Fatalf("rebaseProfilePath(%q, %q) = (%q, %v), want (%q, %v)", tt.path, tt.order, got, changed, tt.want, tt.change)
			}
		})
	}
}

func TestAlignTemplateProfilePaths(t *testing.T) {
	rawCfg := &config.RawConfig{
		ProxyProvider: map[string]map[string]any{
			"sub": {
				"type": "file",
				"path": "./profiles/111/provider/nodes.yaml",
			},
			"remote": {
				"type": "http",
				"path": "./profiles/111/provider/remote.yaml",
			},
		},
		RuleProvider: map[string]map[string]any{
			"ai": {
				"type": "file",
				"path": "./profiles/111/ruleset/hitun-ai-domains.yaml",
			},
			"custom": {
				"type": "file",
				"path": "./ruleset/custom.yaml",
			},
		},
	}

	alignTemplateProfilePaths("222", rawCfg)

	if got := rawCfg.ProxyProvider["sub"]["path"]; got != "./profiles/222/provider/nodes.yaml" {
		t.Fatalf("proxy provider path = %q", got)
	}
	if got := rawCfg.ProxyProvider["remote"]["path"]; got != "./profiles/111/provider/remote.yaml" {
		t.Fatalf("http provider path changed: %q", got)
	}
	if got := rawCfg.RuleProvider["ai"]["path"]; got != "./profiles/222/ruleset/hitun-ai-domains.yaml" {
		t.Fatalf("rule provider path = %q", got)
	}
	if got := rawCfg.RuleProvider["custom"]["path"]; got != "./ruleset/custom.yaml" {
		t.Fatalf("custom path changed: %q", got)
	}
}

func TestMergeProfileRules(t *testing.T) {
	templateRules := []string{
		"DOMAIN-SUFFIX,override.test,REJECT",
		"GEOSITE,cn,DIRECT",
		"MATCH,Proxy",
	}
	profileRules := []string{
		"DOMAIN-SUFFIX,override.test,DIRECT",
		"DOMAIN-SUFFIX,old.test,DIRECT",
		"DOMAIN-SUFFIX,new.test,REJECT",
		"domain-suffix,OLD.test,Proxy",
		"MATCH,DIRECT",
	}
	want := []string{
		"DOMAIN-SUFFIX,override.test,REJECT",
		"GEOSITE,cn,DIRECT",
		"DOMAIN-SUFFIX,old.test,DIRECT",
		"DOMAIN-SUFFIX,new.test,REJECT",
		"MATCH,Proxy",
	}
	if got := mergeProfileRules(templateRules, profileRules); !reflect.DeepEqual(got, want) {
		t.Fatalf("mergeProfileRules() = %#v, want %#v", got, want)
	}
}

func TestMergeProfileRulesWithoutTemplateMatch(t *testing.T) {
	templateRules := []string{"DOMAIN-SUFFIX,override.test,REJECT"}
	profileRules := []string{"DOMAIN-SUFFIX,old.test,DIRECT", "MATCH,Proxy"}
	want := []string{"DOMAIN-SUFFIX,override.test,REJECT", "DOMAIN-SUFFIX,old.test,DIRECT", "MATCH,Proxy"}
	if got := mergeProfileRules(templateRules, profileRules); !reflect.DeepEqual(got, want) {
		t.Fatalf("mergeProfileRules() = %#v, want %#v", got, want)
	}
}

func TestTemplateInheritsProfileRules(t *testing.T) {
	if !templateInheritsProfileRules([]byte("pandora:\n  inherit-profile-rules: true\n")) {
		t.Fatal("expected inherit-profile-rules to be enabled")
	}
	if templateInheritsProfileRules([]byte("pandora:\n  inherit-profile-rules: false\n")) {
		t.Fatal("expected inherit-profile-rules to be disabled")
	}
	if templateInheritsProfileRules([]byte("rules:\n  - MATCH,DIRECT\n")) {
		t.Fatal("expected default replace behavior")
	}
	if templateInheritsProfileRules([]byte("pandora: [invalid")) {
		t.Fatal("expected malformed option to fall back to replace behavior")
	}
}

func TestApplyTemplateProfileOptions(t *testing.T) {
	template := []byte("pandora:\n  inherit-profile-rules: true\nrules:\n  - DOMAIN-SUFFIX,override.test,REJECT\n  - MATCH,Proxy\n")
	rawCfg, err := config.UnmarshalRawConfig(template)
	if err != nil {
		t.Fatalf("UnmarshalRawConfig() error = %v", err)
	}
	rawCfg.RuleProvider = map[string]map[string]any{
		"ai": {"type": "file", "behavior": "domain", "path": "./profiles/111/ruleset/ai.yaml"},
	}
	applyTemplateProfileOptions("222", template, rawCfg, []string{
		"DOMAIN-SUFFIX,profile.test,DIRECT",
		"DOMAIN-SUFFIX,override.test,DIRECT",
		"MATCH,DIRECT",
	})

	if got := rawCfg.RuleProvider["ai"]["path"]; got != "./profiles/222/ruleset/ai.yaml" {
		t.Fatalf("provider path = %q", got)
	}
	wantRules := []string{"DOMAIN-SUFFIX,override.test,REJECT", "DOMAIN-SUFFIX,profile.test,DIRECT", "MATCH,Proxy"}
	if !reflect.DeepEqual(rawCfg.Rule, wantRules) {
		t.Fatalf("rules = %#v, want %#v", rawCfg.Rule, wantRules)
	}
}

func TestApplyTemplateProfileOptionsDisabledKeepsReplace(t *testing.T) {
	template := []byte("rules:\n  - DOMAIN-SUFFIX,template.test,REJECT\n  - MATCH,Proxy\n")
	rawCfg, err := config.UnmarshalRawConfig(template)
	if err != nil {
		t.Fatalf("UnmarshalRawConfig() error = %v", err)
	}
	applyTemplateProfileOptions("222", template, rawCfg, []string{"DOMAIN-SUFFIX,profile.test,DIRECT", "MATCH,DIRECT"})
	wantRules := []string{"DOMAIN-SUFFIX,template.test,REJECT", "MATCH,Proxy"}
	if !reflect.DeepEqual(rawCfg.Rule, wantRules) {
		t.Fatalf("rules = %#v, want %#v", rawCfg.Rule, wantRules)
	}
}
