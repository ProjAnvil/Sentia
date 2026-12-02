package kb

import (
	"context"
	"path/filepath"
	"strconv"
	"sync"

	"sentia/internal/store"
)

var _ store.KBObserver = (*Observer)(nil)

// SyncHook is the seam the scheduler implements to update a project's
// document knowledge base after materialization produced changed files. It is
// called at most once per queued feature and carries the owning project so the
// hook can resolve that project's KBs.
type SyncHook interface {
	SyncFiles(ctx context.Context, projectID, featureID int64, files []KBMaterializedFile) error
}

// Observer turns post-commit KBChange events into one materialization per
// feature. Repeated changes to the same feature collapse in the queue; a
// failed sync leaves the outbox rows in place for the next poll. The root
// resolver is per project: a feature is always written under its own project.
type Observer struct {
	st          *store.Store
	root        RootResolver
	hook        SyncHook
	materialize func(*store.Store, string, int64) ([]KBMaterializedFile, error)
	ctx         context.Context

	mu      sync.Mutex
	pending map[string]bool
	queue   chan observerTask
}

type observerTask struct {
	projectID int64
	featureID int64
}

// NewObserver creates an observer; Start must be called to run its worker.
func NewObserver(st *store.Store, root RootResolver, hook SyncHook) *Observer {
	return &Observer{
		st:          st,
		root:        root,
		hook:        hook,
		materialize: MaterializeFeature,
		ctx:         context.Background(),
		pending:     map[string]bool{},
		queue:       make(chan observerTask, 256),
	}
}

// Start launches the materialization worker. Cancelling ctx stops it and is
// observable by the SyncHook (and therefore by the engine's Update call).
func (o *Observer) Start(ctx context.Context) {
	o.mu.Lock()
	o.ctx = ctx
	o.mu.Unlock()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case task := <-o.queue:
				o.process(task.projectID, task.featureID)
			}
		}
	}()
}

// OnKnowledgeChanged implements store.KBObserver. Only feature-level changes
// with a resolvable project are queued; release events without a feature and
// legacy rows with an unknown project are left to manual attention.
func (o *Observer) OnKnowledgeChanged(change store.KBChange) {
	if change.FeatureID <= 0 || change.ProjectID <= 0 {
		return
	}
	key := strconv.FormatInt(change.ProjectID, 10) + "\x00" + strconv.FormatInt(change.FeatureID, 10)
	o.mu.Lock()
	if o.pending[key] {
		o.mu.Unlock()
		return
	}
	o.pending[key] = true
	o.mu.Unlock()

	task := observerTask{projectID: change.ProjectID, featureID: change.FeatureID}
	select {
	case o.queue <- task:
	default:
		// A full queue must not block the committing store write. Keep the
		// task marked pending and hand off the send to a short-lived helper.
		go func(t observerTask) { o.queue <- t }(task)
	}
}

func (o *Observer) process(projectID, featureID int64) {
	key := strconv.FormatInt(projectID, 10) + "\x00" + strconv.FormatInt(featureID, 10)
	o.mu.Lock()
	delete(o.pending, key)
	ctx := o.ctx
	o.mu.Unlock()

	o.st.RunKBObserverTask(func() {
		root, err := o.root(projectID)
		if err != nil {
			// The outbox rows stay pending for the next poll.
			return
		}
		before := o.manifestHashes(featureID)
		files, err := o.materialize(o.st, filepath.Join(root, "docs"), featureID)
		if err != nil {
			// Outbox rows stay pending for the S2 scheduler to retry.
			return
		}
		if manifestChanged(before, files) && o.hook != nil {
			if err := o.hook.SyncFiles(ctx, projectID, featureID, files); err != nil {
				// A failed sync must not acknowledge the outbox rows.
				return
			}
		}
		_ = o.st.ClearKBChangesForFeature(featureID)
	})
}

func (o *Observer) manifestHashes(featureID int64) map[string]string {
	var rows []struct {
		Path   string `gorm:"column:path"`
		SHA256 string `gorm:"column:sha256"`
	}
	if err := o.st.DB().Table("app_kb_materialized").
		Select("path, sha256").Where("feature_id = ?", featureID).Scan(&rows).Error; err != nil {
		return map[string]string{}
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		out[row.Path] = row.SHA256
	}
	return out
}

func manifestChanged(before map[string]string, files []KBMaterializedFile) bool {
	if len(before) != len(files) {
		return true
	}
	for _, file := range files {
		if before[file.Path] != file.SHA256 {
			return true
		}
	}
	return false
}
