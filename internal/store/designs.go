// Package store: design materials v2 (Task 5) — shared CRUD, draft upsert, and confirmation
// for the three design kinds enum / database / redis_key. Drafts are written by AI perception
// via UpsertDesignDraft; humans finalize via ConfirmDesign (the graph-edge backfill hook is triggered by the server layer).
// Natural keys: enum=(repo_id, code), database=(repo_id, name), redis_key=(repo_id, key_pattern).
package store

import (
	"fmt"

	"gorm.io/gorm"

	"sentia/internal/model"
)

// DesignKind: the three design-material kinds.
type DesignKind string

const (
	DesignKindEnum     DesignKind = "enum"
	DesignKindDatabase DesignKind = "database"
	DesignKindRedisKey DesignKind = "redis_key"
)

// Action semantics of UpsertDesignDraft (the return contract of the Task 6 REST / Task 9 MCP write tools).
const (
	UpsertActionCreated          = "created"           // created a new draft
	UpsertActionReplaced         = "replaced"          // replaced a same-key draft in place (ID unchanged)
	UpsertActionSkippedConfirmed = "skipped_confirmed" // skipped_confirmed — same key already confirmed, skipped untouched
)

// Design-material row statuses and sources (legacy redis_keys rows backfilled to confirmed/manual).
const (
	designStatusDraft     = "draft"
	designStatusConfirmed = "confirmed"
	designSourceManual    = "manual"
)

// DesignStatusConfirmed exports the confirmed-status literal (used by the server/graph layers to decide DEFINES edges).
const DesignStatusConfirmed = designStatusConfirmed

// designTable: the table name of each design kind.
func (k DesignKind) table() (string, error) {
	switch k {
	case DesignKindEnum:
		return model.TableAppDesignEnums, nil
	case DesignKindDatabase:
		return model.TableAppDesignTables, nil
	case DesignKindRedisKey:
		return model.TableAppDesignRedisKeys, nil
	default:
		return "", fmt.Errorf("store: unknown design kind %q", string(k))
	}
}

// UpsertDesignDraft writes a design draft by natural key (query-style upsert; touches only status='draft'
// rows): same-key confirmed row exists -> skipped_confirmed (existing row untouched); same-key draft row
// exists -> replace its content in place (replaced); otherwise create a new draft (created).
// Returns the affected draft row's id — created: the new row id; replaced: the SAME in-place id;
// skipped_confirmed: 0 (nothing was written, no draft attributable — Task 11 draft-id sink relies
// on this strict attribution). row must be *model.EnumDesign / *model.DatabaseDesign /
// *model.RedisKeyDesign matching the kind, carrying the natural key and content fields.
func (s *Store) UpsertDesignDraft(kind DesignKind, row any) (int64, string, error) {
	switch kind {
	case DesignKindEnum:
		r, ok := row.(*model.EnumDesign)
		if !ok {
			return 0, "", fmt.Errorf("store: %s requires *model.EnumDesign, got %T", kind, row)
		}
		confirmed, draftID, err := s.probeDesignDraft(model.TableAppDesignEnums, map[string]any{"repo_id": r.RepoID, "code": r.Code})
		if err != nil {
			return 0, "", err
		}
		if confirmed {
			return 0, UpsertActionSkippedConfirmed, nil
		}
		if draftID > 0 {
			r.ID = draftID
			return draftID, UpsertActionReplaced, s.db.Model(&model.EnumDesign{}).Where("id = ?", draftID).Updates(map[string]any{
				"project_id": r.ProjectID, "name": r.Name, "description": r.Description,
				"values_json": r.ValuesJSON, "source": r.Source, "updated_at": Now(),
			}).Error
		}
		r.Status = designStatusDraft
		r.CreatedAt, r.UpdatedAt = Now(), Now()
		if err := s.db.Create(r).Error; err != nil {
			return 0, "", err
		}
		return r.ID, UpsertActionCreated, nil
	case DesignKindDatabase:
		r, ok := row.(*model.DatabaseDesign)
		if !ok {
			return 0, "", fmt.Errorf("store: %s requires *model.DatabaseDesign, got %T", kind, row)
		}
		confirmed, draftID, err := s.probeDesignDraft(model.TableAppDesignTables, map[string]any{"repo_id": r.RepoID, "name": r.Name})
		if err != nil {
			return 0, "", err
		}
		if confirmed {
			return 0, UpsertActionSkippedConfirmed, nil
		}
		if draftID > 0 {
			r.ID = draftID
			return draftID, UpsertActionReplaced, s.db.Model(&model.DatabaseDesign{}).Where("id = ?", draftID).Updates(map[string]any{
				"database_id": r.DatabaseID, "description": r.Description,
				"tables_json": r.TablesJSON, "ddl_sql": r.DDLSQL, "source": r.Source, "updated_at": Now(),
			}).Error
		}
		r.Status = designStatusDraft
		r.CreatedAt, r.UpdatedAt = Now(), Now()
		if err := s.db.Create(r).Error; err != nil {
			return 0, "", err
		}
		return r.ID, UpsertActionCreated, nil
	case DesignKindRedisKey:
		r, ok := row.(*model.RedisKeyDesign)
		if !ok {
			return 0, "", fmt.Errorf("store: %s requires *model.RedisKeyDesign, got %T", kind, row)
		}
		confirmed, draftID, err := s.probeDesignDraft(model.TableAppDesignRedisKeys, map[string]any{"repo_id": r.RepoID, "key_pattern": r.KeyPattern})
		if err != nil {
			return 0, "", err
		}
		if confirmed {
			return 0, UpsertActionSkippedConfirmed, nil
		}
		if draftID > 0 {
			r.ID = draftID
			return draftID, UpsertActionReplaced, s.db.Model(&model.RedisKeyDesign{}).Where("id = ?", draftID).Updates(map[string]any{
				"feature_id": r.FeatureID, "ttl": r.TTL, "value_struct": r.ValueStruct,
				"serialization": r.Serialization, "scenario": r.Scenario, "source": r.Source,
			}).Error
		}
		r.Status = designStatusDraft
		r.CreatedAt = Now()
		if err := s.db.Create(r).Error; err != nil {
			return 0, "", err
		}
		return r.ID, UpsertActionCreated, nil
	default:
		return 0, "", fmt.Errorf("store: unknown design kind %q", string(kind))
	}
}

