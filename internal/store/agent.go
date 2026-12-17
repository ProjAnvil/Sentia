// Package store: agent execution pipelines / event streams / plugin inventory and spec snapshot sources (SPEC-AE T3).
package store

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"sentia/internal/logx"
	"sentia/internal/model"
)

// pipelineRunningStatuses: active running statuses (aggregatecriteria + pausable states).
var pipelineRunningStatuses = []string{"dispatching", "coding", "testing", "reporting"}

// pipelineTerminalStatuses: terminal statuses (entering writes finished_at; the exclusion set of the Cancel guard).
var pipelineTerminalStatuses = []string{"success", "failed", "cancelled", "rejected"}

// pipelineTerminal reports whether terminal (entering writes finished_at).
func pipelineTerminal(status string) bool {
	for _, st := range pipelineTerminalStatuses {
		if st == status {
			return true
		}
	}
	return false
}

// State-machine guard sentinels (spec 8-P1.2): plain errors so this package
// stays free of errcode imports; server startup binds them to domain codes
// via errcode.RegisterSentinel, and guards wrap them with %w to carry detail.
var (
	// ErrPipelineStateInvalid marks a pipeline conditional-update guard
	// failure (RowsAffected==0 with the row present but in the wrong status).
	ErrPipelineStateInvalid = errors.New("pipeline state mismatch")
	// ErrSpecVersionNotFound marks a missing spec version lookup.
	ErrSpecVersionNotFound = errors.New("spec version not found")
	// ErrSpecNotFinal marks a shard that has no finalized spec to reference.
	ErrSpecNotFinal = errors.New("shard has no finalized spec")
)

// pipelineGuardErr: when a conditional-update guard fails (RowsAffected==0, i.e. missing or wrong state),
// re-read the current state to build an explicit error; under concurrency the UPDATE's WHERE is the final arbiter,
// this read only feeds the error message and takes no part in the guard.
func (s *Store) pipelineGuardErr(id int64, expect string) error {
	p, err := s.GetPipeline(id)
	if err != nil {
		return err // not found (ErrNotFound)
	}
	return fmt.Errorf("pipeline %d status is %s, %s: %w", id, p.Status, expect, ErrPipelineStateInvalid)
}

// DispatchPipeline rechecks the state after repository inspection, under the same lock as review.
func (s *Store) DispatchPipeline(p *model.AgentPipeline, by string, userID int64) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		st := &Store{db: tx}
		f, err := st.GetFeature(p.FeatureID)
		if err != nil {
			return err
		}
		if f.State != "planned" && f.State != "implementing" {
			return fmt.Errorf("feature %s cannot be dispatched: %w", f.State, ErrFeatureStateInvalid)
		}
		if err := st.CreatePipeline(p); err != nil {
			return err
		}
		return advanceFeatureTx(tx, p.FeatureID, "implementing", by, userID)
	})
}

// CreatePipeline creates a pipeline and writes its task row together (P0: one task per pipeline), in a transaction.
func (s *Store) CreatePipeline(p *model.AgentPipeline) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if p.Status == "" {
			p.Status = "queued"
		}
		if p.Stage == "" {
			p.Stage = "dispatching"
		}
		p.CreatedAt = Now()
		if err := tx.Create(p).Error; err != nil {
			return err
		}
		if p.RepoID <= 0 {
			return nil
		}
		return tx.Create(&model.AgentPipelineTask{
			PipelineID: p.ID, RepoID: p.RepoID, SystemRequirementID: p.SystemRequirementID,
			BranchName: p.BranchName, DispatchStatus: "pending",
		}).Error
	})
}

