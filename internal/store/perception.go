// Package store: AI perception queue (Task 8) — enqueueing onto the perception_tasks table
// (re-entry guard), single-statement atomic claim, and terminal-state finalization. Independent of agent_pipelines
// (spec: the perception queue and execution pipelines never touch each other). The consumer goroutine lives in internal/perception.
// Task 11 adds batch orchestration on top: multi-repo batch enqueueing with append-retry and the
// aggregated BatchView (per-repo status + strictly attributed draft ids).
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"sentia/internal/model"
)

// ErrPerceptionRunning: a queued/running perception task already exists for the repo (re-entry guard);
// the server layer maps it to 409.
var ErrPerceptionRunning = errors.New("store: perception already queued or running for this repo")

// Perception task statuses (values of model.PerceptionTask.Status).
const (
	perceptionStatusQueued  = "queued"
	perceptionStatusRunning = "running"
	perceptionStatusDone    = "done"
	perceptionStatusFailed  = "failed"
)

// EnqueuePerception enqueues one perception task; kinds stored comma-joined. A queued/running row
// for the same repo -> ErrPerceptionRunning. The re-entry guard is a single-statement
// INSERT..WHERE NOT EXISTS (atomic under SQLite's single writer; no check-then-insert
// race window); no new row (empty RETURNING) means the guard hit.
func (s *Store) EnqueuePerception(repoID int64, kinds []string) (int64, error) {
	if repoID <= 0 {
		return 0, fmt.Errorf("store: repoID must be positive, got %d", repoID)
	}
	if len(kinds) == 0 {
		return 0, errors.New("store: kinds must not be empty")
	}
	for _, k := range kinds {
		if _, err := DesignKind(k).table(); err != nil {
			return 0, fmt.Errorf("store: unknown perception kind %q", k)
		}
	}
	var id int64
	err := s.db.Raw(`INSERT INTO app_material_perception_tasks (repo_id, kinds, status, created_at)
		SELECT ?, ?, ?, ?
		WHERE NOT EXISTS (
			SELECT 1 FROM app_material_perception_tasks
			WHERE repo_id = ? AND status IN (?, ?))
		RETURNING id`,
		repoID, strings.Join(kinds, ","), perceptionStatusQueued, Now(),
		repoID, perceptionStatusQueued, perceptionStatusRunning).Scan(&id).Error
	if err != nil {
		return 0, err
	}
	if id == 0 {
		return 0, ErrPerceptionRunning
	}
	return id, nil
}