// probeDesignDraft probes same-key rows by natural key: a confirmed row exists -> (true, 0);
// otherwise the first draft row ID (no draft -> 0). With legacy duplicate redis_keys rows the
// query-based decision still holds (duplicates were backfilled to confirmed; no same-key draft is written).
func (s *Store) probeDesignDraft(table string, key map[string]any) (confirmed bool, draftID int64, err error) {
	var ids []int64
	// Any same-key row that is NOT a draft blocks a new draft: this covers the legacy
	// 'confirmed' literal AND the newer rejected/deprecated projections written by the design
	// registry. Without this, a rejected design would let perception insert a second row with
	// the same natural key and hit the unique index.
	if err = s.db.Table(table).Where(key).Where("status <> ?", designStatusDraft).
		Pluck("id", &ids).Error; err != nil {
		return false, 0, err
	}
	if len(ids) > 0 {
		return true, 0, nil
	}
	ids = nil
	if err = s.db.Table(table).Where(key).Where("status = ?", designStatusDraft).
		Pluck("id", &ids).Error; err != nil {
		return false, 0, err
	}
	if len(ids) > 0 {
		return false, ids[0], nil
	}
	return false, 0, nil
}

// ListDesigns lists that design kind per repo (id-descending; repoID<=0 = all). Returns a concrete-typed
// slice: []model.EnumDesign / []model.DatabaseDesign / []model.RedisKeyDesign
// (the redis kind carries repo_name, isomorphic to ListRedisKeys).
func (s *Store) ListDesigns(kind DesignKind, repoID int64) (any, error) {
	switch kind {
	case DesignKindEnum:
		out := []model.EnumDesign{}
		q := s.db.Model(&model.EnumDesign{})
		if repoID > 0 {
			q = q.Where("repo_id = ?", repoID)
		}
		return out, q.Order("id DESC").Find(&out).Error
	case DesignKindDatabase:
		out := []model.DatabaseDesign{}
		q := s.db.Model(&model.DatabaseDesign{})
		if repoID > 0 {
			q = q.Where("repo_id = ?", repoID)
		}
		return out, q.Order("id DESC").Find(&out).Error
	case DesignKindRedisKey:
		return s.ListRedisKeys(repoID)
	default:
		return nil, fmt.Errorf("store: unknown design kind %q", string(kind))
	}
}

