// design_registry.go: one identity + one lifecycle status for EVERY design (api / cache / enum /
// db). The four kinds live in different stores: three local design tables and the third-party Knot
// API tables. app_design_registry is the additive layer that gives each of them a stable DS#### key
// and a product-level status without touching the source tables' semantics.
//
// Status is the source of truth here. The three local tables keep a projected literal so the
// existing graph/perception machinery still works:
//
//	registry status   -> source row status
//	draft/in_review   -> draft
//	confirmed         -> confirmed
//
// The graph only links rows whose projected literal is 'confirmed'; perception only attributes
// rows whose projected literal is 'draft'. A design can own several versions; the version chain
// lives in app_design_versions and outdated versions are marked by is_current=false.
package store

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"sentia/internal/keys"
	"sentia/internal/knotapi"
	"sentia/internal/model"
)

// Product-level design lifecycle statuses. Confirmation is always a human-triggered button;
// the AI surface only ever produces "draft". Outdated versions carry is_current=false instead
// of a deprecated status.
const (
	DesignStatusDraft     = "draft"
	DesignStatusInReview  = "in_review"
	DesignStatusConfirmed = "confirmed"
)

// DesignStatuses is the closed enum, in display order.
func DesignStatuses() []string {
	return []string{DesignStatusDraft, DesignStatusInReview, DesignStatusConfirmed}
}

// Allowed status transitions: forward only, no back-to-draft and no manual deprecate.
var designStatusTransitions = map[string][]string{
	DesignStatusDraft:     {DesignStatusInReview, DesignStatusConfirmed},
	DesignStatusInReview:  {DesignStatusConfirmed},
	DesignStatusConfirmed: {},
}

// ErrDesignStatusTransition is returned when a requested status change is not in the enum graph.
var ErrDesignStatusTransition = errors.New("store: invalid design status transition")

// ValidDesignStatus reports whether s is one of the three lifecycle statuses.
func ValidDesignStatus(s string) bool {
	for _, v := range DesignStatuses() {
		if v == s {
			return true
		}
	}
	return false
}

// CanTransitionDesignStatus reports whether from -> to is allowed. Same-status writes are no-ops
// and always allowed (idempotent PUT).
func CanTransitionDesignStatus(from, to string) bool {
	if from == to {
		return true
	}
	for _, v := range designStatusTransitions[from] {
		if v == to {
			return true
		}
	}
	return false
}

// legacyDesignStatusRetired marks a v0.1.1 rejected/deprecated row during backfill.
// It is outside the three-state product enum (ValidDesignStatus) and can never be
// reached by a transition, so retired designs stay non-current and unconfirmable.
const legacyDesignStatusRetired = "retired"

// NormalizeDesignStatus maps a legacy source-row literal onto the product enum.
// "human_confirmed" was the old confirmed literal. "rejected"/"deprecated" are
// retired rows: they keep their chain history but never become current/confirmed.
func NormalizeDesignStatus(raw string) string {
	switch raw {
	case designStatusDraft:
		return DesignStatusDraft
	case DesignStatusInReview:
		return DesignStatusInReview
	case "rejected", "deprecated", legacyDesignStatusRetired:
		return legacyDesignStatusRetired
	default: // "confirmed", "", "human_confirmed", unknown
		return DesignStatusConfirmed
	}
}

// designRowStatusLiteral is the projection written back into the three local design tables.
func designRowStatusLiteral(status string) string {
	switch status {
	case DesignStatusDraft, DesignStatusInReview:
		return designStatusDraft
	default:
		return designStatusConfirmed
	}
}

// RegistryKinds are the four design kinds that own a DS key.
var RegistryKinds = []string{"api", "cache", "enum", "db"}

// IsRegistryKind reports whether a kind slug is one of the four.
func IsRegistryKind(kind string) bool {
	for _, k := range RegistryKinds {
		if k == kind {
			return true
		}
	}
	return false
}

// RegistrySlugOf maps a local DesignKind to the registry kind slug.
func RegistrySlugOf(kind DesignKind) string {
	switch kind {
	case DesignKindEnum:
		return "enum"
	case DesignKindDatabase:
		return "db"
	case DesignKindRedisKey:
		return "cache"
	default:
		return string(kind)
	}
}

