// designs_handlers.go: databases/snapshots, redis-key designs and the design-material v2 CRUD (enum/database).
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"sentia/internal/ddl"
	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// ---------- A4 Databases ----------

func (s *Server) handleDatabases(c *fiber.Ctx) error {
	list, err := s.St.ListDatabases()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleCreateDatabase(c *fiber.Ctx) error {
	// Materials domain (sidebar IA spec §3/D4): datasource CRUD was entity:write (+ project-overlay fallback for
	// repo-attached datasources) — now material:write, one global decision (admin + project_admin). The overlay
	// fallback is gone with the action: owner/maintainer overlays carry no material:write rows (spec D4 narrowing).
	u, err := s.require(c, "material:write")
	if err != nil {
		return err
	}
	var body struct {
		model.Database
		DSN string `json:"dsn"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if strings.TrimSpace(body.Name) == "" {
		return bodyErr(c, errors.New("database name must not be empty"))
	}
	if body.RepoID == 0 {
		return bodyErr(c, errors.New("must select an owning repo"))
	}
	dsnEnc, err := s.Vault.Encrypt(body.DSN)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	if err := s.St.CreateDatabase(&body.Database, dsnEnc); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "database.create", "database", body.Database.ID, body.Name)
	s.touchGraph()
	// D4: databases are sensitive materials; search is limited to ops/arch/admin.
	s.St.IndexEntity(store.ChunkSource{
		EntityType: "database", EntityID: body.Database.ID,
		Title:        "数据库 " + body.Name,
		Text:         fmt.Sprintf("数据库 %s（%s），所属代码库 ID %d", body.Name, body.Database.DBType, body.RepoID),
		AllowedRoles: []string{"operations", "architect", "admin"},
	})
	return c.JSON(body.Database)
}

func (s *Server) handleDeleteDatabase(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.require(c, "material:write") // materials domain (spec §3/D4): was entity:write via project overlay
	if err != nil {
		return err
	}
	if err := s.St.DeleteDatabase(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "database.delete", "database", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleSnapshot(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "entity:write", s.projectOfDatabase(id))
	if err != nil {
		return err
	}
	dbType, err := s.St.DatabaseType(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.SNAPSHOT_NOT_FOUND)
	}
	dsnEnc, err := s.St.DatabaseDSNEnc(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.SNAPSHOT_NOT_FOUND)
	}
	dsn, err := s.Vault.Decrypt(dsnEnc)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	snap, err := ddl.SnapshotDB(dbType, dsn)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.UPSTREAM_UNAVAILABLE, err)
	}
	ver, diffJSON, err := s.St.SaveSnapshot(id, snap)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "database.snapshot", "database", id, fmt.Sprintf("version=%d", ver))
	return c.JSON(fiber.Map{"version": ver, "diff": json.RawMessage(diffJSON)})
}

func (s *Server) handleSnapshots(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.St.ListSnapshots(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleDiffs(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.St.ListDiffs(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleRedisKeys(c *fiber.Ctx) error {
	repoID, _ := strconv.ParseInt(c.Query("repo_id"), 10, 64)
	list, err := s.St.ListRedisKeys(repoID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

func (s *Server) handleCreateRedisKey(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	var k model.RedisKeyDesign
	if err := c.BodyParser(&k); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.CreateRedisKey(&k); err != nil {
		return bodyErr(c, err)
	}
	s.indexRedisKey(&k)
	s.St.Audit(u.ID, u.Name, "rediskey.create", "redis_key", k.ID, k.KeyPattern)
	s.touchGraph()
	return c.JSON(k)
}

// indexRedisKey (re)writes the vector-index entry of a redis key design (delete-then-insert semantics
// live in IndexEntity). Shared by the legacy create and the Task-10 PUT so the index text format has
// exactly one source.
func (s *Server) indexRedisKey(k *model.RedisKeyDesign) {
	s.St.IndexEntity(store.ChunkSource{EntityType: "redis_key", EntityID: k.ID,
		Title: "Redis key " + k.KeyPattern,
		Text:  fmt.Sprintf("key=%s ttl=%s value=%s 序列化=%s 场景=%s feature_id=%d", k.KeyPattern, k.TTL, k.ValueStruct, k.Serialization, k.Scenario, k.FeatureID)})
}

// handleUpdateRedisKey full-replaces a redis key design's content fields (legacy-family PUT, spec
// D5 §4.4): same body as POST create, isomorphic to handleUpdateDesign — entity:write + project
// overlay judged against the current repo's project, repo ownership and the natural key
// (repo_id, key_pattern) immutable, status/source untouched (status transitions go through
// confirm/reject; a confirmed row stays editable, same as the generic designs). The vector index is
// re-synced to the persisted content after the update.
func (s *Server) handleUpdateRedisKey(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	cur := s.getDesignOr404(c, store.DesignKindRedisKey, id)
	if cur == nil {
		return nil
	}
	u, err := s.requireProject(c, "entity:write", s.projectOfDesign(cur))
	if err != nil {
		return err
	}
	var k model.RedisKeyDesign
	if err := c.BodyParser(&k); err != nil {
		return bodyErr(c, err)
	}
	// Repo ownership must not change via PUT (same guard as handleUpdateDesign): authorization is
	// judged against the current repo's project, and a swap would land writes in an unauthorized project.
	if _, curRepoID := redisKeyRowRef(cur); k.RepoID != curRepoID {
		return bodyErr(c, errors.New("changing the owning repo is not allowed"))
	}
	k.ID = id
	if err := s.St.UpdateDesign(store.DesignKindRedisKey, &k); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
		}
		return bodyErr(c, err)
	}
	// Index sync off the persisted row: the update keeps the natural key, so the title/key segment
	// comes from the current row and the content fields from the submitted body.
	curKey, _ := redisKeyRowRef(cur)
	k.KeyPattern = curKey
	s.indexRedisKey(&k)
	s.St.Audit(u.ID, u.Name, "design.update", "redis_key", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// handleGetRedisKey: single cache design (detail page). The cache family is the only one that
// lacked a GET-by-id; enum/database have one through mountDesignRoutes. Missing -> DESIGN_NOT_FOUND.
func (s *Server) handleGetRedisKey(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	row := s.getDesignOr404(c, store.DesignKindRedisKey, id)
	if row == nil {
		return nil
	}
	return c.JSON(row)
}

// handleConfirmRedisKey finalizes a redis key draft (same shape as handleConfirmDesign, redis kind):
// status draft -> confirmed and the DEFINES(repo->redis_key) edge lands via the rebuild. Confirming
// an already-confirmed row rewrites the same status — an idempotent success, not an error.
func (s *Server) handleConfirmRedisKey(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	cur := s.getDesignOr404(c, store.DesignKindRedisKey, id)
	if cur == nil {
		return nil
	}
	u, err := s.requireProject(c, "entity:write", s.projectOfDesign(cur))
	if err != nil {
		return err
	}
	if err := s.St.ConfirmDesign(store.DesignKindRedisKey, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	// Mirror the transition into the unified status registry (best effort: the row is already
	// committed; a failed mirror is reconciled on the next registry write).
	_ = s.St.SyncDesignRegistryStatuses("cache", []int64{id}, store.DesignStatusHumanConfirmed)
	name, _ := redisKeyRowRef(cur)
	s.St.Audit(u.ID, u.Name, "design.confirm", "redis_key", id, name)
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// handleRejectRedisKey: rejection = hard delete (discard a draft or revert a confirmed entry, same
// as the generic handleRejectDesign) plus the legacy delete's index side effect — the vector-index
// entry is removed with RemoveIndex and the DEFINES edge disappears via the rebuild; missing -> 404.
func (s *Server) handleRejectRedisKey(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	cur := s.getDesignOr404(c, store.DesignKindRedisKey, id)
	if cur == nil {
		return nil
	}
	u, err := s.requireProject(c, "entity:write", s.projectOfDesign(cur))
	if err != nil {
		return err
	}
	// Register the tombstone BEFORE deleting the source row: the mirror issues the DS key from
	// the still-existing row, then marks it rejected. Rejection keeps the design's identity.
	_ = s.St.SyncDesignRegistryStatuses("cache", []int64{id}, store.DesignStatusRejected)
	if err := s.St.DeleteDesign(store.DesignKindRedisKey, id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.RemoveIndex("redis_key", id)
	name, _ := redisKeyRowRef(cur)
	s.St.Audit(u.ID, u.Name, "design.reject", "redis_key", id, name)
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// redisKeyRowRef: (key_pattern, repo_id) digest of a redis-key design row — the redis analogue of
// designRowRef (zeros on a type mismatch; getDesignOr404 guarantees the type for this kind).
func redisKeyRowRef(row any) (name string, repoID int64) {
	if r, ok := row.(*model.RedisKeyDesign); ok {
		return r.KeyPattern, r.RepoID
	}
	return "", 0
}

func (s *Server) handleDeleteRedisKey(c *fiber.Ctx) error {
	u, err := s.require(c, "entity:write")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	if err := s.St.DeleteRedisKey(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.RemoveIndex("redis_key", id)
	s.St.Audit(u.ID, u.Name, "rediskey.delete", "redis_key", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}

// ---------- Design materials v2 (Task 6: enum / database design CRUD + confirm/reject) ----------

// mountCacheRoutes registers the cache design (redis key) handler set under the canonical
// /design/cache prefix: the list, CRUD and the confirm/reject pair (spec D5 §4.4 semantics).
// The legacy /redis-keys surface was removed outright (user ruling 2026-11-17: no dual-mount,
// no redirect — direct cutover).
func (s *Server) mountCacheRoutes(api fiber.Router, prefix string) {
	api.Get(prefix, s.handleRedisKeys)
	api.Get(prefix+"/:id", s.handleGetRedisKey)
	api.Post(prefix, s.handleCreateRedisKey)
	api.Put(prefix+"/:id", s.handleUpdateRedisKey)
	api.Delete(prefix+"/:id", s.handleDeleteRedisKey)
	api.Post(prefix+"/:id/confirm", s.handleConfirmRedisKey)
	api.Post(prefix+"/:id/reject", s.handleRejectRedisKey)
}

// mountDesignRoutes: one handler set dispatches to the two tables via the kind parameter.
func (s *Server) mountDesignRoutes(api fiber.Router, prefix string, kind store.DesignKind) {
	api.Get(prefix, s.handleListDesigns(kind))
	api.Post(prefix, s.handleCreateDesign(kind))
	api.Get(prefix+"/:id", s.handleGetDesign(kind))
	api.Put(prefix+"/:id", s.handleUpdateDesign(kind))
	api.Delete(prefix+"/:id", s.handleDeleteDesign(kind))
	api.Post(prefix+"/:id/confirm", s.handleConfirmDesign(kind))
	api.Post(prefix+"/:id/reject", s.handleRejectDesign(kind))
}

// parseDesignBody parses the create/update body per kind (enum/database shapes),
// returning the row pointer (store method input) plus repo ownership and the natural-key name (for validation/audit).
func parseDesignBody(kind store.DesignKind, c *fiber.Ctx) (row any, repoID int64, name string, err error) {
	switch kind {
	case store.DesignKindEnum:
		var r model.EnumDesign
		if err = c.BodyParser(&r); err != nil {
			return
		}
		row, repoID, name = &r, r.RepoID, r.Code
	case store.DesignKindDatabase:
		var r model.DatabaseDesign
		if err = c.BodyParser(&r); err != nil {
			return
		}
		row, repoID, name = &r, r.RepoID, r.Name
	default:
		err = fmt.Errorf("unknown design kind %q", string(kind))
	}
	return
}

// designRowRef is a row digest: name for audit detail + RepoID for write-path project lookup.
func designRowRef(row any) (name string, repoID int64) {
	switch r := row.(type) {
	case *model.EnumDesign:
		return r.Code, r.RepoID
	case *model.DatabaseDesign:
		return r.Name, r.RepoID
	}
	return "", 0
}

// designEntityType: audit/graph entity name (matches the table name).
func designEntityType(kind store.DesignKind) string {
	switch kind {
	case store.DesignKindEnum:
		return "enum_design"
	case store.DesignKindDatabase:
		return "database_design"
	}
	return string(kind)
}

// isUniqueViolation detects a SQLite unique-constraint violation (duplicate design natural key -> 409).
func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// getDesignOr404 fetches a design row by kind+id; on missing/DB error it writes the response and returns nil.
func (s *Server) getDesignOr404(c *fiber.Ctx, kind store.DesignKind, id int64) any {
	row, err := s.St.GetDesign(kind, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			_ = errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
		} else {
			_ = errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		return nil
	}
	return row
}

// handleListDesigns: list (?repo_id= filter); read side needs only login + feature:read.
func (s *Server) handleListDesigns(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		repoID, _ := strconv.ParseInt(c.Query("repo_id"), 10, 64)
		list, err := s.St.ListDesigns(kind, repoID)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		return c.JSON(list)
	}
}

// handleGetDesign: single design; 404 when missing.
func (s *Server) handleGetDesign(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, err := idParam(c, "id")
		if err != nil {
			return bodyErr(c, err)
		}
		row := s.getDesignOr404(c, kind, id)
		if row == nil {
			return nil
		}
		return c.JSON(row)
	}
}

// handleCreateDesign creates a design manually (defaults confirmed/manual): global entity:write,
// or project-overlay authorization scoped to the repo's project; duplicate natural key -> 409.
func (s *Server) handleCreateDesign(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		u, err := s.require(c, "entity:write")
		if err != nil {
			return err
		}
		row, repoID, name, err := parseDesignBody(kind, c)
		if err != nil {
			return bodyErr(c, err)
		}
		if repoID == 0 {
			return bodyErr(c, errors.New("must select an owning repo"))
		}
		if strings.TrimSpace(name) == "" {
			return bodyErr(c, errors.New("name must not be empty"))
		}
		// Same as datasource creation: overlay-granted authorization is scoped to the repo's project
		if !s.St.Allowed(u, "entity:write") {
			if _, err := s.requireProject(c, "entity:write", s.projectOfRepo(repoID)); err != nil {
				return err
			}
		}
		if err := s.St.CreateDesign(kind, row); err != nil {
			if isUniqueViolation(err) {
				return errcode.FailWrap(c, err, errcode.DESIGN_DUPLICATE_KEY)
			}
			return bodyErr(c, err)
		}
		s.St.Audit(u.ID, u.Name, "design.create", designEntityType(kind), designRowID(row), name)
		s.touchGraph() // manual entry is born confirmed: the DEFINES edge lands via the rebuild
		return c.JSON(row)
	}
}

// handleUpdateDesign updates content fields (status/source untouched; those go through confirm/reject).
func (s *Server) handleUpdateDesign(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, _ := idParam(c, "id")
		cur := s.getDesignOr404(c, kind, id)
		if cur == nil {
			return nil
		}
		u, err := s.requireProject(c, "entity:write", s.projectOfDesign(cur))
		if err != nil {
			return err
		}
		row, newRepoID, _, err := parseDesignBody(kind, c)
		if err != nil {
			return bodyErr(c, err)
		}
		// Repo ownership must not change via PUT: authorization is judged against the current repo's project, and allowing
		// a swap would land writes in an unauthorized project (a project-overlay write moving the repo somewhere it has no rights). Same-value submits are unaffected.
		if _, curRepoID := designRowRef(cur); newRepoID != curRepoID {
			return bodyErr(c, errors.New("changing the owning repo is not allowed"))
		}
		switch r := row.(type) {
		case *model.EnumDesign:
			r.ID = id
		case *model.DatabaseDesign:
			r.ID = id
		}
		if err := s.St.UpdateDesign(kind, row); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
			}
			if isUniqueViolation(err) {
				return errcode.FailWrap(c, err, errcode.DESIGN_DUPLICATE_KEY)
			}
			return bodyErr(c, err)
		}
		s.St.Audit(u.ID, u.Name, "design.update", designEntityType(kind), id, "")
		s.touchGraph() // name changes propagate to graph node names
		return c.JSON(fiber.Map{"ok": true})
	}
}

// handleDeleteDesign deletes a design. Task-5 DeleteDesign silently returns nil for missing ids,
// so pre-check with GetDesign here: missing -> 404 (consistent with the other CRUD error mappings, and
// the project lookup needs the row anyway).
func (s *Server) handleDeleteDesign(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, _ := idParam(c, "id")
		cur := s.getDesignOr404(c, kind, id)
		if cur == nil {
			return nil
		}
		u, err := s.requireProject(c, "entity:write", s.projectOfDesign(cur))
		if err != nil {
			return err
		}
		if err := s.St.DeleteDesign(kind, id); err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		s.St.Audit(u.ID, u.Name, "design.delete", designEntityType(kind), id, "")
		s.touchGraph() // the confirmed design's DEFINES edge is removed by the rebuild
		return c.JSON(fiber.Map{"ok": true})
	}
}

// handleConfirmDesign finalizes a draft: the DEFINES(repo->design) edge lands via the rebuild (idempotent).
func (s *Server) handleConfirmDesign(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, _ := idParam(c, "id")
		cur := s.getDesignOr404(c, kind, id)
		if cur == nil {
			return nil
		}
		u, err := s.requireProject(c, "entity:write", s.projectOfDesign(cur))
		if err != nil {
			return err
		}
		if err := s.St.ConfirmDesign(kind, id); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
			}
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		_ = s.St.SyncDesignRegistryStatuses(store.RegistrySlugOf(kind), []int64{id}, store.DesignStatusHumanConfirmed)
		name, _ := designRowRef(cur)
		s.St.Audit(u.ID, u.Name, "design.confirm", designEntityType(kind), id, name)
		s.touchGraph()
		return c.JSON(fiber.Map{"ok": true})
	}
}

// handleRejectDesign: rejection = row deletion (discard a draft or revert a confirmed design);
// the DEFINES edge is removed by the rebuild; missing -> 404.
func (s *Server) handleRejectDesign(kind store.DesignKind) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, _ := idParam(c, "id")
		cur := s.getDesignOr404(c, kind, id)
		if cur == nil {
			return nil
		}
		u, err := s.requireProject(c, "entity:write", s.projectOfDesign(cur))
		if err != nil {
			return err
		}
		// Register the tombstone BEFORE deleting the source row (see handleRejectRedisKey).
		_ = s.St.SyncDesignRegistryStatuses(store.RegistrySlugOf(kind), []int64{id}, store.DesignStatusRejected)
		if err := s.St.DeleteDesign(kind, id); err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		name, _ := designRowRef(cur)
		s.St.Audit(u.ID, u.Name, "design.reject", designEntityType(kind), id, name)
		s.touchGraph()
		return c.JSON(fiber.Map{"ok": true})
	}
}

// Per-id design.confirm audit details of the batch endpoint: the outcome of the id inside the
// batch (the single-confirm family audits the design name; the batch summary row carries the
// aggregate instead).
const (
	confirmOutcomeConfirmed = "confirmed"
	confirmOutcomeSkipped   = "skipped"
)

// handleConfirmDesignBatch finalizes many design drafts in ONE transaction (spec D2, Task 13):
// POST /api/designs/confirm-batch {items:[{kind, ids}]}, kind ∈ enum|database|redis_key. Every id
// passes the SAME entity:write + project-overlay gate as the single confirms, resolved with
// batched lookups (one id+repo projection per kind, one ProjectsOfRepos, one memoized overlay
// decision per DISTINCT project; a globally entitled caller skips the lookups entirely). A denied
// id is excluded and reported in the forbidden breakdown instead of failing the request — the
// T12 perceive-batch family rule (partial acceptance, no per-denial rbac.denied rows): a 403
// mid-batch would abort legitimately confirmable rows, so forbidden ids are skipped with the
// breakdown carrying the detail. The store runs the idempotent bulk form — WHERE id IN (...)
// AND status='draft' — so already-confirmed/nonexistent ids come back skipped and a concurrent
// single confirm on the same id cannot double-transition (Review Focus 2). skipped counts every
// non-confirmed id (already-confirmed, nonexistent, forbidden); nothing eligible at all (empty
// items, all-empty id lists, every id denied) -> 400 DESIGN_CONFIRM_BATCH_EMPTY, the T12
// all-denied-is-empty behavior. After commit: one design.confirm audit row per eligible id
// (detail = outcome), one design.confirm_batch summary (counts + kinds), ONE touchGraph.
func (s *Server) handleConfirmDesignBatch(c *fiber.Ctx) error {
	var body struct {
		Items []struct {
			Kind string  `json:"kind"`
			IDs  []int64 `json:"ids"`
		} `json:"items"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// Merge same-kind items and dedupe ids within a kind (duplicate submits count once); ids
	// under different kinds are different rows and stay separate. kindsOrder keeps the request's
	// first-appearance order so audits and the summary are deterministic.
	kindOf := map[string]store.DesignKind{
		string(store.DesignKindEnum):     store.DesignKindEnum,
		string(store.DesignKindDatabase): store.DesignKindDatabase,
		string(store.DesignKindRedisKey): store.DesignKindRedisKey,
	}
	requested := map[store.DesignKind][]int64{}
	seen := map[store.DesignKind]map[int64]bool{}
	kindsOrder := []store.DesignKind{}
	for _, it := range body.Items {
		kind, ok := kindOf[it.Kind]
		if !ok {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
				fmt.Sprintf("unknown design kind %q", it.Kind))
		}
		if _, first := requested[kind]; !first {
			requested[kind] = []int64{}
			seen[kind] = map[int64]bool{}
			kindsOrder = append(kindsOrder, kind)
		}
		for _, id := range it.IDs {
			if id <= 0 {
				return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
					"design ids must be positive integers")
			}
			if seen[kind][id] {
				continue
			}
			seen[kind][id] = true
			requested[kind] = append(requested[kind], id)
		}
	}
	total := 0
	for _, ids := range requested {
		total += len(ids)
	}
	if total == 0 {
		return errcode.Fail(c, errcode.DESIGN_CONFIRM_BATCH_EMPTY)
	}
	// Per-item gate, T12 shape: one hoisted global decision (zero lookups for global writers),
	// else batched row lookups + one memoized overlay probe per DISTINCT project. A design row
	// deleted mid-flight reads as project 0 — the same miss semantics projectOfDesign had.
	u := userOf(c)
	allowed := map[store.DesignKind][]int64{}
	forbidden := []int64{}
	if s.St.Allowed(u, "entity:write") {
		for kind, ids := range requested {
			allowed[kind] = ids
		}
	} else {
		refs := map[store.DesignKind][]store.DesignRef{}
		repoIDs := []int64{}
		for _, kind := range kindsOrder {
			r, err := s.St.ListDesignRefs(kind, requested[kind])
			if err != nil {
				return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
			}
			refs[kind] = r
			for _, ref := range r {
				repoIDs = append(repoIDs, ref.RepoID)
			}
		}
		projects := s.St.ProjectsOfRepos(repoIDs)
		overlayOK := map[int64]bool{}
		for _, kind := range kindsOrder {
			repoOf := make(map[int64]int64, len(refs[kind])) // design id -> repo id
			for _, ref := range refs[kind] {
				repoOf[ref.ID] = ref.RepoID
			}
			for _, id := range requested[kind] {
				project := int64(0)
				if repoID, ok := repoOf[id]; ok {
					project = projects[repoID]
				}
				ok, decided := overlayOK[project]
				if !decided {
					ok = s.St.AllowedWithProject(u, "entity:write", project)
					overlayOK[project] = ok
				}
				if !ok {
					forbidden = append(forbidden, id)
					continue
				}
				allowed[kind] = append(allowed[kind], id)
			}
		}
	}
	eligible := 0
	for _, ids := range allowed {
		eligible += len(ids)
	}
	if eligible == 0 {
		// Every id was denied (T12 family: an all-denied batch is empty, not 403).
		return errcode.Fail(c, errcode.DESIGN_CONFIRM_BATCH_EMPTY)
	}
	confirmedSets, err := s.St.ConfirmDesignBatch(allowed)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	// Mirror each confirmed id into the unified status registry (one call per kind).
	for kind, ids := range confirmedSets {
		if len(ids) > 0 {
			_ = s.St.SyncDesignRegistryStatuses(store.RegistrySlugOf(kind), ids, store.DesignStatusHumanConfirmed)
		}
	}
	// skipped covers every requested id that is not confirmed: already-confirmed, nonexistent,
	// and forbidden alike (the forbidden breakdown lists the denied subset).
	confirmed := 0
	for _, set := range confirmedSets {
		confirmed += len(set)
	}
	kinds := make([]string, 0, len(kindsOrder))
	for _, k := range kindsOrder {
		kinds = append(kinds, string(k))
	}
	for _, kind := range kindsOrder {
		ids := allowed[kind]
		if len(ids) == 0 {
			continue
		}
		confirmedSet := map[int64]bool{}
		for _, id := range confirmedSets[kind] {
			confirmedSet[id] = true
		}
		entityType := designEntityType(kind)
		for _, id := range ids {
			detail := confirmOutcomeSkipped
			if confirmedSet[id] {
				detail = confirmOutcomeConfirmed
			}
			s.St.Audit(u.ID, u.Name, "design.confirm", entityType, id, detail)
		}
	}
	s.St.Audit(u.ID, u.Name, "design.confirm_batch", "design_batch", 0,
		fmt.Sprintf("confirmed=%d skipped=%d forbidden=%d kinds=%v",
			confirmed, total-confirmed, len(forbidden), kinds))
	s.touchGraph() // ONE rebuild: every DEFINES edge of the batch lands together
	return c.JSON(fiber.Map{"confirmed": confirmed, "skipped": total - confirmed, "forbidden": forbidden})
}

// designRowID: row primary key (used as the audit entity_id).
func designRowID(row any) int64 {
	switch r := row.(type) {
	case *model.EnumDesign:
		return r.ID
	case *model.DatabaseDesign:
		return r.ID
	}
	return 0
}
