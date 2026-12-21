package models

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const fullCatalog = `{"version":2,"fetchedAt":%d,"catalog":{"surface":"cc","config":{"id":"cc","models":[
 {"id":"claude-opus-5-5","name":"Opus 5.5","section":"main",
  "thinking":{"effort_options":[{"id":"low"},{"id":"high"}]},
  "runtime":{"effort_levels":["low","medium","high","xhigh","max"]}},
 {"id":"claude-haiku-4-5-20251001","name":"Haiku 4.5","section":"overflow"}]}}}`

const badgesCatalog = `{"version":2,"fetchedAt":%d,"staleAt":0,"catalog":{"surface":"cc","config":{"id":"cc","models":[
 {"id":"claude-opus-5-5","section":"main"},{"id":"claude-haiku-4-5-20251001","section":"overflow"}]}}}`

const slimCatalog = `{"fetchedAt":%d,"catalog":{"config":{"models":[{"id":"claude-opus-5-5","section":"main"}]}}}`

func TestClaudeCatalogPick(t *testing.T) {
	all := []string{"low", "medium", "high", "xhigh", "max"}
	tests := []struct {
		name      string
		files     map[string]string // file name -> format with one %d (fetchedAt)
		at        map[string]int64
		fromCache bool
		opus      []string // expected efforts for claude-opus-5-5
		label     string
	}{
		{
			name:      "badges sidecar with equal fetchedAt is ignored",
			files:     map[string]string{"x-cc.badges.json": badgesCatalog, "x-cc.json": fullCatalog},
			at:        map[string]int64{"x-cc.badges.json": 100, "x-cc.json": 100},
			fromCache: true, opus: all, label: "Opus 5.5",
		},
		{
			name:      "only badges file falls back to built-in list",
			files:     map[string]string{"x-cc.badges.json": badgesCatalog},
			at:        map[string]int64{"x-cc.badges.json": 100},
			fromCache: false, opus: claudeEfforts, label: "Opus 5.5",
		},
		{
			name:      "newer full catalog wins over older",
			files:     map[string]string{"a.json": slimCatalog, "b.json": fullCatalog},
			at:        map[string]int64{"a.json": 50, "b.json": 100},
			fromCache: true, opus: all, label: "Opus 5.5",
		},
		{
			name:      "newer catalog wins even without efforts",
			files:     map[string]string{"a.json": fullCatalog, "b.json": slimCatalog},
			at:        map[string]int64{"a.json": 50, "b.json": 100},
			fromCache: true, opus: nil, label: "claude-opus-5-5",
		},
		{
			name:      "equal fetchedAt prefers catalog with efforts regardless of order",
			files:     map[string]string{"a.json": slimCatalog, "b.json": fullCatalog},
			at:        map[string]int64{"a.json": 100, "b.json": 100},
			fromCache: true, opus: all, label: "Opus 5.5",
		},
		{
			name:      "equal fetchedAt prefers catalog with efforts (reverse order)",
			files:     map[string]string{"a.json": fullCatalog, "b.json": slimCatalog},
			at:        map[string]int64{"a.json": 100, "b.json": 100},
			fromCache: true, opus: all, label: "Opus 5.5",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("CLAUDE_CONFIG_DIR", dir)
			cat := filepath.Join(dir, "cache", "model-catalog")
			if err := os.MkdirAll(cat, 0o755); err != nil {
				t.Fatal(err)
			}
			for name, format := range tc.files {
				body := []byte(fmt.Sprintf(format, tc.at[name]))
				if err := os.WriteFile(filepath.Join(cat, name), body, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			list, fromCache := Claude()
			if fromCache != tc.fromCache {
				t.Fatalf("fromCache = %v, want %v", fromCache, tc.fromCache)
			}
			opus, ok := Find(list, "claude-opus-5-5")
			if !ok {
				t.Fatalf("claude-opus-5-5 missing from %v", IDs(list))
			}
			if !slices.Equal(opus.Efforts, tc.opus) {
				t.Errorf("efforts = %v, want %v", opus.Efforts, tc.opus)
			}
			if opus.Label != tc.label {
				t.Errorf("label = %q, want %q", opus.Label, tc.label)
			}
		})
	}
}

func TestClaudeAliasesFromFullCatalog(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	cat := filepath.Join(dir, "cache", "model-catalog")
	_ = os.MkdirAll(cat, 0o755)
	_ = os.WriteFile(filepath.Join(cat, "x-cc.json"), []byte(fmt.Sprintf(fullCatalog, 1)), 0o644)
	list, _ := Claude()
	h, ok := Find(list, "claude-haiku-4-5")
	if !ok || h.Current {
		t.Fatalf("undated haiku alias: ok=%v current=%v", ok, h.Current)
	}
}