// DesignKindOfRegistry maps a registry slug to the local DesignKind. "api" has no local table.
func DesignKindOfRegistry(kind string) (DesignKind, bool) {
	switch kind {
	case "cache":
		return DesignKindRedisKey, true
	case "enum":
		return DesignKindEnum, true
	case "db":
		return DesignKindDatabase, true
	default:
		return "", false
	}
}

type designRefSeed struct {
	Kind   string
	RefID  int64
	Status string
	Source string
}

// allDesignRefs walks every source table. Order is fixed (kind rank, then ref id) so DS keys are
// stable across restarts and never reshuffle when a new row appears.
func (s *Store) allDesignRefs() ([]designRefSeed, error) {
	out := []designRefSeed{}
	local := []struct {
		kind DesignKind
		slug string
	}{
		{DesignKindEnum, "enum"}, {DesignKindDatabase, "db"}, {DesignKindRedisKey, "cache"},
	}
	for _, l := range local {
		table, err := l.kind.table()
		if err != nil {
			return nil, err
		}
		if !s.db.Migrator().HasTable(table) {
			continue
		}
		var rows []struct {
			ID     int64
			Status string
			Source string
		}
		if err := s.db.Table(table).Select("id", "status", "source").Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			src := r.Source
			if src == "" {
				src = designSourceManual
			}
			out = append(out, designRefSeed{l.slug, r.ID, NormalizeDesignStatus(r.Status), src})
		}
	}
	// API designs live in the Knot tables. ListAPIs itself returns an empty slice when the tables
	// are absent (first-startup window), so no HasTable guard is needed here.
	apis, err := knotapi.ListAPIs(s.DB(), "")
	if err != nil {
		return nil, err
	}
	for _, a := range apis {
		out = append(out, designRefSeed{"api", int64(a.ID), DesignStatusConfirmed, designSourceManual})
	}
	rank := map[string]int{"api": 0, "cache": 1, "enum": 2, "db": 3}
	sort.Slice(out, func(i, j int) bool {
		if rank[out[i].Kind] != rank[out[j].Kind] {
			return rank[out[i].Kind] < rank[out[j].Kind]
		}
		return out[i].RefID < out[j].RefID
	})
	return out, nil
}

// EnsureDesignRegistry issues DS keys for any source design that does not have one yet. It is
// idempotent and is called on every registry read, so designs created through the legacy CRUD
// endpoints (and API imports) are picked up lazily without a create hook.
func (s *Store) EnsureDesignRegistry() error {
	refs, err := s.allDesignRefs()
	if err != nil {
		return err
	}
	var existing []model.DesignRegistry
	if err := s.db.Find(&existing).Error; err != nil {
		return err
	}
	have := make(map[string]bool, len(existing))
	for _, r := range existing {
		have[fmt.Sprintf("%s/%d", r.Kind, r.RefID)] = true
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		for _, ref := range refs {
			key := fmt.Sprintf("%s/%d", ref.Kind, ref.RefID)
			if have[key] {
				continue
			}
			designID, err := keys.Next(tx, keys.PrefixDesign)
			if err != nil {
				return err
			}
			row := model.DesignRegistry{
				DesignID: designID, Kind: ref.Kind, RefID: ref.RefID,
				Status: ref.Status, Source: ref.Source, CreatedAt: Now(), UpdatedAt: Now(),
			}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
				return err
			}
			have[key] = true
		}
		return nil
	})
}