// GetPipeline fetches a pipeline by id.
func (s *Store) GetPipeline(id int64) (*model.AgentPipeline, error) {
	var p model.AgentPipeline
	if err := s.db.First(&p, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	s.fillPipelineRepoNames([]*model.AgentPipeline{&p})
	return &p, nil
}

// fillPipelineRepoNames backfills the RepoName computed column in bulk (live lookup of repos.name: renames
// propagate instantly to every display; site-wide attachments render as repo.name by default).
func (s *Store) fillPipelineRepoNames(list []*model.AgentPipeline) {
	ids := map[int64]bool{}
	for _, p := range list {
		if p.RepoID > 0 {
			ids[p.RepoID] = true
		}
	}
	if len(ids) == 0 {
		return
	}
	keys := make([]int64, 0, len(ids))
	for id := range ids {
		keys = append(keys, id)
	}
	names := []struct {
		ID   int64
		Name string
	}{}
	if err := s.db.Table("app_material_repos").Select("id, name").Where("id IN ?", keys).Scan(&names).Error; err != nil {
		return
	}
	byID := map[int64]string{}
	for _, n := range names {
		byID[n.ID] = n.Name
	}
	for _, p := range list {
		p.RepoName = byID[p.RepoID]
	}
}

// fillPipelineEntityTitles backfills the FeatureTitle/FeatureKey/SRTitle/SRKey computed
// columns in bulk (implementation runs list, 2026-11-22): two live lookups, one per
// referenced entity; sr columns stay empty on the legacy feature-level path (id 0).
func (s *Store) fillPipelineEntityTitles(list []*model.AgentPipeline) {
	fIDs, srIDs := map[int64]bool{}, map[int64]bool{}
	for _, p := range list {
		if p.FeatureID > 0 {
			fIDs[p.FeatureID] = true
		}
		if p.SystemRequirementID > 0 {
			srIDs[p.SystemRequirementID] = true
		}
	}
	type row struct {
		ID    int64
		Key   string
		Title string
	}
	if len(fIDs) > 0 {
		rows := []row{}
		ids := keysOf(fIDs)
		if err := s.db.Table(model.TableAppFlowFeatures).Select("id, key, title").Where("id IN ?", ids).Scan(&rows).Error; err == nil {
			byID := map[int64]row{}
			for _, r := range rows {
				byID[r.ID] = r
			}
			for _, p := range list {
				if r, ok := byID[p.FeatureID]; ok {
					p.FeatureTitle, p.FeatureKey = r.Title, r.Key
				}
			}
		}
	}
	if len(srIDs) > 0 {
		rows := []row{}
		ids := keysOf(srIDs)
		if err := s.db.Table(model.TableAppFlowSystemRequirements).Select("id, key, title").Where("id IN ?", ids).Scan(&rows).Error; err == nil {
			byID := map[int64]row{}
			for _, r := range rows {
				byID[r.ID] = r
			}
			for _, p := range list {
				if r, ok := byID[p.SystemRequirementID]; ok {
					p.SRTitle, p.SRKey = r.Title, r.Key
				}
			}
		}
	}
}

func keysOf(m map[int64]bool) []int64 {
	out := make([]int64, 0, len(m))
	for id := range m {
		out = append(out, id)
	}
	return out
}

// ListPipelines lists pipelines id-descending; limit<=0 defaults to 100, >500 clamps to 500;
// projectID>0 filters by project via a feature join (spec §4.1: 0/absent = all).
func (s *Store) ListPipelines(limit int, projectID int64) ([]model.AgentPipeline, error) {
	if limit <= 0 {
		limit = 100
	} else if limit > 500 {
		limit = 500
	}
	q := s.db.Order("id DESC").Limit(limit)
	if projectID > 0 {
		q = q.Where("feature_id IN (?)",
			s.db.Model(&model.Feature{}).Select("id").Where("project_id = ?", projectID))
	}
	out := []model.AgentPipeline{}
	if err := q.Find(&out).Error; err != nil {
		return out, err
	}
	ptrs := make([]*model.AgentPipeline, len(out))
	for i := range out {
		ptrs[i] = &out[i]
	}
	s.fillPipelineRepoNames(ptrs)
	s.fillPipelineEntityTitles(ptrs)
	return out, nil
}

// TerminalPipelineIDsBefore lists ids of TERMINAL pipelines finished before cutoff
// (worktree-retention sweep, 2026-11-22); ascending id, capped at limit.
func (s *Store) TerminalPipelineIDsBefore(cutoff time.Time, limit int) ([]int64, error) {
	if limit <= 0 {
		limit = 100
	}
	ids := []int64{}
	err := s.db.Model(&model.AgentPipeline{}).
		Where("status IN ? AND finished_at < ?", pipelineTerminalStatuses, cutoff).
		Order("id").Limit(limit).Pluck("id", &ids).Error
	return ids, err
}

// PipelineSummaries: kanban aggregates — running (dispatching/coding/testing/reporting),
// awaiting review, failed today, finished today. "Today" is the UTC day (same source as Now()), based on finished_at.
func (s *Store) PipelineSummaries() (running, waitingReview, failedToday, doneToday int64, err error) {
	if err = s.db.Model(&model.AgentPipeline{}).
		Where("status IN ?", pipelineRunningStatuses).Count(&running).Error; err != nil {
		return
	}
	if err = s.db.Model(&model.AgentPipeline{}).
		Where("status = ?", "waiting_review").Count(&waitingReview).Error; err != nil {
		return
	}
	day := Now().Format("2006-01-02")
	if err = s.db.Model(&model.AgentPipeline{}).
		Where("status = ? AND date(finished_at) = ?", "failed", day).Count(&failedToday).Error; err != nil {
		return
	}
	err = s.db.Model(&model.AgentPipeline{}).
		Where("status = ? AND date(finished_at) = ?", "success", day).Count(&doneToday).Error
	return
}

// ClaimPipeline atomically claims one queued pipeline: a single conditional UPDATE (subquery picks the queue head)
// sets dispatching + started_at/heartbeat_at, wrapped in a transaction for SQLite concurrency safety;
// no candidate (0 rows affected) returns (nil, nil).
// P0 single executor: runnerID is not persisted yet (the entity has no runner field; multi-executor routing is P1, SPEC-AE §4.1),
// kept only as a signature placeholder.
func (s *Store) ClaimPipeline(runnerID string) (*model.AgentPipeline, error) {
	var claimed model.AgentPipeline
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var id int64
		if err := tx.Raw(`UPDATE app_agent_pipelines
			SET status='dispatching', stage='dispatching', started_at=?, heartbeat_at=?
			WHERE id = (SELECT id FROM app_agent_pipelines WHERE status='queued' ORDER BY id LIMIT 1)
			RETURNING id`, Now(), Now()).Scan(&id).Error; err != nil {
			return err
		}
		if id == 0 {
			return nil // no candidate
		}
		return tx.First(&claimed, id).Error
	})
	if err != nil {
		return nil, err
	}
	if claimed.ID == 0 {
		return nil, nil
	}
	return &claimed, nil
}

