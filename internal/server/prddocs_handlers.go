// prddocs_handlers.go: PRD document endpoints (PRD multiformat upload spec §7).
// Upload persists the ORIGINAL to <storageRoot>/prd-files/<featureID>/<docID>.<ext>
// and the extraction product to prd_documents (Description is no longer written —
// the ruling decoupled them), indexes the product as entity "prd", then hands the
// extracted images to the background transcription stage. Same-feature sha256 dedupe
// is idempotent. The file endpoint streams the original binary with a whitelist mime
// (never the upload header) — the envelope middleware only wraps JSON, so binaries
// pass through untouched.
package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/prddoc"
	"sentia/internal/store"
)

// prdMIME maps the extension whitelist to fixed Content-Type values (spec §7: never
// trust the client-provided header).
var prdMIME = map[string]string{
	".pdf":  "application/pdf",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".md":   "text/markdown; charset=utf-8",
	".txt":  "text/plain; charset=utf-8",
}

func prdDocDir(featureID int64) string {
	return filepath.Join("prd-files", fmt.Sprintf("%d", featureID))
}

// prdOriginalPath: on-disk name is the doc id (display name lives in the DB), so
// preview/delete always address by id — original names with CJK/spaces never reach
// the filesystem. The path is assembled solely from storageRoot + ids, never client
// input (no traversal surface).
func prdOriginalPath(featureID, docID int64, ext string) string {
	return filepath.Join(prdDocDir(featureID), fmt.Sprintf("%d%s", docID, ext))
}

// readPRDOriginal loads the stored original (transcription resume path).
func (s *Server) readPRDOriginal(doc *model.PRDDocument) ([]byte, error) {
	return os.ReadFile(filepath.Join(s.storageRoot(), prdOriginalPath(doc.FeatureID, doc.ID, doc.Ext)))
}

// handleUploadPRD stores the original + product and kicks transcription (spec §3/§4).
func (s *Server) handleUploadPRD(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "prd:write", s.projectOfFeature(id)) // DR6: PRD-chain-specific action
	if err != nil {
		return err
	}
	if _, err := s.St.GetFeature(id); err != nil {
		return errcode.FailWrap(c, err, errcode.PRD_NOT_FOUND)
	}

	var (
		res       prddoc.ExtractResult
		origName  string
		source    string
		origBytes []byte
	)
	if fh, ferr := c.FormFile("file"); ferr == nil && fh != nil {
		f, ferr := fh.Open()
		if ferr != nil {
			return bodyErr(c, ferr)
		}
		defer f.Close()
		data, rerr := io.ReadAll(io.LimitReader(f, prddoc.MaxUploadBytes+1))
		if rerr != nil {
			return bodyErr(c, rerr)
		}
		if len(data) > prddoc.MaxUploadBytes {
			return errcode.Fail(c, errcode.PRD_FILE_TOO_LARGE,
				fmt.Sprintf("file exceeds %dMB limit", prddoc.MaxUploadBytes>>20))
		}
		ext := strings.ToLower(filepath.Ext(fh.Filename))
		if _, ok := prdMIME[ext]; !ok {
			return errcode.Fail(c, errcode.PRD_FILE_UNSUPPORTED,
				fmt.Sprintf("unsupported file type %s (supported: .pdf / .docx / .xlsx / .txt / .md;老格式 .doc 请另存为 .docx 后上传)", ext))
		}
		rres, perr := prddoc.ExtractFile(fh.Filename, data)
		if perr != nil {
			return errcode.Fail(c, errcode.PRD_EXTRACT_FAILED, perr.Error())
		}
		res, origName, source, origBytes = rres, fh.Filename, "upload", data
	} else if url := c.FormValue("url"); url != "" {
		rres, ferr := prddoc.FetchURL(url)
		if ferr != nil {
			return bodyErr(c, ferr)
		}
		res, origName, source, origBytes = rres, prdURLName(url), "url", nil
	} else {
		return bodyErr(c, errors.New("missing file or url"))
	}

	ext := strings.ToLower(filepath.Ext(origName))
	if _, ok := prdMIME[ext]; !ok {
		ext = ".md" // url channel: unknown basename extension degrades to markdown text
	}
	// Dedupe on the content identity: uploaded bytes, or the product for the url channel.
	dedupe := origBytes
	if dedupe == nil {
		dedupe = []byte(res.Markdown)
	}
	sum := sha256.Sum256(dedupe)
	sha := hex.EncodeToString(sum[:])
	if existing, herr := s.St.FindPRDDocByHash(id, sha); herr == nil && existing != nil {
		return c.JSON(prdDocJSON(existing, true))
	}

	skipJSON := "[]"
	if len(res.Skipped) > 0 {
		if b, jerr := json.Marshal(res.Skipped); jerr == nil {
			skipJSON = string(b)
		}
	}
	doc := &model.PRDDocument{
		FeatureID: id, OriginalName: origName, Ext: ext, MimeType: prdMIME[ext],
		Size: int64(len(origBytes)), SHA256: sha, Source: source,
		Status: "ready", ParsedMarkdown: res.Markdown,
		Chars: len([]rune(res.Markdown)), Tables: res.Tables, Images: len(res.Images),
		Degraded: skipJSON, CreatedBy: u.Name,
	}
	if err := s.St.CreatePRDDocument(doc); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	if err := s.writePRDOriginal(id, doc, origBytes); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.IndexEntity(store.ChunkSource{
		EntityType: "prd", EntityID: doc.ID,
		Title: "PRD: " + doc.OriginalName,
		Text:  doc.ParsedMarkdown,
	})
	s.St.Audit(u.ID, u.Name, "feature.prd.upload", "feature", id,
		fmt.Sprintf("doc=%d format=%s chars=%d tables=%d images=%d source=%s",
			doc.ID, doc.Ext, doc.Chars, res.Tables, len(res.Images), source))
	if len(res.Images) > 0 {
		s.startPRDTranscription(doc, res.Images)
	}
	return c.JSON(prdDocJSON(doc, false))
}

