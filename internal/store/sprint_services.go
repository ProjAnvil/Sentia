// sprint_services.go：sprint × 微服务推导聚合（物料关联规格 §9.1/§4.8）。
// 一跳关联原则：sprint↔repo 是经 feature 的级联推导，不物化 sprint_repos，
// 本聚合是唯一正式口径，长期保留。
package store

import (
	"sort"

	"sentia/internal/model"
)

// SprintService 微服务聚合行：repo 维度统计本迭代（sprint）交付面。
type SprintService struct {
	RepoID           int64    `json:"repo_id"`
	RepoName         string   `json:"repo_name"`
	FeatureCount     int      `json:"feature_count"`      // 经声明∪推导挂到该 repo 的 feature 数
	FeatureTitles    []string `json:"feature_titles"`     // 对应 feature 标题（按 feature id 稳定排序）
	RequirementCount int      `json:"requirement_count"`  // 条目级挂靠该 repo 的需求条目数（去重）
	ReleaseCount     int      `json:"release_count"`      // P0 口径：挂靠该 repo 的 features 的发布计数
}

// SprintServices 推导 sprint 的微服务清单：sprint 下 features →
// (feature_repos 声明 ∪ requirement_repos 条目挂靠) → repo 去重。
// release_count 为 P0 推导口径（挂靠该 repo 的 features 的 releases 计数），
// P1 releases.repo_id 落地后自动精确（规格 §4.9）。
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

	// 边集：feature→repo（PRD 声明 ∪ 条目推导），去重。
	// 两次查询扫进独立切片再拼接（GORM Scan 会重置目标切片，复用同一切片会丢首批行）。
	type edge struct {
		Feature int64 `gorm:"column:feature_id"`
		Repo    int64 `gorm:"column:repo_id"`
	}
	frEdges := []edge{}
	if err := s.db.Table("feature_repos").Select("feature_id, repo_id").
		Where("feature_id IN ?", fids).Scan(&frEdges).Error; err != nil {
		return nil, err
	}
	rrEdges := []edge{}
	if err := s.db.Table("requirement_repos AS rr").
		Select("q.feature_id, rr.repo_id").
		Joins("JOIN requirements q ON q.id = rr.requirement_id").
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

	// 条目级挂靠数：挂到各 repo 的（sprint 内 feature 的）需求条目数（去重）
	reqRows := []struct {
		RepoID int64 `gorm:"column:repo_id"`
		N      int64 `gorm:"column:n"`
	}{}
	if err := s.db.Table("requirement_repos AS rr").
		Select("rr.repo_id, COUNT(DISTINCT rr.requirement_id) AS n").
		Joins("JOIN requirements q ON q.id = rr.requirement_id").
		Where("q.feature_id IN ?", fids).
		Group("rr.repo_id").Scan(&reqRows).Error; err != nil {
		return nil, err
	}
	reqCount := make(map[int64]int64, len(reqRows))
	for _, r := range reqRows {
		reqCount[r.RepoID] = r.N
	}

	// P0 发布口径：挂靠该 repo 的 features 的 releases 计数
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
		// 按 feature id 升序保证标题顺序稳定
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