// UpdatePipelineStatus updates status/stage/error; empty-string fields are not overwritten; entering a terminal status writes finished_at.
func (s *Store) UpdatePipelineStatus(id int64, status, stage, errMsg string) error {
	updates := map[string]any{}
	if status != "" {
		updates["status"] = status
	}
	if stage != "" {
		updates["stage"] = stage
	}
	if errMsg != "" {
		updates["error"] = errMsg
	}
	if pipelineTerminal(status) {
		updates["finished_at"] = Now()
	}
	if len(updates) == 0 {
		return nil
	}
	return s.db.Model(&model.AgentPipeline{}).Where("id = ?", id).Updates(updates).Error
}

// SetPipelineSession records the CLI session id (used by pause/resume restoration).
func (s *Store) SetPipelineSession(id int64, sessionID string) error {
	return s.db.Model(&model.AgentPipeline{}).Where("id = ?", id).
		Update("session_id", sessionID).Error
}

// TouchPipelineHeartbeat refreshes the heartbeat time (the runner side moves a 90s-silent pipeline to paused).
func (s *Store) TouchPipelineHeartbeat(id int64) error {
	return s.db.Model(&model.AgentPipeline{}).Where("id = ?", id).
		Update("heartbeat_at", Now()).Error
}

// StalePausePipelines: heartbeat-timeout self-healing — running (dispatching/coding/testing/
// reporting) pipelines whose heartbeat_at is older than olderThan are bulk-moved to paused (after a runner
// crash nobody owns them — resume/retry guards only accept paused|failed; without this sweep they would stay
// stuck running forever). Rows with a zero heartbeat_at (legacy data / never started) are excluded. Returns affected
// row count; errors are only logged — callers are piggyback sweeps on list/detail endpoints and never block the read path.
func (s *Store) StalePausePipelines(olderThan time.Time) int64 {
	res := s.db.Model(&model.AgentPipeline{}).
		Where("status IN ?", pipelineRunningStatuses).
		Where("heartbeat_at IS NOT NULL AND heartbeat_at != ?", time.Time{}).
		Where("heartbeat_at < ?", olderThan.UTC()).
		Updates(map[string]any{"status": "paused"})
	if res.Error != nil {
		logx.Component(logx.ComponentStore).Error(fmt.Sprintf("[store] StalePausePipelines(olderThan=%s): %v", olderThan.Format(time.RFC3339), res.Error))
		return 0
	}
	return res.RowsAffected
}

