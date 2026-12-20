// supervision.go: store queries backing the human supervision inbox. Each query is
// project-scoped at the SQL layer (ids + all, same shape as scopeProjectList); the
// handler adds the per-item action check that the decision endpoint enforces.
package store

import (
	"time"

	"sentia/internal/model"
)

// PendingPipelineReview is one coding delivery waiting for the human review gate.
type PendingPipelineReview struct {
	PipelineID   int64     `json:"pipeline_id"`
	PipelineKey  string    `json:"pipeline_key"`
	FeatureID    int64     `json:"feature_id"`
	FeatureKey   string    `json:"feature_key"`
	FeatureTitle string    `json:"feature_title"`
	ProjectID    int64     `json:"project_id"`
	ProjectKey   string    `json:"project_key"`
	CreatedBy    string    `json:"created_by"`
	CreatedAt    time.Time `json:"created_at"`
}

// ListPendingPipelineReviewsScoped returns pipelines in waiting_review, oldest first.
// all=true keeps the org-wide view; otherwise projectIDs narrows to the caller's scope.
func (s *Store) ListPendingPipelineReviewsScoped(projectIDs []int64, all bool) ([]PendingPipelineReview, error) {
	out := []PendingPipelineReview{}
	if !all && len(projectIDs) == 0 {
		return out, nil
	}
	q := s.db.Table(model.TableAppAgentPipelines+" AS p").
		Select("p.id AS pipeline_id, p.key AS pipeline_key, p.feature_id, f.key AS feature_key, " +
			"f.title AS feature_title, f.project_id, COALESCE(pr.key, '') AS project_key, p.created_by, p.created_at").
		Joins("JOIN "+model.TableAppFlowFeatures+" f ON f.id = p.feature_id").
		Joins("LEFT JOIN "+model.TableAppOrgProjects+" pr ON pr.id = f.project_id").
		Where("p.status = ?", "waiting_review").
		Order("p.created_at ASC, p.id ASC")
	if !all {
		q = q.Where("f.project_id IN ?", projectIDs)
	}
	if err := q.Scan(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// PendingDesignReview is the current version of a design that still waits for human
// confirmation. Source stays factual ("ai"/"human") for audit; it is not a status.
type PendingDesignReview struct {
	RegistryDesignID string    `json:"registry_design_id"`
	Kind             string    `json:"kind"`
	DesignID         string    `json:"design_id"`
	Title            string    `json:"title"`
	Version          int       `json:"version"`
	Status           string    `json:"status"`
	Source           string    `json:"source"`
	RepoID           int64     `json:"repo_id"`
	ProjectID        int64     `json:"project_id"`
	ProjectKey       string    `json:"project_key"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// ListPendingDesignReviewsScoped returns current design versions in draft or in_review.
// Designs without a project dimension (API designs) are only returned for all=true.
func (s *Store) ListPendingDesignReviewsScoped(projectIDs []int64, all bool) ([]PendingDesignReview, error) {
	if err := s.EnsureDesignVersions(); err != nil {
		return nil, err
	}
	out := []PendingDesignReview{}
	if !all && len(projectIDs) == 0 {
		return out, nil
	}
	var vs []model.DesignVersion
	if err := s.db.Where("is_current = ? AND status IN ?", true, []string{DesignStatusDraft, DesignStatusInReview}).
		Order("updated_at ASC, id ASC").Find(&vs).Error; err != nil {
		return nil, err
	}
	projectKeys := map[int64]string{}
	for _, v := range vs {
		title, rid := s.designVersionTitle(v.Kind, v.RefID)
		pid := int64(0)
		if rid > 0 {
			if r, err := s.GetRepo(rid); err == nil {
				pid = r.ProjectID
			}
		}
		if !all {
			inScope := false
			for _, id := range projectIDs {
				if id == pid {
					inScope = true
					break
				}
			}
			if !inScope {
				continue
			}
		}
		pkey, ok := projectKeys[pid]
		if !ok {
			if pid > 0 {
				if p, err := s.GetProject(pid); err == nil {
					pkey = p.Key
				}
			}
			projectKeys[pid] = pkey
		}
		out = append(out, PendingDesignReview{
			RegistryDesignID: registryDesignID(s.db, v.Kind, v.RefID),
			Kind:             v.Kind,
			DesignID:         v.DesignID,
			Title:            title,
			Version:          v.Version,
			Status:           v.Status,
			Source:           v.Source,
			RepoID:           rid,
			ProjectID:        pid,
			ProjectKey:       pkey,
			UpdatedAt:        v.UpdatedAt,
		})
	}
	return out, nil
}
