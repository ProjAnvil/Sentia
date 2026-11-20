// sprint_services.go: sprint x microservice derivation aggregate (material-linkage spec §9.1/§4.8).
// One-hop association principle: sprint<->repo is a cascade derivation through features; sprint_repos is never
// materialized — this aggregate is the single official definition and is kept long-term.
package store

import (
	"sort"

	"sentia/internal/model"
)

// SprintService is the microservice aggregate row: repo-dimension delivery stats for the sprint.
type SprintService struct {
	RepoID           int64    `json:"repo_id"`
	RepoName         string   `json:"repo_name"`
	FeatureCount     int      `json:"feature_count"`     // features attached to this repo via declarations UNION derivation
	FeatureTitles    []string `json:"feature_titles"`    // the corresponding feature titles (stable order by feature id)
	RequirementCount int      `json:"requirement_count"` // requirement items attached to this repo at item level (deduped)
	ReleaseCount     int      `json:"release_count"`     // P0 definition: release count of the features attached to this repo
}

// SprintServices derives a sprint's microservice roster: features of the sprint ->
// (feature_repos declarations UNION requirement_repos item attachments) -> repo dedup.
// release_count uses the P0 derivation (releases count of the features attached to
// the repo); it becomes exact automatically once releases.repo_id lands in P1 (spec §4.9).
func (s *Store) SprintServices(sprintID int64) ([]SprintService, error) {
	out := []SprintService{}
	feats, err := s.ListFeaturesBySprint(sprintID)
	if err != nil {
		return nil, err
	}
	if len(feats) == 0 {
		return out, nil
	}
	fids := make([]int64, 0, len(feats))
	titleOf := make(map[int64]string, len(feats))
	for _, f := range feats {
		fids = append(fids, f.ID)
		titleOf[f.ID] = f.Title
	}

	// Edge set: feature->repo (PRD declarations UNION item derivation), deduped.
	// The two queries scan into separate slices then concatenate (GORM Scan resets the target slice; reusing one loses the first batch).
	type edge struct {
		Feature int64 `gorm:"column:feature_id"`
		Repo    int64 `gorm:"column:repo_id"`
	}
	frEdges := []edge{}
	if err := s.db.Table("app_flow_feature_repos").Select("feature_id, repo_id").
		Where("feature_id IN ?", fids).Scan(&frEdges).Error; err != nil {
		return nil, err
	}
	rrEdges := []edge{}
	if err := s.db.Table("app_flow_requirement_repos AS rr").
		Select("q.feature_id, rr.repo_id").
		Joins("JOIN app_flow_requirements q ON q.id = rr.requirement_id").
		Where("q.feature_id IN ?", fids).Scan(&rrEdges).Error; err != nil {
		return nil, err
	}
	edges := append(frEdges, rrEdges...)
	edgeSet := make(map[edge]bool, len(edges))
	featuresOf := map[int64]map[int64]bool{} // repo_id -> feature_id set
	for _, e := range edges {
		if edgeSet[e] {
			continue
		}
		edgeSet[e] = true
		if featuresOf[e.Repo] == nil {
			featuresOf[e.Repo] = map[int64]bool{}
		}
		featuresOf[e.Repo][e.Feature] = true
	}
	if len(featuresOf) == 0 {
		return out, nil
	}

	// Item-level attachment count: (deduped) requirement items of the sprint's features attached to each repo
	reqRows := []struct {
		RepoID int64 `gorm:"column:repo_id"`
		N      int64 `gorm:"column:n"`
	}{}
	if err := s.db.Table("app_flow_requirement_repos AS rr").
		Select("rr.repo_id, COUNT(DISTINCT rr.requirement_id) AS n").
		Joins("JOIN app_flow_requirements q ON q.id = rr.requirement_id").
		Where("q.feature_id IN ?", fids).
		Group("rr.repo_id").Scan(&reqRows).Error; err != nil {
		return nil, err
	}
	reqCount := make(map[int64]int64, len(reqRows))
	for _, r := range reqRows {
		reqCount[r.RepoID] = r.N
	}

	// P0 release definition: releases count of the features attached to this repo
	relRows := []struct {
		FeatureID int64 `gorm:"column:feature_id"`
		N         int64 `gorm:"column:n"`
	}{}
	if err := s.db.Model(&model.Release{}).
		Select("feature_id, COUNT(*) AS n").
		Where("feature_id IN ?", fids).
		Group("feature_id").Scan(&relRows).Error; err != nil {
		return nil, err
	}
	relCount := make(map[int64]int64, len(relRows))
	for _, r := range relRows {
		relCount[r.FeatureID] = r.N
	}

	repoIDs := make([]int64, 0, len(featuresOf))
	for rid := range featuresOf {
		repoIDs = append(repoIDs, rid)
	}
	repos := []model.Repo{}
	if err := s.db.Where("id IN ?", repoIDs).Order("id").Find(&repos).Error; err != nil {
		return nil, err
	}

	for _, rp := range repos {
		fs := featuresOf[rp.ID]
		titles := make([]string, 0, len(fs))
		var releases int64
		// ascending feature id keeps title order stable
		sorted := make([]int64, 0, len(fs))
		for fid := range fs {
			sorted = append(sorted, fid)
		}
		sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
		for _, fid := range sorted {
			titles = append(titles, titleOf[fid])
			releases += relCount[fid]
		}
		out = append(out, SprintService{
			RepoID:           rp.ID,
			RepoName:         rp.Name,
			FeatureCount:     len(fs),
			FeatureTitles:    titles,
			RequirementCount: int(reqCount[rp.ID]),
			ReleaseCount:     int(releases),
		})
	}
	return out, nil
}