// HasActivePipelineForRepo: per-repo mutual exclusion (SPEC-AE §4.1 "at most one running pipeline per repo at a
// time"): returns the (latest) queued/running pipeline on that repo,
// nil when no conflict; excludeID excludes self (0 = no exclusion). paused does not count — a user-paused
// session is not "running"; resume goes through the original pipeline.
func (s *Store) HasActivePipelineForRepo(repoID, excludeID int64) (*model.AgentPipeline, error) {
	q := s.db.Where("repo_id = ? AND status IN ?", repoID,
		append([]string{"queued"}, pipelineRunningStatuses...))
	if excludeID > 0 {
		q = q.Where("id != ?", excludeID)
	}
	var p model.AgentPipeline
	err := q.Order("id DESC").First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// SavePipelineResult backfills the test report / diff stats and records that a
// remote push awaits the human review gate. The runner never pushes before approval.
func (s *Store) SavePipelineResult(id int64, testReport, diffStat string, pushPending bool) error {
	return s.db.Model(&model.AgentPipeline{}).Where("id = ?", id).
		Updates(map[string]any{
			"test_report": testReport, "diff_stat": diffStat,
			"pushed": false, "push_pending": pushPending,
		}).Error
}

// MarkPipelinePushed records the post-approval remote push.
func (s *Store) MarkPipelinePushed(id int64) error {
	return s.db.Model(&model.AgentPipeline{}).Where("id = ?", id).
		Updates(map[string]any{"pushed": true, "push_pending": false}).Error
}

// ReviewPipeline: manual review — only waiting_review is reviewable (set beforehand by the runner);
// approve -> success, reject -> rejected; writes review_comment/review_by/finished_at.
// Pre-checks are folded into the UPDATE's WHERE (atomic conditional update; a concurrent state change cannot slip past validation).
func (s *Store) ReviewPipeline(id int64, approve bool, comment, by string) error {
	status := "rejected"
	if approve {
		status = "success"
	}
	res := s.db.Model(&model.AgentPipeline{}).
		Where("id = ? AND status = ?", id, "waiting_review").
		Updates(map[string]any{
			"status": status, "review_comment": comment, "review_by": by, "finished_at": Now(),
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return s.pipelineGuardErr(id, "only waiting_review can be reviewed")
	}
	return nil
}

// ReviewPipelineDelivery commits the verdict and any resulting feature transition together.
func (s *Store) ReviewPipelineDelivery(id int64, approve bool, comment, by string, userID int64) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		st := &Store{db: tx}
		if err := st.ReviewPipeline(id, approve, comment, by); err != nil {
			return err
		}
		if !approve {
			return nil
		}
		var p model.AgentPipeline
		if err := tx.Select("feature_id").First(&p, id).Error; err != nil {
			return err
		}
		return advanceAfterDelivery(tx, p.FeatureID, by, userID)
	})
}

// PausePipeline: only running (dispatching/coding/testing/reporting) pipelines may pause;
// the pre-check is folded into the UPDATE's WHERE (atomic conditional update).
func (s *Store) PausePipeline(id int64) error {
	res := s.db.Model(&model.AgentPipeline{}).
		Where("id = ? AND status IN ?", id, pipelineRunningStatuses).
		Updates(map[string]any{"status": "paused"})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return s.pipelineGuardErr(id, "only running (dispatching/coding/testing/reporting) can be paused")
	}
	return nil
}

