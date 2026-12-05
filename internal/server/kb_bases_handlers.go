package server

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/kb"
	"sentia/internal/model"
	"sentia/internal/store"
)

// kbBaseView is the management page's row for both a real base and the docs
// pseudo-base. The docs row has no KBBase record, so it carries an addressable
// negative id (-docs index id) and the index row's root/status/kind.
type kbBaseView struct {
	model.KBBase
	Root   string `json:"root"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
}

// handleListKBBases is the read side of the management page: the bases added
// to one project, scoped by feature:read. Listing never touches an index —
// the status endpoint is the only place that asks the engine for state.
func (s *Server) handleListKBBases(c *fiber.Ctx) error {
	projectID, err := strconv.ParseInt(c.Query("project_id"), 10, 64)
	if err != nil || projectID <= 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "project_id is required")
	}
	if _, err := s.requireProject(c, "feature:read", projectID); err != nil {
		return err
	}
	bases, err := s.St.ListProjectKBBases(projectID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	rows := make([]kbBaseView, 0, len(bases)+1)
	// The docs KB is a system-registered pseudo-base, never a KBBase row. Its
	// addressable id is the negation of its index id so it cannot collide with
	// a real base id (spec §7.4).
	var project model.Project
	if err := s.St.DB().Select("key").Where("id = ?", projectID).First(&project).Error; err != nil {
		return errcode.FailWrap(c, err, errcode.KB_NOT_FOUND)
	}
	key := project.Key
	if key == "" {
		key = fmt.Sprintf("P%04d", projectID)
	}
	docs, err := s.St.GetOrCreateKBIndex(s.docsKBRoot(key), projectID, "docs")
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	rows = append(rows, kbBaseView{
		KBBase: model.KBBase{
			ID:        -docs.ID,
			ProjectID: projectID,
			IndexID:   docs.ID,
			Name:      "docs",
			Origin:    "system",
		},
		Root:   docs.RootPath,
		Kind:   "docs",
		Status: docs.Status,
	})
	// The detail subpage needs the directory behind each base; the index row is
	// shared, so the root comes from it, never from a denormalized base column.
	for _, base := range bases {
		row := kbBaseView{KBBase: base, Kind: "user"}
		var index model.KBIndex
		if err := s.St.DB().Where("id = ?", base.IndexID).First(&index).Error; err == nil {
			row.Root = index.RootPath
			row.Status = index.Status
		}
		rows = append(rows, row)
	}
	return c.JSON(rows)
}

// handleIndexKB enqueues the first full build of a base. It shares the manual
// writer with rebuild but is a distinct, non-destructive action: the UI offers
// it only for a not-built index, while rebuild warns about overwriting one.
func (s *Server) handleIndexKB(c *fiber.Ctx) error {
	var body struct {
		ProjectID int64 `json:"project_id"`
		KBID      int64 `json:"kb_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.ProjectID <= 0 || body.KBID == 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "project_id and kb_id are required")
	}
	u, err := s.requireProject(c, "kb:write", body.ProjectID)
	if err != nil {
		return err
	}
	if _, _, err := kb.ResolveKBForProject(s.St, body.ProjectID, body.KBID); err != nil {
		return errcode.FailWrap(c, err, errcode.KB_NOT_FOUND)
	}
	if s.KB == nil {
		return errcode.Fail(c, errcode.KB_ENGINE_UNAVAILABLE)
	}
	if err := s.KB.Rebuild(c.Context(), body.ProjectID, body.KBID, u.ID); err != nil {
		return errcode.FailWrap(c, err, errcode.KB_INDEX_FAILED, err)
	}
	s.St.Audit(u.ID, u.Name, "kb.index", "kb", body.KBID,
		"manual project="+itoa64(body.ProjectID))
	return c.JSON(fiber.Map{"accepted": true, "kb_id": body.KBID})
}

