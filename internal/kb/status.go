package kb

import (
	"time"

	"github.com/ProjAnvil/kbcli/engine"

	"sentia/internal/store"
)

// Status names displayed for an engine index state (spec §7.3).
const (
	StatusNotBuilt     = store.KBStatusNotBuilt
	StatusBuilding     = "building"
	StatusUpdating     = "updating"
	StatusReady        = "ready"
	StatusHasUpdates   = "has_updates"
	StatusNeedsRebuild = "needs_rebuild"
	StatusFailed       = "failed"
)

// KBStatusView is the host-facing form of one engine KB status. MaterialHash
// and IndexedHash are filled by ReconcileStatusView from the S1.5 folder hash
// and the index row, not by the engine.
type KBStatusView struct {
	KB           string    `json:"kb"`
	Status       string    `json:"status"`
	Chunks       int       `json:"chunks"`
	BuiltAt      time.Time `json:"built_at"`
	ChangedFiles int       `json:"changed_files"`
	LastError    string    `json:"last_error,omitempty"`
	MaterialHash string    `json:"material_hash,omitempty"`
	IndexedHash  string    `json:"indexed_hash,omitempty"`
	HashMismatch bool      `json:"hash_mismatch"`
}

// MapEngineStatus converts engine states to the seven host statuses. A ready
// index with changed or removed files reads as "has updates" — search still
// works and the UI shows the build-time marker.
func MapEngineStatus(states []engine.KBStatus) []KBStatusView {
	views := make([]KBStatusView, 0, len(states))
	for _, state := range states {
		view := KBStatusView{
			KB:           state.KB,
			Chunks:       state.Index.Chunks,
			BuiltAt:      state.Index.BuiltAt,
			ChangedFiles: len(state.Changed) + len(state.Removed),
		}
		switch state.State {
		case engine.KBMissing:
			view.Status = StatusNotBuilt
		case engine.KBBuilding:
			view.Status = StatusBuilding
		case engine.KBUpdating:
			view.Status = StatusUpdating
		case engine.KBReady:
			view.Status = StatusReady
			if view.ChangedFiles > 0 {
				view.Status = StatusHasUpdates
			}
		case engine.KBState("changed"), engine.KBState("has_updates"):
			view.Status = StatusHasUpdates
		case engine.KBStale, engine.KBIncompatible:
			view.Status = StatusNeedsRebuild
		case engine.KBFailed:
			view.Status = StatusFailed
		default:
			view.Status = StatusFailed
			view.LastError = "unknown engine status: " + string(state.State)
		}
		views = append(views, view)
	}
	return views
}

// ReconcileStatusView fills the hash-based fields of one view. Hidden files,
// including .kbvec, are excluded by HashFolder. An empty indexed_hash means
// no build has been recorded, so it is not a mismatch.
func ReconcileStatusView(view *KBStatusView, root, indexedHash, lastError string) error {
	materialHash, err := HashFolder(root)
	if err != nil {
		return err
	}
	view.MaterialHash = materialHash
	view.IndexedHash = indexedHash
	view.LastError = lastError
	view.HashMismatch = indexedHash != "" && materialHash != indexedHash
	return nil
}
