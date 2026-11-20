// demo_i18n_test.go: the language-bundle guard. The English world is the demo default
// (2026-11-19 batch), so this file pins two invariants: (1) the English seed is genuinely
// English — project/user/feature strings carry no Han characters; (2) both bundles produce
// structurally identical worlds, so every count-based contract (demo_fixture_test floors,
// e2e/IT expectations) holds in either language.
package demo

import (
	"path/filepath"
	"testing"
	"unicode"

	"sentia/internal/knotapi"
	"sentia/internal/llm"
	"sentia/internal/model"
	"sentia/internal/secrets"
	"sentia/internal/store"
	"sentia/internal/workflow"
)

// seedLangWorld seeds a throwaway world in one language and returns its store.
func seedLangWorld(t *testing.T, lang Lang) *store.Store {
	t.Helper()
	dir := t.TempDir()
	vault, err := secrets.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.OpenPlain(filepath.Join(dir, "sentia.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	st.SetVault(vault)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	if _, err := knotapi.New(st.DB()); err != nil {
		t.Fatal(err)
	}
	if err := Seed(st, workflow.New(st, llm.NewDynamic(st)), vault, dir, lang); err != nil {
		t.Fatal(err)
	}
	return st
}

func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// TestSeedEnglishWorld: the default demo language lands an English world — English
// project name, the real-person English roster, and no Han characters in the seeded
// display strings (project, sprints, features, defects).
func TestSeedEnglishWorld(t *testing.T) {
	st := seedLangWorld(t, LangEN)

	var proj model.Project
	if err := st.DB().First(&proj).Error; err != nil {
		t.Fatal(err)
	}
	if proj.Name != en.projectName {
		t.Fatalf("project name: want %q, got %q", en.projectName, proj.Name)
	}
	if hasHan(proj.Name + proj.Description) {
		t.Fatalf("english project carries Han characters: %+v", proj)
	}
	pm, err := st.GetUserByEmail("pm@jiade.demo")
	if err != nil {
		t.Fatal(err)
	}
	if pm.Name != "Emily Carter" {
		t.Fatalf("pm display name: want the English roster name, got %q", pm.Name)
	}
	var sprints []model.Sprint
	if err := st.DB().Find(&sprints).Error; err != nil {
		t.Fatal(err)
	}
	for _, s := range sprints {
		if hasHan(s.Name) {
			t.Fatalf("english sprint name carries Han characters: %q", s.Name)
		}
	}
	var feats []model.Feature
	if err := st.DB().Find(&feats).Error; err != nil {
		t.Fatal(err)
	}
	if len(feats) != 16 {
		t.Fatalf("english features: want 16 (volume floor), got %d", len(feats))
	}
	for _, f := range feats {
		if hasHan(f.Title) {
			t.Fatalf("english feature title carries Han characters: %q", f.Title)
		}
	}
	var defects []model.Defect
	if err := st.DB().Find(&defects).Error; err != nil {
		t.Fatal(err)
	}
	for _, d := range defects {
		if hasHan(d.Title + d.CreatedBy) {
			t.Fatalf("english defect carries Han characters: %+v", d)
		}
	}
}

// TestSeedLanguageParity: both bundles build the same world shape — every count the
// fixture contracts pin must match across languages.
func TestSeedLanguageParity(t *testing.T) {
	counts := func(st *store.Store) map[string]int64 {
		out := map[string]int64{}
		tables := []string{"sprints", "features", "requirements", "system_requirements", "specs",
			"plans", "test_cases", "defects", "releases", "workflow_runs", "agent_pipelines",
			"knot_apis", "redis_keys", "knowledge_records", "chat_sessions", "users"}
		for _, tbl := range tables {
			var n int64
			if err := st.DB().Table(tbl).Count(&n).Error; err != nil {
				t.Fatalf("count %s: %v", tbl, err)
			}
			out[tbl] = n
		}
		return out
	}
	zh := counts(seedLangWorld(t, LangZhCN))
	enn := counts(seedLangWorld(t, LangEN))
	for tbl, n := range zh {
		if enn[tbl] != n {
			t.Fatalf("table %s: zhcn=%d en=%d — bundles drifted out of parity", tbl, n, enn[tbl])
		}
	}
}

// TestParseLangLocaleShapes: $LANG-style values normalize onto the two bundle
// languages (a raw `--lang en_US.UTF-8` copy must not fail the demo command).
func TestParseLangLocaleShapes(t *testing.T) {
	for in, want := range map[string]Lang{
		"": LangEN, "en": LangEN, "EN": LangEN,
		"en_US.UTF-8": LangEN, "en-US": LangEN, "en_GB": LangEN,
		"zhcn": LangZhCN, "zh-CN": LangZhCN, "zh_CN.UTF-8": LangZhCN, "zh": LangZhCN,
		"zh_TW": LangZhCN, // single zh bundle; script/region variants fold onto it
	} {
		got, err := ParseLang(in)
		if err != nil || got != want {
			t.Errorf("ParseLang(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"fr_FR", "japanese", "enlish"} {
		if _, err := ParseLang(bad); err == nil {
			t.Errorf("ParseLang(%q) must be rejected", bad)
		}
	}
}
