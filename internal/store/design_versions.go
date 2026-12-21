// design_versions.go: the version chain for every design. A design (identified by the DS#### key
// of its first version) owns one content row per version. Creating a new version clones (or takes
// AI-authored content for) the current confirmed version and marks every older version non-current;
// their status stays confirmed, so no manual deprecate or back-to-draft action exists.
package store

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"sentia/internal/keys"
	"sentia/internal/model"
)

// UpsertActionVersionCreated is returned when an AI draft upsert hits an already-confirmed design
// and therefore starts a new version instead of skipping it.
const UpsertActionVersionCreated = "version_created"

// ErrDesignNoConfirmedVersion is returned when a new version is requested for a
// chain with no confirmed version (spec §5.1: a confirmed version is required).
var ErrDesignNoConfirmedVersion = errors.New("store: design has no confirmed version")

// designNaturalKey groups content rows that belong to the same design. Missing source rows
// (tombstones) get a private key so they never join another design's chain.
func (s *Store) designNaturalKey(kind string, refID int64) (string, error) {
	dk, ok := DesignKindOfRegistry(kind)
	if !ok {
		return fmt.Sprintf("api:%d", refID), nil
	}
	table, err := dk.table()
	if err != nil {
		return "", err
	}
	switch dk {
	case DesignKindEnum:
		var r model.EnumDesign
		if err := s.db.Table(table).Where("id = ?", refID).First(&r).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Sprintf("enum:missing:%d", refID), nil
			}
			return "", err
		}
		return fmt.Sprintf("enum:%d:%s", r.RepoID, r.Code), nil
	case DesignKindDatabase:
		var r model.DatabaseDesign
		if err := s.db.Table(table).Where("id = ?", refID).First(&r).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Sprintf("db:missing:%d", refID), nil
			}
			return "", err
		}
		return fmt.Sprintf("db:%d:%s", r.RepoID, r.Name), nil
	case DesignKindRedisKey:
		var r model.RedisKeyDesign
		if err := s.db.Table(table).Where("id = ?", refID).First(&r).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Sprintf("cache:missing:%d", refID), nil
			}
			return "", err
		}
		return fmt.Sprintf("cache:%d:%s", r.RepoID, r.KeyPattern), nil
	}
	return "", fmt.Errorf("store: unknown design kind %q", kind)
}