// handleAddKBBase adds a directory to the current project. Adding is allowed
// by the global material:write decision or by kb:add in the target project;
// removal deliberately needs the stricter material:write (spec §10).
func (s *Server) handleAddKBBase(c *fiber.Ctx) error {
	var body struct {
		ProjectID int64  `json:"project_id"`
		Name      string `json:"name"`
		Root      string `json:"root"`
		Origin    string `json:"origin"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.ProjectID <= 0 || strings.TrimSpace(body.Name) == "" || strings.TrimSpace(body.Root) == "" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "project_id, name and root are required")
	}
	u := userOf(c)
	if !s.St.Allowed(u, "material:write") && !s.St.AllowedWithProject(u, "kb:add", body.ProjectID) {
		s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0,
			"material:write or kb:add "+c.Method()+" "+c.Path())
		return errcode.New(errcode.PERM_DENIED, "material:write or kb:add")
	}

	// An existing .kbvec may belong to another engine version or be read-only.
	// Refuse it before inserting the base row: no later build may overwrite it.
	indexPath := filepath.Join(body.Root, ".kbvec")
	if _, err := os.Stat(indexPath); err == nil {
		if err := kb.CheckIndexWritable(indexPath); err != nil {
			s.St.Audit(u.ID, u.Name, "kb.base.rejected", "kb", 0,
				"project="+itoa64(body.ProjectID)+" root="+body.Root+" error="+err.Error())
			return errcode.Fail(c, errcode.KB_INDEX_FAILED)
		}
		validator, ok := s.KB.(kb.IndexValidator)
		if !ok {
			return errcode.Fail(c, errcode.KB_ENGINE_UNAVAILABLE)
		}
		if err := validator.ValidateNewBaseIndex(c.Context(), body.ProjectID, body.Root, indexPath); err != nil {
			s.St.Audit(u.ID, u.Name, "kb.base.rejected", "kb", 0,
				"project="+itoa64(body.ProjectID)+" root="+body.Root+" error="+err.Error())
			return errcode.Fail(c, errcode.KB_INDEX_FAILED)
		}
	} else if !os.IsNotExist(err) {
		return errcode.FailWrap(c, err, errcode.KB_INDEX_FAILED)
	}

	base, err := s.St.AddKBBase(body.ProjectID, body.Name, body.Root, body.Origin, u.ID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "kb.base.add", "kb", base.ID,
		"project="+itoa64(body.ProjectID)+" name="+body.Name+" root="+body.Root)
	return c.JSON(base)
}

// handleCreateKBBase creates a standalone knowledge base. No code repository
// is required: the server allocates a fresh directory under the project's KB
// root and registers it as a user base. The caller only supplies a display
// name, so a KB can be created before any document is copied into it.
func (s *Server) handleCreateKBBase(c *fiber.Ctx) error {
	var body struct {
		ProjectID int64  `json:"project_id"`
		Name      string `json:"name"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	name := strings.TrimSpace(body.Name)
	if body.ProjectID <= 0 || name == "" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "project_id and name are required")
	}
	u := userOf(c)
	if !s.St.Allowed(u, "material:write") && !s.St.AllowedWithProject(u, "kb:add", body.ProjectID) {
		s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0,
			"material:write or kb:add "+c.Method()+" "+c.Path())
		return errcode.New(errcode.PERM_DENIED, "material:write or kb:add")
	}
	if _, err := s.St.GetKBBaseByName(body.ProjectID, name); err == nil {
		return errcode.Fail(c, errcode.CONFLICT, "knowledge base name already exists")
	} else if !errors.Is(err, store.ErrNotFound) {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	var project model.Project
	if err := s.St.DB().Select("key").Where("id = ?", body.ProjectID).First(&project).Error; err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "project not found")
	}
	key := project.Key
	if key == "" {
		key = fmt.Sprintf("P%04d", body.ProjectID)
	}
	baseDir := filepath.Join(s.kbRoot(key), "bases")
	root, err := allocateKBBaseDir(baseDir, name)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.KB_INDEX_FAILED, err)
	}
	base, err := s.St.AddKBBase(body.ProjectID, name, root, "standalone", u.ID)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "kb.base.create", "kb", base.ID,
		"project="+itoa64(body.ProjectID)+" name="+name+" root="+root)
	return c.JSON(base)
}

// allocateKBBaseDir makes a fresh directory for a standalone base. The slug
// keeps the name readable while removing path separators and traversal
// segments. An existing directory gets a numeric suffix so a second base
// never shares a first base's index.
func allocateKBBaseDir(baseDir, name string) (string, error) {
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return "", err
	}
	slug := kbBaseSlug(name)
	candidate := filepath.Join(baseDir, slug)
	for n := 2; ; n++ {
		err := os.Mkdir(candidate, 0o755)
		if err == nil {
			return candidate, nil
		}
		if !os.IsExist(err) {
			return "", err
		}
		candidate = filepath.Join(baseDir, slug+"-"+strconv.Itoa(n))
	}
}

// kbBaseSlug maps a display name to a single path segment. Letters, digits,
// '-' and '_' survive; every other rune becomes '-'. A name made only of
// separators falls back to "kb".
func kbBaseSlug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.TrimSpace(name) {
		if r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	slug := strings.Trim(b.String(), "-_")
	if slug == "" {
		return "kb"
	}
	return slug
}

// handleDeleteKBBase removes one project's reference to a directory. The
// shared index row stays: another project may still be using it.
func (s *Server) handleDeleteKBBase(c *fiber.Ctx) error {
	u, err := s.require(c, "material:write")
	if err != nil {
		return err
	}
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	var base model.KBBase
	if err := s.St.DB().Where("id = ?", id).First(&base).Error; err != nil {
		return errcode.FailWrap(c, err, errcode.KB_NOT_FOUND)
	}
	if err := s.St.RemoveKBBase(base.ProjectID, id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "kb.base.remove", "kb", id, "project="+itoa64(base.ProjectID))
	return c.JSON(fiber.Map{"ok": true})
}

// handleRebuildKB accepts a manual full rebuild for one knowledge base. A
// rebuild is enqueued, never started automatically; kb_id identifies a real
// base or the docs pseudo-base, always within the requested project.
func (s *Server) handleRebuildKB(c *fiber.Ctx) error {
	var body struct {
		ProjectID int64 `json:"project_id"`
		KBID      int64 `json:"kb_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.ProjectID <= 0 || body.KBID == 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "project_id and kb_id are required")
	}
	u, err := s.requireProject(c, "kb:write", body.ProjectID)
	if err != nil {
		return err
	}
	if _, _, err := kb.ResolveKBForProject(s.St, body.ProjectID, body.KBID); err != nil {
		return errcode.FailWrap(c, err, errcode.KB_NOT_FOUND)
	}
	if s.KB == nil {
		return errcode.Fail(c, errcode.KB_ENGINE_UNAVAILABLE)
	}
	if err := s.KB.Rebuild(c.Context(), body.ProjectID, body.KBID, u.ID); err != nil {
		return errcode.FailWrap(c, err, errcode.KB_INDEX_FAILED, err)
	}
	s.St.Audit(u.ID, u.Name, "kb.rebuild", "kb", body.KBID,
		"manual project="+itoa64(body.ProjectID))
	return c.JSON(fiber.Map{"accepted": true, "kb_id": body.KBID})
}

// itoa64 keeps audit details allocation-light without formatting floats.
func itoa64(v int64) string {
	return strconv.FormatInt(v, 10)
}