// ResumePipelineToQueued: resume/retry — paused->queued (session_id preserved, the CLI session
// continues) or failed->queued (a retry is a fresh execution; session_id cleared, the failed session is not restored);
// pre-checks are folded into each UPDATE's WHERE (atomic conditional updates); the two branch state sets are disjoint and run
// sequentially with no race window.
func (s *Store) ResumePipelineToQueued(id int64) error {
	res := s.db.Model(&model.AgentPipeline{}).
		Where("id = ? AND status = ?", id, "paused").
		Updates(map[string]any{"status": "queued", "stage": "dispatching"})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 {
		return nil
	}
	res = s.db.Model(&model.AgentPipeline{}).
		Where("id = ? AND status = ?", id, "failed").
		Updates(map[string]any{
			"status": "queued", "stage": "dispatching", "session_id": "",
			// Clear residue of the last failure: error reset to empty (map update writes the zero value);
			// finished_at back to NULL (date(finished_at) returns NULL for NULL,
			// no longer matching the failed_today date filter — compatible with the querycriteria).
			"error": "", "finished_at": gorm.Expr("NULL"),
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return s.pipelineGuardErr(id, "only paused/failed can be resumed or retried")
	}
	return nil
}

// CancelPipeline: terminate — non-terminal->cancelled (irrecoverable) + finished_at;
// the pre-check is folded into the UPDATE's WHERE (atomic conditional update).
func (s *Store) CancelPipeline(id int64) error {
	res := s.db.Model(&model.AgentPipeline{}).
		Where("id = ? AND status NOT IN ?", id, pipelineTerminalStatuses).
		Updates(map[string]any{"status": "cancelled", "finished_at": Now()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return s.pipelineGuardErr(id, "terminal status, cannot cancel")
	}
	return nil
}

// AppendEvent appends a pipeline event: within the same transaction, take max(seq)+1 inside the pipeline then insert;
// uniqueness is backstopped by the composite unique index idx_pipeline_seq.
func (s *Store) AppendEvent(pipelineID int64, channel, payload string) (int64, error) {
	var seq int64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var maxSeq int64
		if err := tx.Model(&model.AgentPipelineEvent{}).
			Where("pipeline_id = ?", pipelineID).
			Select("COALESCE(MAX(seq), 0)").Scan(&maxSeq).Error; err != nil {
			return err
		}
		seq = maxSeq + 1
		return tx.Create(&model.AgentPipelineEvent{
			PipelineID: pipelineID, Seq: seq, Channel: channel,
			Payload: payload, CreatedAt: Now(),
		}).Error
	})
	return seq, err
}

// ListEventsAfter fetches events of a pipeline with seq greater than afterSeq (ascending); limit>0 caps the count.
func (s *Store) ListEventsAfter(pipelineID, afterSeq int64, limit int) ([]model.AgentPipelineEvent, error) {
	q := s.db.Where("pipeline_id = ? AND seq > ?", pipelineID, afterSeq).Order("seq")
	if limit > 0 {
		q = q.Limit(limit)
	}
	out := []model.AgentPipelineEvent{}
	return out, q.Find(&out).Error
}

// ---------- Plugins (E-5: marketplace-source whitelist + versioned pin inventory) ----------

// ListRegistries: all plugin-registry entries.
func (s *Store) ListRegistries() ([]model.PluginRegistry, error) {
	out := []model.PluginRegistry{}
	return out, s.db.Order("id DESC").Find(&out).Error
}

// UpdateRegistrySync persists the outcome of a background catalog fetch. An
// empty catalogJSON leaves the previous catalog in place, so a failed refresh
// never wipes a market the user could browse before.
func (s *Store) UpdateRegistrySync(id int64, status, errMsg, catalogJSON string, fetchedAt *time.Time) error {
	fields := map[string]any{"status": status, "error_message": errMsg}
	if catalogJSON != "" {
		fields["catalog_json"] = catalogJSON
	}
	if fetchedAt != nil {
		fields["catalog_fetched_at"] = fetchedAt
	}
	return s.db.Model(&model.PluginRegistry{}).Where("id = ?", id).Updates(fields).Error
}

