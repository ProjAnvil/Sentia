package kb

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ProjAnvil/kbcli/engine"
	"gorm.io/gorm"

	"sentia/internal/execgov"
	"sentia/internal/model"
	"sentia/internal/store"
)

// EngineAPI is the slice of kbcli the scheduler drives. Search is part of the
// contract so tests can prove a manual rebuild never waits on retrieval.
type EngineAPI interface {
	Status(context.Context, []engine.KB, engine.StatusRequest) ([]engine.KBStatus, error)
	Update(context.Context, engine.KB, string, string, func(engine.Progress)) (engine.IndexInfo, error)
	Index(context.Context, engine.KB, engine.IndexOptions, func(engine.Progress)) (engine.IndexInfo, error)
	Search(context.Context, engine.SearchRequest) (engine.SearchOutcome, error)
}

// RootResolver maps a project to its Sentia-configured storage root.
type RootResolver func(projectID int64) (string, error)

// KBSResolver returns the knowledge bases of one project (docs plus bases).
type KBSResolver func(st *store.Store, projectID int64) ([]engine.KB, error)

// SettingsAdapter supplies the index settings the engine should compare with.
type SettingsAdapter func(st *store.Store, projectID int64) (engine.IndexOptions, engine.QueryOptions, []engine.Issue, error)

// MaterializeFunc regenerates the documents of one feature on disk.
type MaterializeFunc func(*store.Store, string, int64) ([]KBMaterializedFile, error)

// StatusService is the slice of the scheduler the HTTP layer needs. Keeping
// it an interface lets handler tests drive statuses without loading models.
type StatusService interface {
	Statuses(context.Context, int64, bool) ([]engine.KBStatus, error)
	SyncNow(context.Context, int64) (SyncResult, error)
	Rebuild(context.Context, int64, int64, int64) error
}

var _ StatusService = (*Scheduler)(nil)

// SyncResult reports one poll's work for logging and audit.
type SyncResult struct {
	Changes      int
	Updates      int
	NeedsRebuild int
	Files        int
	Duration     time.Duration
}

type rebuildRequest struct {
	projectID   int64
	kbID        int64
	triggeredBy int64
}

// Scheduler polls the outbox and directory KBs, applies only real changes,
// and runs operator-triggered rebuilds on a separate manual queue. It never
// starts an Index by itself: "needs rebuild" is a UI prompt, not an action.
type Scheduler struct {
	st          *store.Store
	engine      EngineAPI
	root        RootResolver
	settings    SettingsAdapter
	kbs         KBSResolver
	materialize MaterializeFunc

	// Interval is the poll granularity; per-project schedules decide which
	// projects are due on a given tick.
	Interval time.Duration

	mu      sync.Mutex
	kbLocks map[string]*sync.Mutex
	rebuild chan rebuildRequest
}

// NewScheduler wires the scheduler to its dependencies. All dependencies are
// injected so tests can replace the engine without loading models.
func NewScheduler(st *store.Store, eng EngineAPI, root RootResolver, settings SettingsAdapter, kbs KBSResolver) *Scheduler {
	return &Scheduler{
		st:          st,
		engine:      eng,
		root:        root,
		settings:    settings,
		kbs:         kbs,
		materialize: MaterializeFeature,
		Interval:    5 * time.Minute,
		kbLocks:     map[string]*sync.Mutex{},
		rebuild:     make(chan rebuildRequest, 64),
	}
}

// Start runs the poll loop and the manual rebuild worker until ctx is done.
func (s *Scheduler) Start(ctx context.Context) {
	go s.rebuildWorker(ctx)
	interval := s.Interval
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	last := map[int64]time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if count, err := s.st.CountUnattributedKBChanges(); err == nil && count > 0 {
				s.st.Audit(0, "scheduler", "kb.sync.unattributed", "kb", 0,
					fmt.Sprintf("pending=%d rows need manual project attribution", count))
			}
			for _, projectID := range s.projectIDs() {
				minutes, err := s.st.KBSchedule(projectID)
				if err != nil || minutes <= 0 {
					minutes = store.DefaultKBScheduleMinutes
				}
				now := time.Now()
				if prev, ok := last[projectID]; ok && now.Sub(prev) < time.Duration(minutes)*time.Minute {
					continue
				}
				last[projectID] = now
				_, _ = s.SyncNow(ctx, projectID)
			}
		}
	}
}

