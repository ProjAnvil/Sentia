package kb

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"sentia/internal/model"
	"sentia/internal/store"
)

// KBMaterializedFile is one on-disk output of MaterializeFeature and its
// manifest identity. Path is absolute; SourceTable/RowID name the source row.
type KBMaterializedFile struct {
	SourceTable string `json:"source_table"`
	RowID       int64  `json:"row_id"`
	FeatureID   int64  `json:"feature_id"`
	Path        string `json:"path"`
	SHA256      string `json:"sha256"`
}

type pendingKBFile struct {
	file    KBMaterializedFile
	content string
}

// MaterializeFeature regenerates one feature's KB files from the database.
// Content is compared with the manifest before any write: unchanged files keep
// their mtime (and therefore their index embeddings); files whose source rows
// are gone are deleted from disk and from the manifest.
func MaterializeFeature(st *store.Store, root string, featureID int64) ([]KBMaterializedFile, error) {
	feature, err := st.GetFeature(featureID)
	if err != nil {
		return nil, err
	}
	featureKey := feature.Key
	if featureKey == "" {
		featureKey = fmt.Sprintf("F%04d", featureID)
	}
	featureDir := filepath.Join(root, "features", featureKey)

	prds, err := st.ListPRDDocuments(featureID)
	if err != nil {
		return nil, err
	}
	requirements, err := st.ListRequirements(featureID)
	if err != nil {
		return nil, err
	}
	systems, err := st.ListSystemRequirements(featureID)
	if err != nil {
		return nil, err
	}
	cases, err := st.ListTestCases(featureID, 0)
	if err != nil {
		return nil, err
	}
	releases, err := st.ListReleases(featureID, 0)
	if err != nil {
		return nil, err
	}

	prdRefs := make([]DocRef, 0, len(prds))
	for _, doc := range prds {
		prdRefs = append(prdRefs, DocRef{Key: "PRD " + strconv.FormatInt(doc.ID, 10), Title: doc.OriginalName})
	}
	reqRefs := make([]DocRef, 0, len(requirements))
	for _, req := range requirements {
		reqRefs = append(reqRefs, DocRef{Key: req.Key, Title: req.Title})
	}
	srRefs := make([]DocRef, 0, len(systems))
	srByID := make(map[int64]model.SystemRequirement, len(systems))
	for _, sr := range systems {
		srRefs = append(srRefs, DocRef{Key: sr.Key, Title: sr.Title})
		srByID[sr.ID] = sr
	}

	pending := []pendingKBFile{}
	add := func(rel string, sourceTable string, rowID int64, doc MaterialDocument) {
		pending = append(pending, pendingKBFile{
			file: KBMaterializedFile{
				SourceTable: sourceTable,
				RowID:       rowID,
				FeatureID:   featureID,
				Path:        filepath.Join(root, filepath.FromSlash(rel)),
			},
			content: doc.Render(),
		})
	}

	add("features/"+featureKey+"/feature.md", model.TableAppFlowFeatures, featureID,
		FeatureTemplate(*feature, prdRefs, reqRefs, srRefs))
	for _, doc := range prds {
		add("features/"+featureKey+"/prd/"+strconv.FormatInt(doc.ID, 10)+".md",
			model.TableAppFlowPrds, doc.ID, PRDTemplate(*feature, doc))
	}
	for _, req := range requirements {
		add("features/"+featureKey+"/requirements/"+req.Key+".md",
			model.TableAppFlowRequirements, req.ID, RequirementTemplate(*feature, req))
	}
	for _, sr := range systems {
		add("features/"+featureKey+"/system-requirements/"+sr.Key+".md",
			model.TableAppFlowSystemRequirements, sr.ID,
			SystemRequirementTemplate(*feature, sr, []string{sr.RepoName}, sr.Assignee))
	}
	for _, tc := range cases {
		add("features/"+featureKey+"/testcases/"+tc.Key+".md",
			model.TableAppQualityTestCases, tc.ID, TestCaseTemplate(*feature, tc))
	}
	for _, rel := range releases {
		add("releases/"+rel.Key+".md", model.TableAppFlowReleases, rel.ID, ReleaseTemplate(*feature, rel))
	}

	// Only the latest FINAL version of each SR shard is materialized.
	specs, err := st.ListSpecs(featureID, 0)
	if err != nil {
		return nil, err
	}
	latestSpec := map[int64]store.SpecVersion{}
	for _, spec := range specs {
		if spec.Status != "final" || spec.SystemRequirementID <= 0 {
			continue
		}
		if prev, ok := latestSpec[spec.SystemRequirementID]; !ok || spec.Version > prev.Version {
			latestSpec[spec.SystemRequirementID] = spec
		}
	}
	for srID, spec := range latestSpec {
		sr, ok := srByID[srID]
		if !ok {
			continue
		}
		add("features/"+featureKey+"/specs/"+sr.Key+".md",
			model.TableAppFlowSpecs, srID,
			SpecTemplate(*feature, sr, spec.Version, spec.Content, spec.CreatedAt))
	}

	plans, err := st.ListPlans(featureID)
	if err != nil {
		return nil, err
	}
	latestPlan := map[int64]store.PlanVersion{}
	for _, plan := range plans {
		if plan.Status != "final" || plan.SystemRequirementID <= 0 {
			continue
		}
		if prev, ok := latestPlan[plan.SystemRequirementID]; !ok || plan.Version > prev.Version {
			latestPlan[plan.SystemRequirementID] = plan
		}
	}
	for srID, plan := range latestPlan {
		sr, ok := srByID[srID]
		if !ok {
			continue
		}
		add("features/"+featureKey+"/plans/"+sr.Key+".md",
			model.TableAppFlowPlans, srID,
			PlanTemplate(*feature, sr, int(plan.Version), plan.Content, parseKBTime(plan.CreatedAt, sr.UpdatedAt)))
	}

	if content, err := st.LatestExplorationReport(featureID); err == nil {
		add("features/"+featureKey+"/exploration.md",
			model.TableAppFlowExplorationReports, 0, ExplorationTemplate(*feature, content, feature.UpdatedAt))
	}
	acceptance, acceptanceErr := st.LatestAcceptanceReport(featureID)
	if artifact, err := st.GetFeatureArtifact(featureID, "test_report"); err == nil {
		if acceptance != "" {
			acceptance += "\n\n"
		}
		acceptance += "## Test Report\n\n" + artifact
	}
	if acceptanceErr == nil || acceptance != "" {
		add("features/"+featureKey+"/acceptance.md",
			model.TableAppFlowAcceptanceReports, 0, AcceptanceTemplate(*feature, acceptance, feature.UpdatedAt))
	}

	sort.Slice(pending, func(i, j int) bool { return pending[i].file.Path < pending[j].file.Path })

	var previous []model.KBMaterialized
	if err := st.DB().Where("feature_id = ?", featureID).Find(&previous).Error; err != nil {
		return nil, err
	}
	byPath := make(map[string]model.KBMaterialized, len(previous))
	for _, row := range previous {
		byPath[row.Path] = row
	}

	written := make([]KBMaterializedFile, 0, len(pending))
	keptPaths := make(map[string]bool, len(pending))
	for _, item := range pending {
		sum := sha256.Sum256([]byte(item.content))
		item.file.SHA256 = hex.EncodeToString(sum[:])
		keptPaths[item.file.Path] = true
		if old, ok := byPath[item.file.Path]; ok && old.SHA256 == item.file.SHA256 {
			if _, err := os.Stat(item.file.Path); err == nil {
				written = append(written, item.file)
				continue
			}
		}
		if err := os.MkdirAll(filepath.Dir(item.file.Path), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(item.file.Path, []byte(item.content), 0o644); err != nil {
			return nil, err
		}
		if err := st.DB().Exec(`INSERT INTO app_kb_materialized(table_name, row_id, feature_id, path, sha256)
			VALUES(?,?,?,?,?)
			ON CONFLICT(path) DO UPDATE SET table_name=excluded.table_name, row_id=excluded.row_id,
			  feature_id=excluded.feature_id, sha256=excluded.sha256`,
			item.file.SourceTable, item.file.RowID, item.file.FeatureID, item.file.Path, item.file.SHA256).Error; err != nil {
			return nil, err
		}
		written = append(written, item.file)
	}

	for _, row := range previous {
		if keptPaths[row.Path] {
			continue
		}
		_ = os.Remove(row.Path)
		if err := st.DB().Where("path = ?", row.Path).Delete(&model.KBMaterialized{}).Error; err != nil {
			return nil, err
		}
	}
	// An empty feature folder is not materialized; this also cleans up the
	// folder after its last file was removed from the database.
	if entries, err := os.ReadDir(featureDir); err == nil && len(entries) == 0 {
		_ = os.Remove(featureDir)
	}
	return written, nil
}

func parseKBTime(value string, fallback time.Time) time.Time {
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed
	}
	return fallback
}