// FindRegistryByName locates a registry row by name (nil, ErrNotFound-shaped when missing).
func (s *Store) FindRegistryByName(name string) (*model.PluginRegistry, error) {
	var r model.PluginRegistry
	if err := s.db.Where("name = ?", name).First(&r).Error; err != nil {
		return nil, err
	}
	return &r, nil
}

// CreateRegistry registers a plugin source.
func (s *Store) CreateRegistry(r *model.PluginRegistry) error {
	r.CreatedAt = Now()
	return s.db.Create(r).Error
}

// DeleteRegistry removes a plugin-source registration.
func (s *Store) DeleteRegistry(id int64) error {
	return s.db.Delete(&model.PluginRegistry{}, id).Error
}

// ListPlugins: all installed plugins (including disabled; for the configuration console).
func (s *Store) ListPlugins() ([]model.PluginItem, error) {
	out := []model.PluginItem{}
	return out, s.db.Order("id DESC").Find(&out).Error
}

// ListPluginsPage serves the paginated inventory. q narrows by name or source
// type; total counts the filtered set, independent of the page window.
func (s *Store) ListPluginsPage(q string, page, size int) ([]model.PluginItem, int64, error) {
	pq := PageQuery{Page: page, Size: size}.Normalize()
	query := s.db.Model(&model.PluginItem{})
	if q = strings.TrimSpace(q); q != "" {
		like := "%" + likeEscape(q) + "%"
		query = query.Where("name LIKE ? ESCAPE '\\' OR source_type LIKE ? ESCAPE '\\'", like, like)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	out := []model.PluginItem{}
	err := query.Order("id DESC").Limit(pq.Size).Offset(pq.Offset()).Find(&out).Error
	return out, total, err
}

// ListPluginSummaries returns the compact projection used to badge marketplace
// entries. Hundreds of installed plugins cost only three short columns here.
func (s *Store) ListPluginSummaries() ([]model.PluginSummary, error) {
	out := []model.PluginSummary{}
	err := s.db.Model(&model.PluginItem{}).Select("name", "version", "status").Order("name").Find(&out).Error
	return out, err
}

// MarkPluginJob updates a plugin row owned by a background install. rev is
// only written when resolved, so a failed attempt keeps the original pin.
func (s *Store) MarkPluginJob(id int64, status, errMsg, rev string, enabled bool) error {
	fields := map[string]any{
		"status": status, "error_message": errMsg, "enabled": enabled, "updated_at": Now(),
	}
	if rev != "" {
		fields["rev"] = rev
	}
	return s.db.Model(&model.PluginItem{}).Where("id = ?", id).Updates(fields).Error
}

// GetPlugin fetches a plugin inventory item by id; ErrNotFound when missing.
func (s *Store) GetPlugin(id int64) (*model.PluginItem, error) {
	var p model.PluginItem
	if err := s.db.First(&p, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

// GetPluginByName fetches an inventory item by plugin name (idempotent install locating, samecriteria as UpsertPlugin);
// ErrNotFound when missing.
func (s *Store) GetPluginByName(name string) (*model.PluginItem, error) {
	var p model.PluginItem
	if err := s.db.Where("name = ?", name).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

// UpsertPlugin idempotently writes a plugin inventory item: by primary key when an ID is present, otherwise located by name; update if it exists, create otherwise.
func (s *Store) UpsertPlugin(p *model.PluginItem) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&model.PluginItem{})
		if p.ID > 0 {
			q = q.Where("id = ?", p.ID)
		} else {
			q = q.Where("name = ?", p.Name)
		}
		var existing model.PluginItem
		err := q.First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			p.CreatedAt = Now()
			p.UpdatedAt = Now()
			return tx.Create(p).Error
		}
		if err != nil {
			return err
		}
		p.ID = existing.ID
		p.CreatedAt = existing.CreatedAt
		p.UpdatedAt = Now()
		return tx.Save(p).Error
	})
}

// TogglePlugin enables/disables a plugin.
func (s *Store) TogglePlugin(id int64, enabled bool) error {
	return s.db.Model(&model.PluginItem{}).Where("id = ?", id).
		Updates(map[string]any{"enabled": enabled, "updated_at": Now()}).Error
}