// Statuses asks the engine for one status per KB of a project. Deep asks the
// engine to hash every supported file; the periodic poll stays cheap.
func (s *Scheduler) Statuses(ctx context.Context, projectID int64, deep bool) ([]engine.KBStatus, error) {
	indexOpts, _, issues, err := s.settings(s.st, projectID)
	if err != nil {
		return nil, err
	}
	if len(issues) > 0 {
		return nil, errors.New("invalid KB settings: " + issues[0].Field)
	}
	kbs, err := s.kbs(s.st, projectID)
	if err != nil {
		return nil, err
	}
	return s.engine.Status(ctx, kbs, engine.StatusRequest{
		Profile:    indexOpts.Profile,
		Embedder:   indexOpts.Embedder,
		EmbedModel: indexOpts.EmbedModel,
		Ingest:     indexOpts.Ingest,
		Deep:       deep,
	})
}

// projectIDs returns every project that can have KB work: an added base, a
// docs index, or an unprocessed outbox change. A docs-only project still needs
// its index updated, and a crash-recovery row must be polled even if its owner
// has no base yet. Unattributed legacy rows are excluded (their owner is not
// known); Start audits them separately for manual attention.
func (s *Scheduler) projectIDs() []int64 {
	seen := map[int64]bool{}
	collect := func(query *gorm.DB, column string) {
		var ids []int64
		if err := query.Distinct().Pluck(column, &ids).Error; err == nil {
			for _, id := range ids {
				if id > 0 {
					seen[id] = true
				}
			}
		}
	}
	collect(s.st.DB().Model(&model.KBBase{}), "project_id")
	collect(s.st.DB().Model(&model.KBIndex{}).Where("kind = ? AND root_project_id > 0", "docs"), "root_project_id")
	collect(s.st.DB().Model(&model.KBChange{}).Where("processed_at IS NULL AND project_id > 0"), "project_id")

	ids := make([]int64, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// SyncNow processes pending features once, checks every KB of the project,
// and applies only the changes the engine reported.
func (s *Scheduler) SyncNow(ctx context.Context, projectID int64) (SyncResult, error) {
	start := time.Now()
	result := SyncResult{}

	changes, err := s.st.ClaimPendingKBChanges(projectID, 64)
	if err != nil {
		return result, err
	}
	claimedIDs := make([]int64, 0, len(changes))
	for _, change := range changes {
		claimedIDs = append(claimedIDs, change.ID)
	}
	// Every failure releases the claim so a later poll retries without waiting
	// for the claim TTL. Acknowledged rows are marked processed below.
	releaseClaims := func() { _ = s.st.ReleaseKBChangeClaims(claimedIDs) }
	root, err := s.root(projectID)
	if err != nil {
		releaseClaims()
		return result, err
	}
	docsRoot := filepath.Join(root, "docs")
	processed := make([]int64, 0, len(changes))
	failed := false
	for _, change := range changes {
		if change.FeatureID <= 0 {
			processed = append(processed, change.ID)
			continue
		}
		if _, err := s.materialize(s.st, docsRoot, change.FeatureID); err != nil {
			failed = true
			continue
		}
		processed = append(processed, change.ID)
	}
	result.Changes = len(processed)

	writeFailed, err := s.syncIndexStates(ctx, projectID, &result)
	if err != nil {
		releaseClaims()
		return result, err
	}
	if failed || writeFailed {
		releaseClaims()
	} else if len(processed) > 0 {
		if err := s.st.MarkKBChangesProcessed(processed); err != nil {
			return result, err
		}
	}
	result.Duration = time.Since(start)
	s.st.Audit(0, "scheduler", "kb.sync", "kb", 0,
		fmt.Sprintf("project=%d changes=%d files=%d updates=%d needs_rebuild=%d duration=%s",
			projectID, result.Changes, result.Files, result.Updates, result.NeedsRebuild, result.Duration))
	return result, nil
}

// SyncProjectIndex checks one project's KBs and applies only the changes the
// engine reported. It is the post-commit path used by the observer's SyncHook:
// no outbox claim or materialization happens here, so the observer owns that
// work and the poll remains crash recovery only.
func (s *Scheduler) SyncProjectIndex(ctx context.Context, projectID int64) (SyncResult, error) {
	start := time.Now()
	result := SyncResult{}
	writeFailed, err := s.syncIndexStates(ctx, projectID, &result)
	result.Duration = time.Since(start)
	if err == nil && writeFailed {
		err = errors.New("kb index update failed")
	}
	if err == nil {
		s.st.Audit(0, "scheduler", "kb.sync.index", "kb", 0,
			fmt.Sprintf("project=%d files=%d updates=%d needs_rebuild=%d duration=%s",
				projectID, result.Files, result.Updates, result.NeedsRebuild, result.Duration))
	}
	return result, err
}

// schedulerSyncHook is the production SyncHook: a committed feature change
// that produced new documents asks the engine to update that project's KBs.
type schedulerSyncHook struct {
	sched *Scheduler
}

// NewSchedulerSyncHook builds the hook wired into the post-commit observer.
func NewSchedulerSyncHook(sched *Scheduler) SyncHook {
	return &schedulerSyncHook{sched: sched}
}

func (h *schedulerSyncHook) SyncFiles(ctx context.Context, projectID, featureID int64, files []KBMaterializedFile) error {
	// The engine owns the source hashes: it rechecks the folder through Status
	// and updates only the files it reports as changed. The materialized files
	// are the reason this hook fired; passing them again would duplicate state.
	_, err := h.sched.SyncProjectIndex(ctx, projectID)
	return err
}

// syncIndexStates applies engine status reports to one project's index rows.
// It returns writeFailed when an Update failed; the caller decides whether to
// acknowledge outbox rows (poll) or retry them (observer hook).
func (s *Scheduler) syncIndexStates(ctx context.Context, projectID int64, result *SyncResult) (bool, error) {
	indexOpts, _, issues, err := s.settings(s.st, projectID)
	if err != nil {
		return false, err
	}
	if len(issues) > 0 {
		return false, errors.New("invalid KB settings: " + issues[0].Field)
	}
	kbs, err := s.kbs(s.st, projectID)
	if err != nil {
		return false, err
	}
	states, err := s.engine.Status(ctx, kbs, engine.StatusRequest{
		Profile:    indexOpts.Profile,
		Embedder:   indexOpts.Embedder,
		EmbedModel: indexOpts.EmbedModel,
		Ingest:     indexOpts.Ingest,
	})
	if err != nil {
		return false, err
	}

	writeFailed := false
	for i, state := range states {
		if i >= len(kbs) {
			break
		}
		kb := kbs[i]
		row, err := s.indexForKB(kb, projectID)
		if err != nil {
			continue
		}
		view := MapEngineStatus([]engine.KBStatus{state})[0]
		switch {
		case state.State == engine.KBStale || state.State == engine.KBIncompatible:
			row.Status = "needs_rebuild"
			row.LastError = strings.Join(state.Index.StaleFields, ",")
			result.NeedsRebuild++
		case state.State == engine.KBMissing:
			row.Status = StatusNotBuilt
			row.LastError = ""
		case state.State == engine.KBFailed:
			row.Status = "failed"
			row.LastError = "engine status failed"
		case state.State == engine.KBBuilding || state.State == engine.KBUpdating:
			// The engine already owns the write; do not race it with another.
			row.Status = view.Status
			row.LastError = ""
		case view.ChangedFiles > 0:
			gov, govCtx, govErr := beginExecGovRun(ctx, s.st, execgov.KindKBIndex,
				fmt.Sprintf("project:%d/kb:%s", projectID, kb.ID), int64(projectID))
			if govErr != nil {
				writeFailed = true
				row.Status = "failed"
				row.LastError = govErr.Error()
				break
			}
			unlock := s.lockKB(kb.ID)
			info, updateErr := s.engine.Update(govCtx, kb, "", "kbcli-sync", gov.engineProgress)
			unlock()
			updateErr = gov.checkTimeout(updateErr)
			reason := execgov.ReasonCompleted
			if updateErr != nil {
				reason = execgov.ReasonFailed
			}
			gov.finish(reason, updateErr)
			if updateErr != nil {
				writeFailed = true
				row.Status = "failed"
				row.LastError = updateErr.Error()
				break
			}
			applyIndexInfo(&row, kb.Root, info)
			result.Updates++
			result.Files += view.ChangedFiles
		default:
			row.Status = "ready"
			row.LastError = ""
		}
		if err := s.st.DB().Save(&row).Error; err != nil {
			return writeFailed, err
		}
	}
	return writeFailed, nil
}

// Rebuild enqueues an operator-triggered full rebuild. It returns as soon as
// the request is queued: search and the current published index keep working
// while the writer runs.
func (s *Scheduler) Rebuild(ctx context.Context, projectID, kbID, triggeredBy int64) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case s.rebuild <- rebuildRequest{projectID: projectID, kbID: kbID, triggeredBy: triggeredBy}:
		return nil
	default:
		return errors.New("manual rebuild queue is full")
	}
}