// GetDesign fetches a single design by id, returning *model.EnumDesign /
// *model.DatabaseDesign / *model.RedisKeyDesign; ErrNotFound when missing.
func (s *Store) GetDesign(kind DesignKind, id int64) (any, error) {
	switch kind {
	case DesignKindEnum:
		var r model.EnumDesign
		if err := s.db.First(&r, id).Error; err != nil {
			return nil, err
		}
		return &r, nil
	case DesignKindDatabase:
		var r model.DatabaseDesign
		if err := s.db.First(&r, id).Error; err != nil {
			return nil, err
		}
		return &r, nil
	case DesignKindRedisKey:
		var r model.RedisKeyDesign
		if err := s.db.First(&r, id).Error; err != nil {
			return nil, err
		}
		return &r, nil
	default:
		return nil, fmt.Errorf("store: unknown design kind %q", string(kind))
	}
}

// CreateDesign creates a design manually: empty Status/Source defaults to confirmed/manual
// (same semantics as the redis_keys legacy backfill — manual entry is born confirmed).
func (s *Store) CreateDesign(kind DesignKind, row any) error {
	switch kind {
	case DesignKindEnum:
		r, ok := row.(*model.EnumDesign)
		if !ok {
			return fmt.Errorf("store: %s requires *model.EnumDesign, got %T", kind, row)
		}
		if r.Status == "" {
			r.Status = designStatusConfirmed
		}
		if r.Source == "" {
			r.Source = designSourceManual
		}
		r.CreatedAt, r.UpdatedAt = Now(), Now()
		return s.db.Create(r).Error
	case DesignKindDatabase:
		r, ok := row.(*model.DatabaseDesign)
		if !ok {
			return fmt.Errorf("store: %s requires *model.DatabaseDesign, got %T", kind, row)
		}
		if r.Status == "" {
			r.Status = designStatusConfirmed
		}
		if r.Source == "" {
			r.Source = designSourceManual
		}
		r.CreatedAt, r.UpdatedAt = Now(), Now()
		return s.db.Create(r).Error
	case DesignKindRedisKey:
		r, ok := row.(*model.RedisKeyDesign)
		if !ok {
			return fmt.Errorf("store: %s requires *model.RedisKeyDesign, got %T", kind, row)
		}
		if r.Status == "" {
			r.Status = designStatusConfirmed
		}
		if r.Source == "" {
			r.Source = designSourceManual
		}
		r.CreatedAt = Now()
		return s.db.Create(r).Error
	default:
		return fmt.Errorf("store: unknown design kind %q", string(kind))
	}
}

// UpdateDesign updates content fields by row.ID (status/source untouched — status transitions go
// through ConfirmDesign, source records the creation origin). RowsAffected==0 -> ErrNotFound.
func (s *Store) UpdateDesign(kind DesignKind, row any) error {
	switch kind {
	case DesignKindEnum:
		r, ok := row.(*model.EnumDesign)
		if !ok {
			return fmt.Errorf("store: %s requires *model.EnumDesign, got %T", kind, row)
		}
		return s.updateDesignRow(kind, r.ID, map[string]any{
			"project_id": r.ProjectID, "name": r.Name, "description": r.Description,
			"values_json": r.ValuesJSON, "updated_at": Now(),
		})
	case DesignKindDatabase:
		r, ok := row.(*model.DatabaseDesign)
		if !ok {
			return fmt.Errorf("store: %s requires *model.DatabaseDesign, got %T", kind, row)
		}
		return s.updateDesignRow(kind, r.ID, map[string]any{
			"database_id": r.DatabaseID, "description": r.Description,
			"tables_json": r.TablesJSON, "ddl_sql": r.DDLSQL, "updated_at": Now(),
		})
	case DesignKindRedisKey:
		r, ok := row.(*model.RedisKeyDesign)
		if !ok {
			return fmt.Errorf("store: %s requires *model.RedisKeyDesign, got %T", kind, row)
		}
		return s.updateDesignRow(kind, r.ID, map[string]any{
			"feature_id": r.FeatureID, "ttl": r.TTL, "value_struct": r.ValueStruct,
			"serialization": r.Serialization, "scenario": r.Scenario,
		})
	default:
		return fmt.Errorf("store: unknown design kind %q", string(kind))
	}
}