// DeletePlugin uninstalls a plugin.
func (s *Store) DeletePlugin(id int64) error {
	return s.db.Delete(&model.PluginItem{}, id).Error
}

// EnabledPlugins: enabled plugins (the assembly manifest for the agent runtime).
// A queued/failed plugin is never enabled by the API, but the explicit status
// guard keeps a half-installed row out of an agent snapshot.
func (s *Store) EnabledPlugins() ([]model.PluginItem, error) {
	out := []model.PluginItem{}
	return out, s.db.Where("enabled = ? AND status IN ?", true,
		[]string{model.PluginStatusReady, ""}).Order("id").Find(&out).Error
}

// ---------- spec/plan snapshot sources (raw tables) ----------

// GetSpecVersion fetches the spec text and status by version (for finalizing snapshots at dispatch).
// systemRequirementID>0 fetches that shard's version (versions increment per shard, so shards of one feature
// share numbers — the shard dimension is required for locating); 0 takes the legacy NULL group (existing databases unchanged).
// The latest plan snapshot reuses the existing LatestPlan (entities.go).
func (s *Store) GetSpecVersion(featureID, systemRequirementID int64, version int) (content string, status string, err error) {
	var row struct {
		Content string
		Status  string
	}
	q := s.db.Table("app_flow_specs").Select("content, status").
		Where("feature_id = ? AND version = ?", featureID, version)
	if systemRequirementID > 0 {
		q = q.Where("system_requirement_id = ?", systemRequirementID)
	} else {
		q = q.Where("system_requirement_id IS NULL")
	}
	err = q.Limit(1).Scan(&row).Error
	if err != nil {
		return "", "", err
	}
	if row.Content == "" {
		return "", "", ErrSpecVersionNotFound
	}
	return row.Content, row.Status, nil
}

// LatestFinalSpecShard fetches a system-requirement shard's latest finalized spec (for pipeline shard references;
// spec §9.4 g: AgentPipeline snapshots reference the finalized shard of a system requirement under that repo).
// Errors when no finalized shard exists (guide through the B4 gate first).
func (s *Store) LatestFinalSpecShard(featureID, systemRequirementID int64) (content string, version int, err error) {
	var row struct {
		Content string
		Version int
	}
	err = s.db.Table("app_flow_specs").Select("content, version").
		Where("feature_id = ? AND system_requirement_id = ? AND status = 'final'", featureID, systemRequirementID).
		Order("version DESC").Limit(1).Scan(&row).Error
	if err != nil {
		return "", 0, err
	}
	if row.Version == 0 {
		return "", 0, ErrSpecNotFinal
	}
	return row.Content, row.Version, nil
}

// ---------- Feature artifacts (T9 backfill: key-value artifacts such as test reports) ----------

// GetFeatureArtifact reads a feature-level artifact; a missing key returns ErrNotFound.
func (s *Store) GetFeatureArtifact(featureID int64, key string) (string, error) {
	var content string
	err := s.DB().Table("app_flow_artifacts").Select("content").
		Where("feature_id = ? AND key = ?", featureID, key).Scan(&content).Error
	if err != nil {
		return "", err
	}
	if content == "" {
		return "", ErrNotFound
	}
	return content, nil
}

// SetFeatureArtifact writes a feature-level artifact (key-value, e.g. test_report):
// same (feature_id, key) overwrites (idempotent). The table is raw and hand-created
// (store.go rawTables, same pattern as specs).
func (s *Store) SetFeatureArtifact(featureID int64, key, content string) error {
	return s.inKBTx(func(tx *gorm.DB) error {
		res := tx.Exec(`INSERT INTO app_flow_artifacts(feature_id, key, content, updated_at)
			VALUES(?,?,?,?)
			ON CONFLICT(feature_id, key) DO UPDATE SET content=excluded.content, updated_at=excluded.updated_at`,
			featureID, key, content, Now())
		return recordKBChangeForResult(tx, res, "artifact", featureID, featureID, featureProjectID(tx, featureID))
	})
}