func (s *Scheduler) rebuildWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case req := <-s.rebuild:
			s.runRebuild(ctx, req)
		}
	}
}

// runRebuild is the only periodic-independent caller of engine.Index. One
// writer per KB is enforced by the same per-KB lock SyncNow uses for Update.
func (s *Scheduler) runRebuild(ctx context.Context, req rebuildRequest) {
	start := time.Now()
	kb, row, err := ResolveKBForProject(s.st, req.projectID, req.kbID)
	if err != nil {
		s.auditRebuild(req, "failed", 0, time.Since(start), err.Error())
		return
	}
	indexOpts, _, issues, err := s.settings(s.st, req.projectID)
	if err != nil {
		s.auditRebuild(req, "failed", 0, time.Since(start), err.Error())
		return
	}
	if len(issues) > 0 {
		s.auditRebuild(req, "failed", 0, time.Since(start), "invalid KB settings: "+issues[0].Field)
		return
	}

	// The row is visible to the status page and to search while the writer
	// runs. Retrieval keeps using the published version; only the marker moves.
	row.Status = StatusBuilding
	row.LastError = ""
	if err := s.st.DB().Save(&row).Error; err != nil {
		s.auditRebuild(req, "failed", 0, time.Since(start), err.Error())
		return
	}

	gov, govCtx, govErr := beginExecGovRun(ctx, s.st, execgov.KindKBRebuild,
		fmt.Sprintf("project:%d/kb:%d", req.projectID, req.kbID), int64(req.projectID))
	if govErr != nil {
		s.auditRebuild(req, "failed", 0, time.Since(start), govErr.Error())
		return
	}
	unlock := s.lockKB(kb.ID)
	info, err := s.engine.Index(govCtx, kb, indexOpts, gov.engineProgress)
	unlock()
	err = gov.checkTimeout(err)
	reason := execgov.ReasonCompleted
	if err != nil {
		reason = execgov.ReasonFailed
	}
	gov.finish(reason, err)
	if err != nil {
		row.Status = "failed"
		row.LastError = err.Error()
		_ = s.st.DB().Save(&row).Error
		s.auditRebuild(req, "failed", 0, time.Since(start), err.Error())
		return
	}
	applyIndexInfo(&row, kb.Root, info)
	if err := s.st.DB().Save(&row).Error; err != nil {
		s.auditRebuild(req, "failed", info.Chunks, time.Since(start), err.Error())
		return
	}
	s.auditRebuild(req, "ok", info.Chunks, time.Since(start), "")
}