// ListDesignRegistry returns all registry rows (optionally filtered by kind), after ensuring they
// exist. Ordered by id so DS numbers ascend.
func (s *Store) ListDesignRegistry(kind string) ([]model.DesignRegistry, error) {
	if err := s.EnsureDesignVersions(); err != nil {
		return nil, err
	}
	q := s.db.Model(&model.DesignRegistry{})
	if kind != "" {
		q = q.Where("kind = ?", kind)
	}
	out := []model.DesignRegistry{}
	if err := q.Order("id ASC").Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// GetDesignRegistry resolves a DS key; ErrNotFound when the key is unknown.
func (s *Store) GetDesignRegistry(designID string) (*model.DesignRegistry, error) {
	if err := s.EnsureDesignVersions(); err != nil {
		return nil, err
	}
	var r model.DesignRegistry
	if err := s.db.Where("design_id = ?", designID).First(&r).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &r, nil
}

// SyncDesignRegistryStatuses keeps the registry in step with the legacy confirm/reject/batch
// endpoints. It never validates transitions (those endpoints own their own semantics) and issues
// missing DS keys first, so a design confirmed before its first registry read still gets a key.
func (s *Store) SyncDesignRegistryStatuses(slug string, ids []int64, status string) error {
	if len(ids) == 0 {
		return nil
	}
	if err := s.EnsureDesignVersions(); err != nil {
		return err
	}
	stamp := Now()
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.DesignRegistry{}).
			Where("kind = ? AND ref_id IN ?", slug, ids).
			Updates(map[string]any{"status": status, "updated_at": stamp}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.DesignVersion{}).
			Where("kind = ? AND ref_id IN ?", slug, ids).
			Updates(map[string]any{"status": status, "updated_at": stamp}).Error; err != nil {
			return err
		}
		// Legacy single/batch confirm endpoints must move is_current too, otherwise the
		// chain keeps pointing at the previous version until the next lazy backfill.
		if status == DesignStatusConfirmed {
			for _, id := range ids {
				if err := markVersionCurrent(tx, slug, id, stamp); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// DeleteDesignRegistry removes the identity rows when a draft is discarded. No tombstone status:
// the three-state enum has no rejected state.
func (s *Store) DeleteDesignRegistry(slug string, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("kind = ? AND ref_id IN ?", slug, ids).Delete(&model.DesignRegistry{}).Error; err != nil {
			return err
		}
		return tx.Where("kind = ? AND ref_id IN ?", slug, ids).Delete(&model.DesignVersion{}).Error
	})
}

// SetDesignStatus validates the transition, writes the registry row and projects the new status
// into the local source table (API designs have no such column). Returns ErrNotFound for an unknown
// key and ErrDesignStatusTransition for a disallowed transition.
func (s *Store) SetDesignStatus(designID, next string) (*model.DesignRegistry, error) {
	r, err := s.GetDesignRegistry(designID)
	if err != nil {
		return nil, err
	}
	if !ValidDesignStatus(next) {
		return nil, fmt.Errorf("store: invalid design status %q", next)
	}
	if next == r.Status {
		return r, nil
	}
	if !CanTransitionDesignStatus(r.Status, next) {
		return nil, ErrDesignStatusTransition
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		stamp := Now()
		if err := tx.Model(&model.DesignRegistry{}).Where("id = ?", r.ID).
			Updates(map[string]any{"status": next, "updated_at": stamp}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.DesignVersion{}).Where("kind = ? AND ref_id = ?", r.Kind, r.RefID).
			Updates(map[string]any{"status": next, "updated_at": stamp}).Error; err != nil {
			return err
		}
		if next == DesignStatusConfirmed {
			if err := markVersionCurrent(tx, r.Kind, r.RefID, stamp); err != nil {
				return err
			}
		}
		if err := projectStatusToSource(tx, r, next, stamp); err != nil {
			return err
		}
		r.Status, r.UpdatedAt = next, stamp
		return nil
	})
	if err != nil {
		return nil, err
	}
	return r, nil
}

// projectStatusToSource keeps the three local design tables' status literal in sync. A missing
// source row (deleted through the legacy reject endpoint) is not an error: the registry row stays
// as the tombstone that owns the DS key and status.
func projectStatusToSource(tx *gorm.DB, r *model.DesignRegistry, status string, stamp time.Time) error {
	kind, ok := DesignKindOfRegistry(r.Kind)
	if !ok {
		return nil
	}
	table, err := kind.table()
	if err != nil {
		return err
	}
	updates := map[string]any{"status": designRowStatusLiteral(status)}
	if kind != DesignKindRedisKey {
		updates["updated_at"] = stamp
	}
	return tx.Table(table).Where("id = ?", r.RefID).Updates(updates).Error
}
