// comments.go: forum-style comment threads on feature/spec/plan details (2026-11-20 ruling).
// Same shape as the defect-comment endpoints (multipart body + files, author-or-admin edit,
// whitelist-served attachments) generalized to the three doc entities:
//
//	:type feature → entity_id = feature id     (feature detail)
//	:type spec    → entity_id = system req id  (spec detail)
//	:type plan    → entity_id = system req id  (task detail — its own thread, distinct from spec)
package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
)

// docCommentType validates the :type segment and reports the project-scope resolver input.
func (s *Server) docCommentTarget(c *fiber.Ctx, typ string, id int64) error {
	switch typ {
	case "feature":
		if _, err := s.St.GetFeature(id); err != nil {
			return errcode.Fail(c, errcode.FEATURE_NOT_FOUND)
		}
		return nil
	case "spec", "plan":
		if _, err := s.St.GetSystemRequirement(id); err != nil {
			return errcode.Fail(c, errcode.SYSREQ_NOT_FOUND)
		}
		return nil
	}
	return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "type must be feature|spec|plan")
}

// projectOfDocComment resolves the owning project for the project-scoped permission gate.
func (s *Server) projectOfDocComment(typ string, id int64) int64 {
	switch typ {
	case "feature":
		return s.projectOfFeature(id)
	case "spec", "plan":
		return s.projectOfSystemRequirement(id)
	}
	return 0
}

// handleDocComments lists one entity's thread (visible to feature:read holders of the project).
func (s *Server) handleDocComments(c *fiber.Ctx) error {
	typ := c.Params("type")
	id, _ := idParam(c, "id")
	if _, err := s.requireProject(c, "feature:read", s.projectOfDocComment(typ, id)); err != nil {
		return err
	}
	if err := s.docCommentTarget(c, typ, id); err != nil {
		return err
	}
	list, err := s.St.ListDocComments(typ, id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}

// commentAttachmentMIME is the attachment whitelist (upload validation + serving share it).
// Images stay inline; documents download with an explicit attachment disposition. SVG stays
// excluded (it executes script inline) — the defect-comment XSS guard precedent.
var commentAttachmentMIME = map[string][2]string{
	".png":  {"image/png", "inline"},
	".jpg":  {"image/jpeg", "inline"},
	".jpeg": {"image/jpeg", "inline"},
	".webp": {"image/webp", "inline"},
	".gif":  {"image/gif", "inline"},
	".pdf":  {"application/pdf", "inline"},
	".txt":  {"text/plain", "attachment"},
	".md":   {"text/markdown", "attachment"},
	".csv":  {"text/csv", "attachment"},
	".xlsx": {"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "attachment"},
	".docx": {"application/vnd.openxmlformats-officedocument.wordprocessingml.document", "attachment"},
	".zip":  {"application/zip", "attachment"},
}

// commentAttachment is one attachment of a comment ({name,file} JSON element).
type commentAttachment struct {
	Name string `json:"name"`
	File string `json:"file"`
}

// handleCreateDocComment posts one comment; images/documents ride the multipart "files"
// field and land under <dataDir>/comment-files/ with a uuid-ish prefix (the PRD-upload
// storage shape). Forum semantics: any member who can read the entity may reply.
func (s *Server) handleCreateDocComment(c *fiber.Ctx) error {
	typ := c.Params("type")
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "feature:read", s.projectOfDocComment(typ, id))
	if err != nil {
		return err
	}
	// Existence first: an unknown :id must not save files to disk or insert an orphan row.
	if err := s.docCommentTarget(c, typ, id); err != nil {
		return err
	}
	body := strings.TrimSpace(c.FormValue("body"))
	if body == "" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "comment body is required")
	}
	atts := []commentAttachment{}
	dir := filepath.Join(s.DataDir, "comment-files")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	for i := 0; ; i++ {
		fh, err := c.FormFile(fmt.Sprintf("files[%d]", i))
		if err != nil {
			break // no more parts
		}
		ext := strings.ToLower(filepath.Ext(fh.Filename))
		mime := fh.Header.Get("Content-Type")
		// Stored-XSS guard (defect-comment precedent): the extension whitelist is the authority;
		// the declared MIME must agree with it — images declare image/*, pdf declares application/pdf,
		// download-only types accept any declared value (serving never derives types from input).
		want, ok := commentAttachmentMIME[ext]
		if !ok {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
				"unsupported attachment type (images, pdf, txt, md, csv, xlsx, docx, zip)")
		}
		// "application/octet-stream" is the generic default (untyped drops, multipart writers
		// without explicit part headers) — accepted for any whitelisted extension.
		if mime != "" && mime != "application/octet-stream" {
			if strings.HasPrefix(want[0], "image/") && !strings.HasPrefix(mime, "image/") {
				return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "declared MIME does not match an image attachment")
			}
			if want[0] == "application/pdf" && mime != "application/pdf" {
				return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "declared MIME does not match a pdf attachment")
			}
		}
		if fh.Size > 10<<20 {
			return errcode.Fail(c, errcode.PRD_FILE_TOO_LARGE, "attachment exceeds the 10MB limit")
		}
		stored := fmt.Sprintf("%s-%d-%d%s", typ, time.Now().UnixNano(), id, ext)
		if err := c.SaveFile(fh, filepath.Join(dir, stored)); err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		atts = append(atts, commentAttachment{Name: fh.Filename, File: stored})
	}
	attsJSON, _ := json.Marshal(atts)
	cm := &model.DocComment{EntityType: typ, EntityID: id, AuthorID: u.ID, Author: u.Name,
		Body: body, Attachments: string(attsJSON)}
	if err := s.St.CreateDocComment(cm); err != nil {
		// Insert failed: stored attachment files would orphan — remove them (best-effort).
		for _, a := range atts {
			_ = os.Remove(filepath.Join(s.DataDir, "comment-files", a.File))
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "doc.comment", typ, id, fmt.Sprintf("comment=%d attachments=%d", cm.ID, len(atts)))
	return c.JSON(cm)
}