func (s *Scheduler) auditRebuild(req rebuildRequest, result string, chunks int, duration time.Duration, errText string) {
	s.st.Audit(req.triggeredBy, "manual", "kb.rebuild", "kb", req.kbID,
		fmt.Sprintf("trigger=user:%d project=%d result=%s chunks=%d duration=%s error=%s",
			req.triggeredBy, req.projectID, result, chunks, duration, errText))
}

// applyIndexInfo stamps a successful write. The folder hash is the material
// snapshot of the index just built, so a later verify has a baseline.
func applyIndexInfo(row *model.KBIndex, root string, info engine.IndexInfo) {
	now := store.Now()
	row.Revision = int64(info.Revision)
	row.BuiltAt = info.BuiltAt
	row.SyncedAt = &now
	row.Status = "ready"
	row.LastError = ""
	if hash, err := HashFolder(root); err == nil {
		row.MaterialHash = hash
		row.IndexedHash = hash
	}
}

// indexForKB locates the single index row behind a KB id, scoped to one
// project. Manual bases carry their base id in the KB id; the docs KB is found
// by its root path and owner. A row belonging to another project is never
// written by this project's sync.
func (s *Scheduler) indexForKB(kb engine.KB, projectID int64) (model.KBIndex, error) {
	var row model.KBIndex
	if id, ok := strings.CutPrefix(kb.ID, "base-"); ok {
		baseID, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return row, err
		}
		var base model.KBBase
		if err := s.st.DB().Where("project_id = ? AND id = ?", projectID, baseID).First(&base).Error; err != nil {
			return row, err
		}
		err = s.st.DB().Where("id = ?", base.IndexID).First(&row).Error
		return row, err
	}
	err := s.st.DB().Where("root_path = ? AND root_project_id = ?", realKBRoot(kb.Root), projectID).First(&row).Error
	return row, err
}

// lockKB serializes writes to one KB. The lock is per id, so a rebuild of one
// knowledge base never waits on another, and retrieval never takes the lock.
func (s *Scheduler) lockKB(id string) func() {
	s.mu.Lock()
	lock, ok := s.kbLocks[id]
	if !ok {
		lock = &sync.Mutex{}
		s.kbLocks[id] = lock
	}
	s.mu.Unlock()
	lock.Lock()
	return lock.Unlock
}

// realKBRoot matches the store's index key normalization.
func realKBRoot(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}