// prdURLName: the url channel keeps the 5MB fetch limit; the display name falls back
// to the URL's basename (FetchURL itself already defaulted the parse-side filename).
func prdURLName(url string) string {
	base := filepath.Base(strings.Split(url, "?")[0])
	if base == "" || base == "/" || base == "." {
		return "prd.md"
	}
	return base
}

// writePRDOriginal stores the bytes (url payloads carry no original — the product
// alone persists and reparse degrades with a clear reason).
func (s *Server) writePRDOriginal(featureID int64, doc *model.PRDDocument, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	dir := filepath.Join(s.storageRoot(), prdDocDir(featureID))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.storageRoot(), prdOriginalPath(featureID, doc.ID, doc.Ext)), data, 0o644)
}

func prdDocJSON(d *model.PRDDocument, duplicated bool) fiber.Map {
	return fiber.Map{
		"id": d.ID, "original_name": d.OriginalName, "mime_type": d.MimeType,
		"size": d.Size, "sha256": d.SHA256, "chars": d.Chars, "tables": d.Tables,
		"images": d.Images, "images_done": d.ImagesDone, "status": d.Status,
		"degraded": d.Degraded, "source": d.Source, "duplicated": duplicated,
	}
}

// handleListPRDDocs: list == the transcription polling endpoint (status/images_done
// ride each row; read side stays at the api-group feature:read gate).
func (s *Server) handleListPRDDocs(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	if _, err := s.requireProject(c, "feature:read", s.projectOfFeature(id)); err != nil {
		return err
	}
	docs, err := s.St.ListPRDDocuments(id)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	out := []fiber.Map{}
	for i := range docs {
		out = append(out, prdDocJSON(&docs[i], false))
	}
	return c.JSON(fiber.Map{"items": out})
}

