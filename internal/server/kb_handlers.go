// kb_handlers.go: per-repo KB docs (list/aggregate/generate/put/delete).
package server

import (
	"errors"
	"fmt"
	"os"
	"sentia/internal/errcode"
	"sentia/internal/sense"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
)

func (s *Server) handleRepoFiles(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	if _, err := s.requireProject(c, "feature:read", s.projectOfRepo(id)); err != nil {
		return err
	}
	list, err := s.St.ListRepoFiles(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleRepoFile reads a single file's content (UI file viewer): ?path= is a repo-relative path,
// full-file mode (zero LineWindow; 1MB-10MB files are truncated to the first 1MB with truncated set). Shares
// repoRoot + sense.ReadRepoFile with the MCP tool sentia_repo_read_file. Error mapping:
// traversal/missing repo -> 404, binary -> 415, over 10MB -> 413, missing path -> 400.
func (s *Server) handleRepoFile(c *fiber.Ctx) error {
	relPath := c.Query("path")
	if relPath == "" {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "path")
	}
	id, _ := idParam(c, "id")
	if _, err := s.requireProject(c, "feature:read", s.projectOfRepo(id)); err != nil {
		return err
	}
	root, err := s.repoRoot(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	fc, err := sense.ReadRepoFile(root, relPath, sense.LineWindow{})
	if err != nil {
		switch {
		case errors.Is(err, sense.ErrTraversal):
			return errcode.FailWrap(c, err, errcode.REPO_FILE_PATH_TRAVERSAL)
		case errors.Is(err, sense.ErrBinary):
			return errcode.FailWrap(c, err, errcode.REPO_FILE_BINARY)
		case errors.Is(err, sense.ErrTooLarge):
			return errcode.FailWrap(c, err, errcode.REPO_FILE_TOO_LARGE)
		case os.IsNotExist(err):
			return errcode.FailWrap(c, err, errcode.REPO_FILE_NOT_FOUND)
		default:
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
	}
	return c.JSON(fc)
}

func (s *Server) handleKBDocs(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	list, err := s.St.ListKBDocs(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleKBAggregate serves GET /kb (sidebar IA spec §5): repo-grouped KB docs for the
// /knowledge-base page. ?project_id= narrows with /repos-list semantics (scopeProjectList:
// sysadmins keep 0=all, regular users narrow to their member projects, non-members get an
// empty list). Read side: the uniform feature:read GET gate of the /api group covers
// authorization, same as /repos/:id/kb.
func (s *Server) handleKBAggregate(c *fiber.Ctx) error {
	raw := c.Query("project_id")
	var q int64
	if raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v < 0 {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "project_id")
		}
		q = v
	}
	ids, all := s.scopeProjectList(c, q)
	list, err := s.St.ListKBAggregate(ids, all, q)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// handleGenKB re-runs the perception pipeline over the repo and returns the refreshed four-piece docs.
// Guard is kb:write (+ project overlay, kb-management spec §5.4): development previously reached this
// via entity:write=true — the switch is the intentional narrowing (regeneration triggers the costly
// perception pipeline; KB content is maintained by project management). projectOfRepo yields 0 for a
// repo attached to no project; AllowedWithProject then skips the overlay and decides by the global
// matrix alone — the intended semantics (an unattached repo is a global resource and owner/maintainer
// overlays are project-scoped, so there is nothing to widen), no fallback needed.
func (s *Server) handleGenKB(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "kb:write", s.projectOfRepo(id))
	if err != nil {
		return err
	}
	result, err := s.SenseRepo(id, true, scanLang(c))
	if err != nil {
		// Same passthrough rule as handleScanRepo: only native-chain errors
		// reach here (SCV failures ride inside result.scv as partial
		// success); store sentinels keep their code, untyped stays upstream.
		if errcode.CodeOf(err) != "" {
			return errcode.Respond(c, err)
		}
		return errcode.FailWrap(c, err, errcode.UPSTREAM_UNAVAILABLE, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.sense", "repo", id, fmt.Sprintf("%v", result))
	list, _ := s.St.ListKBDocs(id)
	return c.JSON(list)
}

// handlePutKBDoc is the KB management upsert (kb-management spec §6.2): edit an existing doc or
// manually create a missing kind. FILE_INDEX is rejected (product ruling D-KB1: it is a machine
// artifact of the perception pipeline — manual edits would only be overwritten by the next
// regeneration, regenerate or delete instead); blank content is rejected. Same kb:write + project
// overlay guard and projectOfRepo(0)=global-matrix-only semantics as handleGenKB above.
func (s *Server) handlePutKBDoc(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "kb:write", s.projectOfRepo(id))
	if err != nil {
		return err
	}
	kind := c.Params("kind")
	switch kind {
	case "README", "SUMMARY", "ARCHITECTURE":
	case "FILE_INDEX":
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "kind FILE_INDEX is machine-generated (regenerate instead)")
	default:
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "kind must be one of README/SUMMARY/ARCHITECTURE/FILE_INDEX")
	}
	if _, err := s.St.GetRepo(id); err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	var body struct {
		Content string `json:"content"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if strings.TrimSpace(body.Content) == "" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "content must not be empty")
	}
	if err := s.St.SaveKBDoc(id, kind, body.Content); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.kb.update", "repo", id, "kind="+kind)
	doc, err := s.St.GetKBDoc(id, kind)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(doc)
}

// handleDeleteKBDoc removes one of the four-piece docs (every kind deletable, FILE_INDEX included —
// D-KB1 bans manual editing, not deletion). Missing repo maps to REPO_NOT_FOUND, missing doc to
// KB_NOT_FOUND; the response envelope follows the project's {"ok":true} delete convention.
func (s *Server) handleDeleteKBDoc(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "kb:write", s.projectOfRepo(id))
	if err != nil {
		return err
	}
	kind := c.Params("kind")
	if _, err := s.St.GetRepo(id); err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	if _, err := s.St.GetKBDoc(id, kind); err != nil {
		return errcode.FailWrap(c, err, errcode.KB_NOT_FOUND)
	}
	if err := s.St.DeleteKBDoc(id, kind); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.kb.delete", "repo", id, "kind="+kind)
	return c.JSON(fiber.Map{"ok": true})
}
