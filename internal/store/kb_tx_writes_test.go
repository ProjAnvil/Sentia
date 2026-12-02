package store

import (
	"testing"

	"sentia/internal/model"
)

type kbChangeWriteFixture struct {
	s       *Store
	project *model.Project
	repo    *model.Repo
	feature *model.Feature
	req     *model.Requirement
	sr      *model.SystemRequirement
}

func newKBChangeWriteFixture(t *testing.T) *kbChangeWriteFixture {
	t.Helper()
	s, err := OpenPlain(t.TempDir()+"/kb_writes.db", nil)
	if err != nil {
		t.Fatalf("OpenPlain: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	p := &model.Project{Name: "kb-writes"}
	if err := s.DB().Create(p).Error; err != nil {
		t.Fatalf("seed project: %v", err)
	}
	r := &model.Repo{ProjectID: p.ID, Name: "kb-writes-svc"}
	if err := s.DB().Create(r).Error; err != nil {
		t.Fatalf("seed repo: %v", err)
	}
	f := &model.Feature{ProjectID: p.ID, Title: "kb writes", State: "draft", CreatedAt: Now(), UpdatedAt: Now()}
	if err := s.DB().Create(f).Error; err != nil {
		t.Fatalf("seed feature: %v", err)
	}
	q := &model.Requirement{FeatureID: f.ID, Title: "BR", CreatedAt: Now()}
	if err := s.DB().Create(q).Error; err != nil {
		t.Fatalf("seed requirement: %v", err)
	}
	sr := &model.SystemRequirement{FeatureID: f.ID, RepoID: r.ID, Title: "SR", CreatedAt: Now(), UpdatedAt: Now()}
	if err := s.DB().Create(sr).Error; err != nil {
		t.Fatalf("seed system requirement: %v", err)
	}
	return &kbChangeWriteFixture{s: s, project: p, repo: r, feature: f, req: q, sr: sr}
}

func (fx *kbChangeWriteFixture) clearOutbox(t *testing.T) {
	t.Helper()
	if err := fx.s.DB().Where("1 = 1").Delete(&model.KBChange{}).Error; err != nil {
		t.Fatalf("clear outbox: %v", err)
	}
}

func assertOneKBChange(t *testing.T, s *Store, scope string, featureID, projectID int64) {
	t.Helper()
	var rows []model.KBChange
	if err := s.DB().Order("id").Find(&rows).Error; err != nil {
		t.Fatalf("read outbox: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("outbox rows = %d, want 1 (rows: %+v)", len(rows), rows)
	}
	if rows[0].Scope != scope {
		t.Errorf("outbox scope = %q, want %q", rows[0].Scope, scope)
	}
	if rows[0].FeatureID != featureID {
		t.Errorf("outbox feature_id = %d, want %d", rows[0].FeatureID, featureID)
	}
	if rows[0].ProjectID != projectID {
		t.Errorf("outbox project_id = %d, want %d", rows[0].ProjectID, projectID)
	}
}

func TestKBChangeWriteRegistersEachMaterializedTable(t *testing.T) {
	cases := []struct {
		name  string
		scope string
		write func(t *testing.T, fx *kbChangeWriteFixture) int64
	}{
		{"app_flow_features", "feature", func(t *testing.T, fx *kbChangeWriteFixture) int64 {
			f := &model.Feature{ProjectID: fx.project.ID, Title: "new feature"}
			if err := fx.s.CreateFeature(f); err != nil {
				t.Fatalf("CreateFeature: %v", err)
			}
			return f.ID
		}},
		{"app_flow_prds", "prd", func(t *testing.T, fx *kbChangeWriteFixture) int64 {
			d := &model.PRDDocument{FeatureID: fx.feature.ID, OriginalName: "a.md", Ext: "md",
				MimeType: "text/markdown", SHA256: "sha-prd", Source: "upload", Status: "ready"}
			if err := fx.s.CreatePRDDocument(d); err != nil {
				t.Fatalf("CreatePRDDocument: %v", err)
			}
			return fx.feature.ID
		}},
		{"app_flow_requirements", "requirement", func(t *testing.T, fx *kbChangeWriteFixture) int64 {
			if err := fx.s.ReplaceRequirements(fx.feature.ID, []model.Requirement{{Title: "BR new"}}); err != nil {
				t.Fatalf("ReplaceRequirements: %v", err)
			}
			return fx.feature.ID
		}},
		{"app_flow_system_requirements", "sr", func(t *testing.T, fx *kbChangeWriteFixture) int64 {
			sr := &model.SystemRequirement{FeatureID: fx.feature.ID, RepoID: fx.repo.ID, Title: "SR new"}
			if err := fx.s.CreateSystemRequirement(sr); err != nil {
				t.Fatalf("CreateSystemRequirement: %v", err)
			}
			return fx.feature.ID
		}},
		{"app_flow_specs", "spec", func(t *testing.T, fx *kbChangeWriteFixture) int64 {
			if _, err := fx.s.SaveSpec(fx.feature.ID, fx.sr.ID, "spec body"); err != nil {
				t.Fatalf("SaveSpec: %v", err)
			}
			return fx.feature.ID
		}},
		{"app_flow_plans", "plan", func(t *testing.T, fx *kbChangeWriteFixture) int64 {
			if _, err := fx.s.SavePlan(fx.feature.ID, fx.sr.ID, "plan body"); err != nil {
				t.Fatalf("SavePlan: %v", err)
			}
			return fx.feature.ID
		}},
		{"app_quality_test_cases", "testcase", func(t *testing.T, fx *kbChangeWriteFixture) int64 {
			c := &model.TestCase{FeatureID: fx.feature.ID, Title: "TC new"}
			if err := fx.s.CreateTestCase(c); err != nil {
				t.Fatalf("CreateTestCase: %v", err)
			}
			return fx.feature.ID
		}},
		{"app_flow_exploration_reports", "exploration", func(t *testing.T, fx *kbChangeWriteFixture) int64 {
			if err := fx.s.SaveExplorationReport(fx.feature.ID, "exploration body"); err != nil {
				t.Fatalf("SaveExplorationReport: %v", err)
			}
			return fx.feature.ID
		}},
		{"app_flow_acceptance_reports", "acceptance", func(t *testing.T, fx *kbChangeWriteFixture) int64 {
			if err := fx.s.SaveAcceptanceReport(fx.feature.ID, "acceptance body"); err != nil {
				t.Fatalf("SaveAcceptanceReport: %v", err)
			}
			return fx.feature.ID
		}},
		{"app_flow_artifacts", "artifact", func(t *testing.T, fx *kbChangeWriteFixture) int64 {
			if err := fx.s.SetFeatureArtifact(fx.feature.ID, "test_report", "artifact body"); err != nil {
				t.Fatalf("SetFeatureArtifact: %v", err)
			}
			return fx.feature.ID
		}},
		{"app_flow_releases", "release", func(t *testing.T, fx *kbChangeWriteFixture) int64 {
			r := &model.Release{FeatureID: fx.feature.ID, Version: "v1"}
			if err := fx.s.CreateRelease(r); err != nil {
				t.Fatalf("CreateRelease: %v", err)
			}
			return fx.feature.ID
		}},
		{"app_flow_requirement_repos", "requirement", func(t *testing.T, fx *kbChangeWriteFixture) int64 {
			if err := fx.s.SetRequirementRepos(fx.req.ID, []model.RequirementRepo{{RepoID: fx.repo.ID}}); err != nil {
				t.Fatalf("SetRequirementRepos: %v", err)
			}
			return fx.feature.ID
		}},
		{"app_flow_feature_repos", "feature", func(t *testing.T, fx *kbChangeWriteFixture) int64 {
			if err := fx.s.SetFeatureRepos(fx.feature.ID, []int64{fx.repo.ID}); err != nil {
				t.Fatalf("SetFeatureRepos: %v", err)
			}
			return fx.feature.ID
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fx := newKBChangeWriteFixture(t)
			fx.clearOutbox(t)
			wantFeatureID := tc.write(t, fx)
			assertOneKBChange(t, fx.s, tc.scope, wantFeatureID, fx.project.ID)
		})
	}
}

func TestKBChangeWriteSkipsZeroAffectedRows(t *testing.T) {
	fx := newKBChangeWriteFixture(t)
	fx.clearOutbox(t)

	if err := fx.s.UpdateFeature(&model.Feature{ID: 987654, Title: "missing"}); err != nil {
		t.Fatalf("UpdateFeature on a missing row: %v", err)
	}
	var n int64
	if err := fx.s.DB().Model(&model.KBChange{}).Count(&n).Error; err != nil {
		t.Fatalf("count outbox: %v", err)
	}
	if n != 0 {
		t.Errorf("outbox rows after a zero-row update = %d, want 0", n)
	}
}