// updateDesignRow uniformly persists Updates by id; target row missing -> ErrNotFound.
func (s *Store) updateDesignRow(kind DesignKind, id int64, updates map[string]any) error {
	table, err := kind.table()
	if err != nil {
		return err
	}
	res := s.db.Table(table).Where("id = ?", id).Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteDesign deletes that design kind by id.
func (s *Store) DeleteDesign(kind DesignKind, id int64) error {
	switch kind {
	case DesignKindEnum:
		return s.db.Delete(&model.EnumDesign{}, id).Error
	case DesignKindDatabase:
		return s.db.Delete(&model.DatabaseDesign{}, id).Error
	case DesignKindRedisKey:
		return s.db.Delete(&model.RedisKeyDesign{}, id).Error
	default:
		return fmt.Errorf("store: unknown design kind %q", string(kind))
	}
}

// ConfirmDesign: draft -> confirmed (idempotent; enum/database also write updated_at,
// redis_keys has no such column and writes status only). Target row missing -> ErrNotFound.
func (s *Store) ConfirmDesign(kind DesignKind, id int64) error {
	table, err := kind.table()
	if err != nil {
		return err
	}
	q := fmt.Sprintf("UPDATE %s SET status = ?", table)
	args := []any{designStatusConfirmed}
	if kind != DesignKindRedisKey {
		q += ", updated_at = ?"
		args = append(args, Now())
	}
	q += " WHERE id = ?"
	args = append(args, id)
	res := s.db.Exec(q, args...)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// DesignRef is the minimal design-row projection the batch endpoints need: the row id plus repo
// ownership (project-overlay authorization resolves the project from the repo, never from the
// design row itself).
type DesignRef struct {
	ID     int64
	RepoID int64
}

// ListDesignRefs projects id+repo_id for the given ids in ONE query per kind (the batch-confirm
// authorization lookup; missing ids are simply absent from the result).
func (s *Store) ListDesignRefs(kind DesignKind, ids []int64) ([]DesignRef, error) {
	table, err := kind.table()
	if err != nil {
		return nil, err
	}
	var refs []DesignRef
	if err := s.db.Table(table).Select("id", "repo_id").Where("id IN ?", ids).Find(&refs).Error; err != nil {
		return nil, err
	}
	return refs, nil
}

// ConfirmDesignBatch transitions draft -> confirmed for many ids across kinds in ONE transaction
// (spec D2: all kinds commit or roll back together). Per kind it runs the idempotent bulk form of
// ConfirmDesign — UPDATE ... SET status='confirmed' WHERE id IN (...) AND status='draft' RETURNING
// id — so rows already confirmed (or nonexistent) are untouched and a concurrent single confirm on
// the same id can never double-transition (the draft guard IS the transition). The UPDATE is the
// transaction's first statement per kind: it takes SQLite's write lock outright (busy_timeout
// applies), never upgrading a read snapshot — a SELECT-then-UPDATE shape would deadlock as
// "database is locked" under concurrent single confirms (snapshot upgrades ignore busy_timeout).
// RETURNING yields exactly the transitioning ids (rows-affected alone cannot say WHICH ids
// confirmed, and the per-id audit needs the outcome). Returns, per kind, the ids that actually
// transitioned; the caller derives skipped = eligible minus confirmed. Unknown kinds roll the
// whole batch back.
func (s *Store) ConfirmDesignBatch(batches map[DesignKind][]int64) (map[DesignKind][]int64, error) {
	out := make(map[DesignKind][]int64, len(batches))
	err := s.db.Transaction(func(tx *gorm.DB) error {
		for kind, ids := range batches {
			if len(ids) == 0 {
				continue
			}
			table, err := kind.table()
			if err != nil {
				return err
			}
			q := fmt.Sprintf("UPDATE %s SET status = ?", table)
			args := []any{designStatusConfirmed}
			if kind != DesignKindRedisKey {
				q += ", updated_at = ?" // redis_keys has no updated_at column (ConfirmDesign parity)
				args = append(args, Now())
			}
			q += " WHERE id IN ? AND status = ? RETURNING id"
			args = append(args, ids, designStatusDraft)
			var confirmed []int64
			if err := tx.Raw(q, args...).Scan(&confirmed).Error; err != nil {
				return err
			}
			if len(confirmed) > 0 {
				out[kind] = confirmed
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
