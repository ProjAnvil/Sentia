package kb

import (
	"context"
	"sync"

	"sentia/internal/store"
)

var _ store.KBObserver = (*Observer)(nil)

// SyncHook is the seam S2 implements to update the document knowledge base
// after materialization produced changed files. It is called at most once per
// queued feature.
type SyncHook interface {
	SyncFiles(featureID int64, files []KBMaterializedFile) error
}

// Observer turns post-commit KBChange events into one materialization per
// feature. Repeated changes to the same feature collapse in the queue; a
// failed sync leaves the outbox rows in place for the next poll.
type Observer struct {
	st          *store.Store
	root        string
	hook        SyncHook
	materialize func(*store.Store, string, int64) ([]KBMaterializedFile, error)

	mu      sync.Mutex
	pending map[int64]bool
	queue   chan int64
}

// NewObserver creates an observer; Start must be called to run its worker.
func NewObserver(st *store.Store, root string, hook SyncHook) *Observer {
	return &Observer{
		st:          st,
		root:        root,
		hook:        hook,
		materialize: MaterializeFeature,
		pending:     map[int64]bool{},
		queue:       make(chan int64, 256),
	}
}

// Start launches the materialization worker. Cancelling ctx stops it.
func (o *Observer) Start(ctx context.Context) {
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case featureID := <-o.queue:
				o.process(featureID)
			}
		}
	}()
}

// OnKnowledgeChanged implements store.KBObserver. Only feature-level changes
// are queued; release events without a feature are ignored.
func (o *Observer) OnKnowledgeChanged(change store.KBChange) {
	if change.FeatureID <= 0 {
		return
	}
	o.mu.Lock()
	if o.pending[change.FeatureID] {
		o.mu.Unlock()
		return
	}
	o.pending[change.FeatureID] = true
	o.mu.Unlock()

	select {
	case o.queue <- change.FeatureID:
	default:
		// A full queue must not block the committing store write. Keep the
		// feature marked pending and hand off the send to a short-lived helper.
		go func(id int64) { o.queue <- id }(change.FeatureID)
	}
}

func (o *Observer) process(featureID int64) {
	o.mu.Lock()
	delete(o.pending, featureID)
	o.mu.Unlock()

	before := o.manifestHashes(featureID)
	files, err := o.materialize(o.st, o.root, featureID)
	if err != nil {
		// Outbox rows stay pending for the S2 scheduler to retry.
		return
	}
	if manifestChanged(before, files) && o.hook != nil {
		if err := o.hook.SyncFiles(featureID, files); err != nil {
			// A failed sync must not acknowledge the outbox rows.
			return
		}
	}
	_ = o.st.ClearKBChangesForFeature(featureID)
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