// EnsureDesignVersions lazily backfills the chain for every registry row. Idempotent: existing
// chains are reused, only new content rows get a version row. Legacy status literals are
// normalized here so reads never expose human_confirmed/rejected/deprecated.
func (s *Store) EnsureDesignVersions() error {
	if err := s.EnsureDesignRegistry(); err != nil {
		return err
	}
	var regs []model.DesignRegistry
	if err := s.db.Order("id ASC").Find(&regs).Error; err != nil {
		return err
	}
	var existing []model.DesignVersion
	if err := s.db.Find(&existing).Error; err != nil {
		return err
	}
	chainOfRef := map[string]string{}
	haveVersion := map[string]bool{}
	for _, v := range existing {
		chainOfRef[fmt.Sprintf("%s/%d", v.Kind, v.RefID)] = v.DesignID
		haveVersion[fmt.Sprintf("%s/%d", v.DesignID, v.Version)] = true
	}
	type chain struct {
		designID string
		kind     string
		rows     []model.DesignRegistry
	}
	groups := map[string]*chain{}
	order := []string{}
	for _, r := range regs {
		key, err := s.designNaturalKey(r.Kind, r.RefID)
		if err != nil {
			return err
		}
		c, ok := groups[key]
		if !ok {
			id := r.DesignID
			if known, ok := chainOfRef[fmt.Sprintf("%s/%d", r.Kind, r.RefID)]; ok {
				id = known
			}
			c = &chain{designID: id, kind: r.Kind}
			groups[key] = c
			order = append(order, key)
		}
		c.rows = append(c.rows, r)
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		stamp := Now()
		for _, key := range order {
			c := groups[key]
			currentRef := int64(0)
			for _, r := range c.rows {
				status := NormalizeDesignStatus(r.Status)
				if status == legacyDesignStatusRetired {
					continue // retired legacy rows must not resurrect as current designs
				}
				if status == DesignStatusConfirmed {
					currentRef = r.RefID
				}
			}
			if currentRef == 0 {
				for _, r := range c.rows {
					if NormalizeDesignStatus(r.Status) != legacyDesignStatusRetired {
						currentRef = r.RefID
					}
				}
			}
			for i, r := range c.rows {
				n := i + 1
				status := NormalizeDesignStatus(r.Status)
				vkey := fmt.Sprintf("%s/%d", c.designID, n)
				if !haveVersion[vkey] {
					row := model.DesignVersion{
						DesignID: c.designID, Kind: c.kind, Version: n, RefID: r.RefID,
						Status: status, Source: r.Source, IsCurrent: r.RefID == currentRef,
						CreatedAt: stamp, UpdatedAt: stamp,
					}
					if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
						return err
					}
					haveVersion[vkey] = true
				}
				updates := map[string]any{
					"status": status, "version": n, "is_current": r.RefID == currentRef,
				}
				if status != r.Status {
					updates["updated_at"] = stamp
				}
				if err := tx.Model(&model.DesignRegistry{}).Where("id = ?", r.ID).Updates(updates).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// ListDesignVersions returns one design's chain in ascending version order. The argument may be
// any DS key in the chain; it is resolved to the chain identity first.
func (s *Store) ListDesignVersions(designID string) ([]model.DesignVersion, error) {
	chainID, err := s.designChainID(designID)
	if err != nil {
		return nil, err
	}
	out := []model.DesignVersion{}
	if err := s.db.Where("design_id = ?", chainID).Order("version ASC").Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// ListAllDesignVersions lists every version row, ordered by chain then version.
func (s *Store) ListAllDesignVersions() ([]model.DesignVersion, error) {
	out := []model.DesignVersion{}
	if err := s.db.Order("design_id ASC, version ASC").Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// RegistryOfVersion resolves the registry identity row behind a version row.
func (s *Store) RegistryOfVersion(versionID int64) (*model.DesignRegistry, error) {
	v, err := s.GetDesignVersion(versionID)
	if err != nil {
		return nil, err
	}
	var r model.DesignRegistry
	if err := s.db.Where("kind = ? AND ref_id = ?", v.Kind, v.RefID).First(&r).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &r, nil
}

// DesignVersionSummary is the AI-facing projection: one version plus its design title and the
// DS key addressing that version in the UI.
type DesignVersionSummary struct {
	DesignID         string `json:"design_id"`
	RegistryDesignID string `json:"registry_design_id"`
	Kind             string `json:"kind"`
	Version          int    `json:"version"`
	RefID            int64  `json:"ref_id"`
	Status           string `json:"status"`
	Source           string `json:"source"`
	IsCurrent        bool   `json:"is_current"`
	Title            string `json:"title"`
	RepoID           int64  `json:"repo_id"`
}

// ListDesignVersionSummaries lists version chains for AI perception. repoID <= 0 means all repos;
// designID filters to one chain.
func (s *Store) ListDesignVersionSummaries(repoID int64, designID string) ([]DesignVersionSummary, error) {
	if err := s.EnsureDesignVersions(); err != nil {
		return nil, err
	}
	q := s.db.Model(&model.DesignVersion{})
	if designID != "" {
		chainID, err := s.designChainID(designID)
		if err != nil {
			return nil, err
		}
		q = q.Where("design_id = ?", chainID)
	}
	var vs []model.DesignVersion
	if err := q.Order("design_id ASC, version ASC").Find(&vs).Error; err != nil {
		return nil, err
	}
	out := []DesignVersionSummary{}
	for _, v := range vs {
		title, rid := s.designVersionTitle(v.Kind, v.RefID)
		if repoID > 0 && rid != repoID {
			continue
		}
		out = append(out, DesignVersionSummary{
			DesignID: v.DesignID, RegistryDesignID: registryDesignID(s.db, v.Kind, v.RefID),
			Kind: v.Kind, Version: v.Version, RefID: v.RefID, Status: v.Status,
			Source: v.Source, IsCurrent: v.IsCurrent, Title: title, RepoID: rid,
		})
	}
	return out, nil
}

func registryDesignID(db *gorm.DB, kind string, refID int64) string {
	var r model.DesignRegistry
	if err := db.Where("kind = ? AND ref_id = ?", kind, refID).First(&r).Error; err != nil {
		return ""
	}
	return r.DesignID
}

// designVersionTitle reads the human-facing name and owning repo of a content row.
func (s *Store) designVersionTitle(kind string, refID int64) (string, int64) {
	dk, ok := DesignKindOfRegistry(kind)
	if !ok {
		return fmt.Sprintf("API #%d", refID), 0
	}
	table, err := dk.table()
	if err != nil {
		return "", 0
	}
	switch dk {
	case DesignKindEnum:
		var r model.EnumDesign
		if err := s.db.Table(table).Where("id = ?", refID).First(&r).Error; err == nil {
			return r.Code, r.RepoID
		}
	case DesignKindDatabase:
		var r model.DatabaseDesign
		if err := s.db.Table(table).Where("id = ?", refID).First(&r).Error; err == nil {
			return r.Name, r.RepoID
		}
	case DesignKindRedisKey:
		var r model.RedisKeyDesign
		if err := s.db.Table(table).Where("id = ?", refID).First(&r).Error; err == nil {
			return r.KeyPattern, r.RepoID
		}
	}
	return "", 0
}

// FindDesignByNaturalKey returns the first content row id for a natural key, optionally filtered
// by projected status literal ("draft" / "confirmed"). Zero means no match.
func (s *Store) FindDesignByNaturalKey(kind DesignKind, key map[string]any, status string) (int64, error) {
	table, err := kind.table()
	if err != nil {
		return 0, err
	}
	q := s.db.Table(table).Where(key)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var ids []int64
	if err := q.Order("id ASC").Pluck("id", &ids).Error; err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}
	return ids[0], nil
}

// CreateDesignVersionForAI starts a new draft version on the design owning this confirmed content
// row. Used by the MCP create-version tool and by AI draft upserts.
func (s *Store) CreateDesignVersionForAI(slug string, refID int64, row any) (*model.DesignVersion, int64, error) {
	if err := s.EnsureDesignVersions(); err != nil {
		return nil, 0, err
	}
	// The caller resolved a confirmed content row through a legacy confirm path;
	// mirror that fact into the version chain before it becomes the new base.
	if err := s.SyncDesignRegistryStatuses(slug, []int64{refID}, DesignStatusConfirmed); err != nil {
		return nil, 0, err
	}
	var reg model.DesignRegistry
	if err := s.db.Where("kind = ? AND ref_id = ?", slug, refID).First(&reg).Error; err != nil {
		return nil, 0, err
	}
	return s.CreateDesignVersion(reg.DesignID, row)
}

// designChainID resolves a DS key to its chain identity.
func (s *Store) designChainID(designID string) (string, error) {
	var v model.DesignVersion
	if err := s.db.Where("design_id = ?", designID).First(&v).Error; err == nil {
		return v.DesignID, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", err
	}
	var r model.DesignRegistry
	if err := s.db.Where("design_id = ?", designID).First(&r).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", ErrNotFound
		}
		return "", err
	}
	if err := s.db.Where("kind = ? AND ref_id = ?", r.Kind, r.RefID).First(&v).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", ErrNotFound
		}
		return "", err
	}
	return v.DesignID, nil
}

