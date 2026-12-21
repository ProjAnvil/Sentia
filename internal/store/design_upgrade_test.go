// design_upgrade_test.go: upgrade-path soak for databases created before design versioning.
package store

import (
	"strings"
	"testing"

	"sentia/internal/model"
)

// TestLegacyDesignDBUpgradesToVersionChains pins the v0.1.1 -> v0.2.0 migration:
// UNIQUE natural-key indexes become plain indexes, legacy statuses normalize,
// and existing content rows gain v1 version rows.
func TestLegacyDesignDBUpgradesToVersionChains(t *testing.T) {
	path := t.TempDir() + "/legacy.db"
	s, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	indexes := []struct{ name, table, cols string }{
		{"idx_enum_designs_repo_code", model.TableAppDesignEnums, "repo_id, code"},
		{"idx_database_designs_repo_name", model.TableAppDesignTables, "repo_id, name"},
		{"idx_redis_keys_repo_pattern", model.TableAppDesignRedisKeys, "repo_id, key_pattern"},
	}
	for _, idx := range indexes {
		if err := s.DB().Exec("DROP INDEX IF EXISTS " + idx.name).Error; err != nil {
			t.Fatal(err)
		}
		if err := s.DB().Exec("CREATE UNIQUE INDEX " + idx.name + " ON " + idx.table + "(" + idx.cols + ")").Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := designsRepo(t, s, "legacy-svc")
	content := &model.EnumDesign{
		RepoID: repo.ID, Code: "LegacyStatus", Name: "legacy status",
		ValuesJSON: `[0]`, Status: "human_confirmed", Source: "ai",
	}
	if err := s.DB().Create(content).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB().Create(&model.DesignRegistry{
		DesignID: "DS0001", Kind: "enum", RefID: content.ID,
		Status: "human_confirmed", Source: "ai",
	}).Error; err != nil {
		t.Fatal(err)
	}
	retired := &model.EnumDesign{
		RepoID: repo.ID, Code: "RetiredStatus", Name: "retired status",
		ValuesJSON: `[0]`, Status: "deprecated", Source: "ai",
	}
	if err := s.DB().Create(retired).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB().Create(&model.DesignRegistry{
		DesignID: "DS0002", Kind: "enum", RefID: retired.ID,
		Status: "rejected", Source: "ai",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	upgraded, err := OpenPlain(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = upgraded.Close() })

	for _, idx := range indexes {
		var ddl string
		if err := upgraded.DB().Raw(
			"SELECT sql FROM sqlite_master WHERE type = 'index' AND name = ?", idx.name,
		).Scan(&ddl).Error; err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(strings.ToUpper(ddl), "CREATE INDEX") {
			t.Fatalf("index %s is still unique: %s", idx.name, ddl)
		}
	}
	if err := upgraded.EnsureDesignVersions(); err != nil {
		t.Fatal(err)
	}
	versions, err := upgraded.ListDesignVersions("DS0001")
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 1 || versions[0].Version != 1 ||
		versions[0].Status != DesignStatusConfirmed || !versions[0].IsCurrent {
		t.Fatalf("legacy chain = %+v, want one current confirmed v1", versions)
	}
	var reg model.DesignRegistry
	if err := upgraded.DB().Where("design_id = ?", "DS0001").First(&reg).Error; err != nil {
		t.Fatal(err)
	}
	if reg.Version != 1 || !reg.IsCurrent || reg.Status != DesignStatusConfirmed {
		t.Fatalf("legacy registry = %+v, want current confirmed v1", reg)
	}
	// A second content row with the same natural key must now be allowed:
	// one design owns several content rows, one per version.
	if err := upgraded.DB().Create(&model.EnumDesign{
		RepoID: repo.ID, Code: "LegacyStatus", Name: "legacy status v2",
		ValuesJSON: `[0,1]`, Status: DesignStatusDraft, Source: "ai",
	}).Error; err != nil {
		t.Fatalf("natural key must not be unique after upgrade: %v", err)
	}
	// Retired legacy designs stay retired: no confirmed status, no current flag,
	// no row in the human supervision inbox, and no versionable source.
	legacy, err := upgraded.ListDesignVersions("DS0002")
	if err != nil {
		t.Fatal(err)
	}
	if len(legacy) != 1 || legacy[0].Status != legacyDesignStatusRetired || legacy[0].IsCurrent {
		t.Fatalf("retired chain = %+v, want one non-current retired v1", legacy)
	}
	var retiredReg model.DesignRegistry
	if err := upgraded.DB().Where("design_id = ?", "DS0002").First(&retiredReg).Error; err != nil {
		t.Fatal(err)
	}
	if retiredReg.Status != legacyDesignStatusRetired || retiredReg.IsCurrent {
		t.Fatalf("retired registry = %+v, want retired and non-current", retiredReg)
	}
	pending, err := upgraded.ListPendingDesignReviewsScoped(nil, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pending {
		if p.DesignID == "DS0002" {
			t.Fatalf("retired design must not enter the supervision inbox: %+v", p)
		}
	}
}