// ClaimNextPerception atomically claims one queued perception task: a single-statement conditional
// UPDATE (subquery picks the queue head) sets running + started_at, wrapped in a transaction for
// SQLite concurrency safety (isomorphic to ClaimPipeline but a separate table with no runner
// dimension — single consumer in v1); no candidate (0 rows affected) returns (nil, nil).
func (s *Store) ClaimNextPerception() (*model.PerceptionTask, error) {
	var claimed model.PerceptionTask
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var id int64
		if err := tx.Raw(`UPDATE app_material_perception_tasks
			SET status='running', started_at=?
			WHERE id = (SELECT id FROM app_material_perception_tasks WHERE status='queued' ORDER BY id LIMIT 1)
			RETURNING id`, Now()).Scan(&id).Error; err != nil {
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

// FinishPerception finalizes: err != nil -> failed (result carries the error), otherwise done
// (result carries the summary); finished_at written together.
func (s *Store) FinishPerception(id int64, result string, failed bool) error {
	status := perceptionStatusDone
	if failed {
		status = perceptionStatusFailed
	}
	return s.db.Model(&model.PerceptionTask{}).Where("id = ?", id).
		Updates(map[string]any{
			"status": status, "result": result, "finished_at": Now(),
		}).Error
}

// FailStalePerceptions startup sweep (crash recovery): all queued/running tasks are set to failed
// (result fixed to "interrupted by process restart", finished_at=Now). After a hard crash, running rows
// never finalize and EnqueuePerception's re-entry-guard NOT EXISTS would 409 that repo forever —
// server.Run calls this before StartConsumer. Returns affected rows (0 = no residue, idempotent).
func (s *Store) FailStalePerceptions() (int64, error) {
	res := s.db.Model(&model.PerceptionTask{}).
		Where("status IN ?", []string{perceptionStatusQueued, perceptionStatusRunning}).
		Updates(map[string]any{
			"status":      perceptionStatusFailed,
			"result":      "进程重启中断",
			"finished_at": Now(),
		})
	return res.RowsAffected, res.Error
}

// LatestPerception returns the repo's most recent perception task (first row id-descending);
// ErrNotFound when none. For Task 10 UI polling (routes belong to Task 9).
func (s *Store) LatestPerception(repoID int64) (*model.PerceptionTask, error) {
	var t model.PerceptionTask
	if err := s.db.Where("repo_id = ?", repoID).Order("id DESC").First(&t).Error; err != nil {
		return nil, err
	}
	return &t, nil
}

// ---------- Task 11: batch orchestration ----------

// SkipReasonRunning: the re-entry-guard skip reason — a queued/running row already exists for the
// repo. (The server layer adds "forbidden" for RBAC-denied repos before reaching the store.)
const SkipReasonRunning = "running"

// Batch-state literals of PerceptionBatchView.State.
const (
	BatchStateRunning       = "running"        // members still queued/running, nothing failed
	BatchStateDone          = "done"           // every member terminal and successful
	BatchStatePartialFailed = "partial_failed" // at least one failed member (mixed or all-failed)
)

// SkipReason: one repo excluded from a perception batch, with a machine-readable reason.
type SkipReason struct {
	RepoID int64  `json:"repo_id"`
	Reason string `json:"reason"`
}

// PerceptionRepoView: one repo's aggregated slice of a batch — the latest task drives Status/TaskID/
// StartedAt/FinishedAt/Error, while Drafts/DraftIDs aggregate the drafts attributed by EVERY task of
// that repo in the batch (append-retry keeps first-run drafts visible).
type PerceptionRepoView struct {
	RepoID     int64              `json:"repo_id"`
	Name       string             `json:"name"`
	Status     string             `json:"status"`
	TaskID     int64              `json:"task_id"`
	Drafts     map[string]int     `json:"drafts"`
	DraftIDs   map[string][]int64 `json:"draft_ids"`
	StartedAt  time.Time          `json:"started_at"`
	FinishedAt time.Time          `json:"finished_at"`
	Error      string             `json:"error"`
}

// PerceptionBatchView: the aggregated batch projection for UI polling (GET /api/perception/batch/:id,
// Task 12). Total counts DISTINCT repos (append-retry adds task rows, never inflates the total);
// ByState counts repos by their latest task's status.
type PerceptionBatchView struct {
	State   string               `json:"state"` // running|done|partial_failed
	Total   int                  `json:"total"`
	ByState map[string]int       `json:"by_state"`
	Repos   []PerceptionRepoView `json:"repos"`
}

// EnqueuePerceptionBatch enqueues one perception task per repo into a batch (Task 11).
// batchID > 0 means append-retry into that existing batch (its members aggregate in one BatchView);
// batchID == 0 mints the next batch id from the table's own sequence (MAX(batch_id)+1, computed
// inside the same transaction — safe under SQLite's single writer). All inserts run in ONE
// transaction, each repo guarded by the same single-statement INSERT..WHERE NOT EXISTS as
// EnqueuePerception: a repo with a queued/running row is skipped with reason "running" instead of
// failing the call. When a fresh batch accepts nothing, newBatchID comes back 0 (no phantom id to
// poll); appending into a nonexistent batch is ErrNotFound.
func (s *Store) EnqueuePerceptionBatch(repoIDs []int64, kinds []string, batchID int64) (newBatchID int64, accepted []int64, skipped []SkipReason, err error) {
	if len(repoIDs) == 0 {
		return 0, nil, nil, errors.New("store: repoIDs must not be empty")
	}
	if len(kinds) == 0 {
		return 0, nil, nil, errors.New("store: kinds must not be empty")
	}
	for _, k := range kinds {
		if _, err := DesignKind(k).table(); err != nil {
			return 0, nil, nil, fmt.Errorf("store: unknown perception kind %q", k)
		}
	}
	for _, id := range repoIDs {
		if id <= 0 {
			return 0, nil, nil, fmt.Errorf("store: repoID must be positive, got %d", id)
		}
	}
	joined := strings.Join(kinds, ",")
	err = s.db.Transaction(func(tx *gorm.DB) error {
		target := batchID
		if target > 0 {
			// Append-retry: the batch must already exist (a stale UI id is rejected loudly
			// instead of silently splitting the batch).
			var n int64
			if err := tx.Model(&model.PerceptionTask{}).Where("batch_id = ?", target).Count(&n).Error; err != nil {
				return err
			}
			if n == 0 {
				return fmt.Errorf("store: perception batch %d not found: %w", target, ErrNotFound)
			}
		} else {
			var maxBatch int64
			if err := tx.Raw(`SELECT COALESCE(MAX(batch_id), 0) FROM app_material_perception_tasks`).Scan(&maxBatch).Error; err != nil {
				return err
			}
			target = maxBatch + 1
		}
		for _, repoID := range repoIDs {
			var id int64
			if err := tx.Raw(`INSERT INTO app_material_perception_tasks (repo_id, kinds, status, batch_id, created_at)
				SELECT ?, ?, ?, ?, ?
				WHERE NOT EXISTS (
					SELECT 1 FROM app_material_perception_tasks
					WHERE repo_id = ? AND status IN (?, ?))
				RETURNING id`,
				repoID, joined, perceptionStatusQueued, target, Now(),
				repoID, perceptionStatusQueued, perceptionStatusRunning).Scan(&id).Error; err != nil {
				return err
			}
			if id == 0 {
				skipped = append(skipped, SkipReason{RepoID: repoID, Reason: SkipReasonRunning})
				continue
			}
			accepted = append(accepted, repoID)
		}
		if len(accepted) == 0 && batchID <= 0 {
			// Nothing was inserted for a fresh batch: do not hand out a phantom batch id.
			target = 0
		}
		newBatchID = target
		return nil
	})
	if err != nil {
		return 0, nil, nil, err
	}
	return newBatchID, accepted, skipped, nil
}

// BatchView aggregates a batch for polling: one PerceptionRepoView per distinct repo (the latest
// task drives the live status; drafts aggregate across all of the repo's tasks in the batch, so an
// append-retry never hides first-run drafts). Draft ids are parsed defensively from each task's
// Result JSON "drafts" field — a FAILED task's Result is plain text, so an unmarshal failure simply
// means "no drafts", never an error — then filtered to rows still status='draft' at query time
// (confirmed/rejected/deleted ids drop out naturally). No rows for the batch -> ErrNotFound.
func (s *Store) BatchView(batchID int64) (*PerceptionBatchView, error) {
	var tasks []model.PerceptionTask
	if err := s.db.Where("batch_id = ?", batchID).Order("id").Find(&tasks).Error; err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return nil, fmt.Errorf("store: perception batch %d not found: %w", batchID, ErrNotFound)
	}

	// Group task rows per repo, keeping insertion (id) order for the latest-task pick.
	byRepo := map[int64][]model.PerceptionTask{}
	repoIDs := []int64{}
	for _, t := range tasks {
		if _, ok := byRepo[t.RepoID]; !ok {
			repoIDs = append(repoIDs, t.RepoID)
		}
		byRepo[t.RepoID] = append(byRepo[t.RepoID], t)
	}
	names := s.repoNames(repoIDs)

	view := &PerceptionBatchView{
		State:   BatchStateRunning,
		ByState: map[string]int{},
		Repos:   make([]PerceptionRepoView, 0, len(repoIDs)),
	}
	sort.Slice(repoIDs, func(i, j int) bool { return repoIDs[i] < repoIDs[j] })
	for _, repoID := range repoIDs {
		rows := byRepo[repoID]
		latest := rows[len(rows)-1]
		rv := PerceptionRepoView{
			RepoID:    repoID,
			Name:      names[repoID],
			Status:    latest.Status,
			TaskID:    latest.ID,
			Drafts:    map[string]int{},
			DraftIDs:  map[string][]int64{},
			StartedAt: latest.StartedAt,
			Error:     "",
		}
		if latest.Status == perceptionStatusFailed {
			rv.Error = latest.Result
			rv.FinishedAt = latest.FinishedAt
		} else if latest.Status == perceptionStatusDone {
			rv.FinishedAt = latest.FinishedAt
		}
		// Union the drafts attributed by every task of this repo in the batch (deduped, sorted).
		collected := map[string]map[int64]bool{}
		for _, t := range rows {
			if t.Result == "" {
				continue
			}
			var parsed struct {
				Drafts map[string][]int64 `json:"drafts"`
			}
			if err := json.Unmarshal([]byte(t.Result), &parsed); err != nil {
				continue // plain-text failure message (or malformed payload): no drafts attributed
			}
			for kind, ids := range parsed.Drafts {
				if collected[kind] == nil {
					collected[kind] = map[int64]bool{}
				}
				for _, id := range ids {
					collected[kind][id] = true
				}
			}
		}
		rv.DraftIDs = s.filterStillDraft(collected)
		for kind, ids := range rv.DraftIDs {
			rv.Drafts[kind] = len(ids)
		}
		view.ByState[rv.Status]++
		view.Repos = append(view.Repos, rv)
	}

	// Derived state: any failed member -> partial_failed (mixed or all-failed family);
	// otherwise all-done -> done, else still running.
	if view.ByState[perceptionStatusFailed] > 0 {
		view.State = BatchStatePartialFailed
	} else if view.ByState[perceptionStatusDone] == len(view.Repos) {
		view.State = BatchStateDone
	}
	view.Total = len(view.Repos)
	return view, nil
}

// filterStillDraft narrows collected draft ids to rows that still exist with status='draft'
// (confirmed/rejected/deleted ids drop out naturally); unknown kinds resolve to no table and are
// dropped entirely. Returned slices are sorted ascending for stable responses.
func (s *Store) filterStillDraft(collected map[string]map[int64]bool) map[string][]int64 {
	out := map[string][]int64{}
	for kind, idSet := range collected {
		table, err := DesignKind(kind).table()
		if err != nil || len(idSet) == 0 {
			continue
		}
		ids := make([]int64, 0, len(idSet))
		for id := range idSet {
			ids = append(ids, id)
		}
		var alive []int64
		if err := s.db.Table(table).Where("id IN ?", ids).Where("status = ?", designStatusDraft).
			Pluck("id", &alive).Error; err != nil {
			continue // unresolvable ids surface as none — the view stays conservative
		}
		sort.Slice(alive, func(i, j int) bool { return alive[i] < alive[j] })
		out[kind] = alive
	}
	return out
}

// repoNames joins repo names for the given ids (missing repos — deleted after the batch ran —
// map to "" instead of failing the whole view).
func (s *Store) repoNames(repoIDs []int64) map[int64]string {
	names := map[int64]string{}
	if len(repoIDs) == 0 {
		return names
	}
	var rows []struct {
		ID   int64
		Name string
	}
	if err := s.db.Table("app_material_repos").Select("id, name").Where("id IN ?", repoIDs).Scan(&rows).Error; err != nil {
		return names
	}
	for _, r := range rows {
		names[r.ID] = r.Name
	}
	return names
}