// GetDesignVersion resolves a version row by primary key.
func (s *Store) GetDesignVersion(id int64) (*model.DesignVersion, error) {
	var v model.DesignVersion
	if err := s.db.First(&v, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &v, nil
}

// CreateDesignVersion starts a new draft version on top of the design's current confirmed
// version. row may be nil (clone the base content) or a *model.EnumDesign / *model.DatabaseDesign
// / *model.RedisKeyDesign carrying AI-authored content for the same natural key. Returns the new
// version row and the new content row id.
func (s *Store) CreateDesignVersion(designID string, row any) (*model.DesignVersion, int64, error) {
	chainID, err := s.designChainID(designID)
	if err != nil {
		return nil, 0, err
	}
	versions, err := s.ListDesignVersions(chainID)
	if err != nil {
		return nil, 0, err
	}
	if len(versions) == 0 {
		return nil, 0, ErrNotFound
	}
	var base *model.DesignVersion
	for i := range versions {
		if versions[i].Status == DesignStatusConfirmed {
			base = &versions[i]
		}
	}
	if base == nil {
		return nil, 0, ErrDesignNoConfirmedVersion
	}
	kind, ok := DesignKindOfRegistry(base.Kind)
	if !ok {
		return nil, 0, fmt.Errorf("store: api designs have no local content row to version")
	}
	content, err := s.newVersionContent(kind, base.RefID, row)
	if err != nil {
		return nil, 0, err
	}
	var out *model.DesignVersion
	var refID int64
	err = s.db.Transaction(func(tx *gorm.DB) error {
		stamp := Now()
		var source string
		switch r := content.(type) {
		case *model.EnumDesign:
			if err := tx.Create(r).Error; err != nil {
				return err
			}
			refID, source = r.ID, r.Source
		case *model.DatabaseDesign:
			if err := tx.Create(r).Error; err != nil {
				return err
			}
			refID, source = r.ID, r.Source
		case *model.RedisKeyDesign:
			if err := tx.Create(r).Error; err != nil {
				return err
			}
			refID, source = r.ID, r.Source
		}
		if source == "" {
			source = designSourceManual
		}
		key, err := keys.Next(tx, keys.PrefixDesign)
		if err != nil {
			return err
		}
		n := len(versions) + 1
		reg := model.DesignRegistry{
			DesignID: key, Kind: base.Kind, RefID: refID, Status: DesignStatusDraft,
			Source: source, Version: n, IsCurrent: true, CreatedAt: stamp, UpdatedAt: stamp,
		}
		if err := tx.Create(&reg).Error; err != nil {
			return err
		}
		v := model.DesignVersion{
			DesignID: chainID, Kind: base.Kind, Version: n, RefID: refID,
			Status: DesignStatusDraft, Source: source, IsCurrent: true,
			CreatedAt: stamp, UpdatedAt: stamp,
		}
		if err := tx.Create(&v).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.DesignVersion{}).Where("design_id = ? AND id <> ?", chainID, v.ID).
			Updates(map[string]any{"is_current": false, "updated_at": stamp}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.DesignRegistry{}).
			Where("design_id IN ?", chainRegistryKeys(tx, chainID)).
			Where("id <> ?", reg.ID).
			Updates(map[string]any{"is_current": false, "updated_at": stamp}).Error; err != nil {
			return err
		}
		out = &v
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return out, refID, nil
}

// chainRegistryKeys lists the DS keys of a chain's registry rows.
func chainRegistryKeys(tx *gorm.DB, chainID string) []string {
	var vs []model.DesignVersion
	_ = tx.Where("design_id = ?", chainID).Find(&vs).Error
	keysOut := []string{chainID}
	for _, v := range vs {
		var r model.DesignRegistry
		if err := tx.Where("kind = ? AND ref_id = ?", v.Kind, v.RefID).First(&r).Error; err == nil {
			keysOut = append(keysOut, r.DesignID)
		}
	}
	return keysOut
}

// newVersionContent builds the content row for a new version.
func (s *Store) newVersionContent(kind DesignKind, baseRef int64, row any) (any, error) {
	switch kind {
	case DesignKindEnum:
		var out model.EnumDesign
		if row == nil {
			if err := s.db.First(&out, baseRef).Error; err != nil {
				return nil, err
			}
			out.Source = designSourceManual
		} else {
			r, ok := row.(*model.EnumDesign)
			if !ok {
				return nil, fmt.Errorf("store: enum version requires *model.EnumDesign, got %T", row)
			}
			out = *r
		}
		out.ID, out.Status, out.CreatedAt, out.UpdatedAt = 0, designStatusDraft, Now(), Now()
		return &out, nil
	case DesignKindDatabase:
		var out model.DatabaseDesign
		if row == nil {
			if err := s.db.First(&out, baseRef).Error; err != nil {
				return nil, err
			}
			out.Source = designSourceManual
		} else {
			r, ok := row.(*model.DatabaseDesign)
			if !ok {
				return nil, fmt.Errorf("store: database version requires *model.DatabaseDesign, got %T", row)
			}
			out = *r
		}
		out.ID, out.Status, out.CreatedAt, out.UpdatedAt = 0, designStatusDraft, Now(), Now()
		return &out, nil
	case DesignKindRedisKey:
		var out model.RedisKeyDesign
		if row == nil {
			if err := s.db.First(&out, baseRef).Error; err != nil {
				return nil, err
			}
			out.Source = designSourceManual
		} else {
			r, ok := row.(*model.RedisKeyDesign)
			if !ok {
				return nil, fmt.Errorf("store: redis_key version requires *model.RedisKeyDesign, got %T", row)
			}
			out = *r
		}
		out.ID, out.Status, out.CreatedAt = 0, designStatusDraft, Now()
		return &out, nil
	}
	return nil, fmt.Errorf("store: unknown design kind %q", kind)
}

// ConfirmDesignVersion is the human-triggered confirm button. It is the only path to confirmed;
// the AI surface never calls it. Idempotent on an already-confirmed version.
func (s *Store) ConfirmDesignVersion(id int64) (*model.DesignVersion, error) {
	v, err := s.GetDesignVersion(id)
	if err != nil {
		return nil, err
	}
	if v.Status == DesignStatusConfirmed {
		return v, nil
	}
	if v.Status != DesignStatusDraft && v.Status != DesignStatusInReview {
		return nil, ErrDesignStatusTransition
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		stamp := Now()
		if err := tx.Model(&model.DesignVersion{}).Where("id = ?", id).
			Updates(map[string]any{"status": DesignStatusConfirmed, "is_current": true, "updated_at": stamp}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.DesignVersion{}).Where("design_id = ? AND id <> ?", v.DesignID, id).
			Updates(map[string]any{"is_current": false, "updated_at": stamp}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.DesignRegistry{}).Where("kind = ? AND ref_id = ?", v.Kind, v.RefID).
			Updates(map[string]any{
				"status": DesignStatusConfirmed, "is_current": true, "updated_at": stamp,
			}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.DesignRegistry{}).
			Where("design_id IN ?", chainRegistryKeys(tx, v.DesignID)).
			Where("design_id <> ?", registryKeyOf(tx, v.Kind, v.RefID)).
			Updates(map[string]any{"is_current": false, "updated_at": stamp}).Error; err != nil {
			return err
		}
		return projectVersionStatusToSource(tx, v.Kind, v.RefID, DesignStatusConfirmed, stamp)
	})
	if err != nil {
		return nil, err
	}
	v.Status, v.IsCurrent = DesignStatusConfirmed, true
	return v, nil
}

// SetDesignVersionStatus only supports the "submit for review" step. Confirmation goes through
// ConfirmDesignVersion (the human button); back-to-draft and manual deprecate are removed.
func (s *Store) SetDesignVersionStatus(id int64, next string) (*model.DesignVersion, error) {
	v, err := s.GetDesignVersion(id)
	if err != nil {
		return nil, err
	}
	if !ValidDesignStatus(next) {
		return nil, fmt.Errorf("store: invalid design status %q", next)
	}
	if next == v.Status {
		return v, nil
	}
	if !(v.Status == DesignStatusDraft && next == DesignStatusInReview) {
		return nil, ErrDesignStatusTransition
	}
	stamp := Now()
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.DesignVersion{}).Where("id = ?", id).
			Updates(map[string]any{"status": next, "updated_at": stamp}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.DesignRegistry{}).Where("kind = ? AND ref_id = ?", v.Kind, v.RefID).
			Updates(map[string]any{"status": next, "updated_at": stamp}).Error; err != nil {
			return err
		}
		return projectVersionStatusToSource(tx, v.Kind, v.RefID, next, stamp)
	})
	if err != nil {
		return nil, err
	}
	v.Status = next
	return v, nil
}