// handleEditDocComment edits a comment (author or admin; Edited marker flips on).
func (s *Server) handleEditDocComment(c *fiber.Ctx) error {
	cid, _ := idParam(c, "id")
	u := userOf(c)
	var body struct {
		Body string `json:"body"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	target, err := s.St.GetDocComment(cid)
	if err != nil {
		return errcode.Fail(c, errcode.NOT_FOUND, "comment not found")
	}
	// Keyed by user id (names carry no uniqueness); legacy author_id=0 rows fall to admin only.
	if (target.AuthorID == 0 || target.AuthorID != u.ID) && !u.IsAdmin {
		return errcode.Fail(c, errcode.PERM_DENIED, "only the author or an admin may edit")
	}
	if strings.TrimSpace(body.Body) == "" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "comment body is required")
	}
	if err := s.St.UpdateDocComment(cid, body.Body); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

// handleCommentFile serves one stored attachment (envelope-transparent binary; content type
// and disposition come from the whitelist, never the stored extension).
func (s *Server) handleCommentFile(c *fiber.Ctx) error {
	if _, err := s.require(c, "feature:read"); err != nil {
		return err
	}
	name := filepath.Base(c.Params("name")) // path traversal guard: base only
	data, err := os.ReadFile(filepath.Join(s.DataDir, "comment-files", name))
	if err != nil {
		return errcode.Fail(c, errcode.NOT_FOUND, "attachment not found")
	}
	spec, ok := commentAttachmentMIME[strings.ToLower(filepath.Ext(name))]
	if !ok {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "unsupported attachment type")
	}
	c.Set(fiber.HeaderContentType, spec[0])
	c.Set(fiber.HeaderContentDisposition, spec[1]+`; filename="`+name+`"`)
	c.Set("X-Content-Type-Options", "nosniff")
	return c.Send(data)
}