// handleGetPRDDoc: detail incl. the parsed product (transcription review).
func (s *Server) handleGetPRDDoc(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	if _, err := s.requireProject(c, "feature:read", s.projectOfFeature(id)); err != nil {
		return err
	}
	docID, _ := idParam(c, "docId")
	doc, err := s.St.GetPRDDocument(docID)
	if err != nil {
		return errcode.Fail(c, errcode.PRD_FILE_NOT_FOUND, "PRD document not found")
	}
	if doc.FeatureID != id {
		return errcode.Fail(c, errcode.PRD_FILE_NOT_FOUND, "document does not belong to feature")
	}
	body := prdDocJSON(doc, false)
	body["parsed_markdown"] = doc.ParsedMarkdown
	return c.JSON(body)
}

// handleGetPRDFile streams the original (inline preview; ?download=1 switches the
// disposition). Binary + non-JSON content type: the envelope middleware passes it
// through byte-identical; ETag is the stored sha256 for client caching.
func (s *Server) handleGetPRDFile(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	if _, err := s.requireProject(c, "feature:read", s.projectOfFeature(id)); err != nil {
		return err
	}
	docID, _ := idParam(c, "docId")
	doc, err := s.St.GetPRDDocument(docID)
	if err != nil || doc.FeatureID != id {
		return errcode.Fail(c, errcode.PRD_FILE_NOT_FOUND, "PRD document not found")
	}
	path := filepath.Join(s.storageRoot(), prdOriginalPath(id, doc.ID, doc.Ext))
	if _, err := os.Stat(path); err != nil {
		return errcode.Fail(c, errcode.PRD_FILE_NOT_FOUND, "original file missing on disk")
	}
	c.Set(fiber.HeaderContentType, doc.MimeType)
	c.Set("ETag", `"`+doc.SHA256+`"`)
	if c.Query("download") == "1" {
		return c.Download(path, doc.OriginalName)
	}
	c.Set(fiber.HeaderContentDisposition, `inline; filename*=UTF-8''`+filenameStarEscape(doc.OriginalName))
	return c.SendFile(path)
}

// handleDeletePRDDoc: row + disk file + its own "prd" vectors (per-doc index is the
// whole point — sibling documents keep their chunks), audit, and prune the feature's
// directory when the last document goes.
func (s *Server) handleDeletePRDDoc(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "prd:write", s.projectOfFeature(id))
	if err != nil {
		return err
	}
	docID, _ := idParam(c, "docId")
	doc, err := s.St.GetPRDDocument(docID)
	if err != nil || doc.FeatureID != id {
		return errcode.Fail(c, errcode.PRD_FILE_NOT_FOUND, "PRD document not found")
	}
	if err := s.St.DeletePRDDocument(doc.ID); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.RemoveIndex("prd", doc.ID)
	_ = os.Remove(filepath.Join(s.storageRoot(), prdOriginalPath(id, doc.ID, doc.Ext)))
	if rest, lerr := s.St.ListPRDDocuments(id); lerr == nil && len(rest) == 0 {
		_ = os.RemoveAll(filepath.Join(s.storageRoot(), prdDocDir(id)))
	}
	s.St.Audit(u.ID, u.Name, "feature.prd.delete", "feature", id,
		fmt.Sprintf("doc=%d name=%s", doc.ID, doc.OriginalName))
	return c.JSON(fiber.Map{"ok": true})
}

// deletePRDDocsOfFeature cascades on feature deletion (rows die in the store
// transaction; vectors and the directory are the server's part).
func (s *Server) deletePRDDocsOfFeature(featureID int64) {
	docs, err := s.St.ListPRDDocuments(featureID)
	if err != nil {
		return
	}
	for _, d := range docs {
		s.St.RemoveIndex("prd", d.ID)
	}
	_ = os.RemoveAll(filepath.Join(s.storageRoot(), prdDocDir(featureID)))
}

// filenameStarEscape percent-encodes a display name for filename* (RFC 5987):
// everything outside url-safe ASCII, plus the RFC reserved set, becomes %XX bytes.
func filenameStarEscape(s string) string {
	const reserved = `"%;/\\?<>:*|`
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c <= 0x20 || c >= 0x7f || strings.IndexByte(reserved, c) >= 0 {
			fmt.Fprintf(&b, "%%%02X", c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}