// projectVersionStatusToSource keeps the content row's projected literal in sync.
func projectVersionStatusToSource(tx *gorm.DB, kind string, refID int64, status string, stamp time.Time) error {
	dk, ok := DesignKindOfRegistry(kind)
	if !ok {
		return nil
	}
	table, err := dk.table()
	if err != nil {
		return err
	}
	updates := map[string]any{"status": designRowStatusLiteral(status)}
	if dk != DesignKindRedisKey {
		updates["updated_at"] = stamp
	}
	return tx.Table(table).Where("id = ?", refID).Updates(updates).Error
}

// markVersionCurrent moves the chain's is_current flag onto the version owning this content row.
func markVersionCurrent(tx *gorm.DB, kind string, refID int64, stamp time.Time) error {
	var v model.DesignVersion
	if err := tx.Where("kind = ? AND ref_id = ?", kind, refID).First(&v).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil // legacy row outside a chain: nothing to mark
		}
		return err
	}
	if err := tx.Model(&model.DesignVersion{}).Where("id = ?", v.ID).
		Updates(map[string]any{"is_current": true, "updated_at": stamp}).Error; err != nil {
		return err
	}
	if err := tx.Model(&model.DesignVersion{}).Where("design_id = ? AND id <> ?", v.DesignID, v.ID).
		Updates(map[string]any{"is_current": false, "updated_at": stamp}).Error; err != nil {
		return err
	}
	keysOut := chainRegistryKeys(tx, v.DesignID)
	currentKey := registryKeyOf(tx, kind, refID)
	if err := tx.Model(&model.DesignRegistry{}).Where("design_id = ?", currentKey).
		Updates(map[string]any{"is_current": true, "updated_at": stamp}).Error; err != nil {
		return err
	}
	if len(keysOut) > 0 {
		return tx.Model(&model.DesignRegistry{}).Where("design_id IN ?", keysOut).
			Where("design_id <> ?", currentKey).
			Updates(map[string]any{"is_current": false, "updated_at": stamp}).Error
	}
	return nil
}

func registryKeyOf(tx *gorm.DB, kind string, refID int64) string {
	var r model.DesignRegistry
	if err := tx.Where("kind = ? AND ref_id = ?", kind, refID).First(&r).Error; err != nil {
		return ""
	}
	return r.DesignID
}
