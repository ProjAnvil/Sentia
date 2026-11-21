// md_assets.go: context-scoped markdown image assets for item forms that have no
// document identity yet (2026-11-21 ruling: the defect/feature creation forms ride the
// unified Vditor editor with image upload). Unlike doc-assets (folder-per-document under
// doc-files/), these land in one flat md-files/ bucket — the owning entity stores only
// the relative `assets/<file>` reference inside its markdown fields, the same portability
// contract the docs editor established.
//
// Authorization maps the upload context to the SAME action the entity's own create
// endpoint requires, so the upload gate can never be weaker than the write it serves.
package server

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
)

// mdAssetAction maps an upload context to its governing write action (mirrors the
// entity create endpoints: defects.go defect:write, features_handlers.go feature:write,
// testcases_handlers.go testcase:write).
var mdAssetAction = map[string]string{
	"defect":   "defect:write",
	"feature":  "feature:write",
	"testcase": "testcase:write",
}

// handleMDAssetUpload stores images for a context-scoped markdown editor. Multipart
// files[0..n] only (the online-URL paste ingest stays a doc-assets feature — the item
// forms' clipboard flow carries image FILES, not URLs).
func (s *Server) handleMDAssetUpload(c *fiber.Ctx) error {
	ctxAction, ok := mdAssetAction[c.FormValue("ctx")]
	if !ok {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "ctx must be one of defect|feature|testcase")
	}
	u, err := s.require(c, ctxAction)
	if err != nil {
		return err
	}
	dir := filepath.Join(s.DataDir, "md-files")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}

	out := []docAssetResponse{}
	for i := 0; ; i++ {
		fh, ferr := c.FormFile(fmt.Sprintf("files[%d]", i))
		if ferr != nil {
			break
		}
		if fh.Size > docAssetMaxBytes {
			return errcode.Fail(c, errcode.PAYLOAD_TOO_LARGE, "image exceeds the 10MB limit")
		}
		f, ferr := fh.Open()
		if ferr != nil {
			return bodyErr(c, ferr)
		}
		raw, rerr := io.ReadAll(io.LimitReader(f, docAssetMaxBytes+1))
		f.Close()
		if rerr != nil {
			return bodyErr(c, rerr)
		}
		ext, ok := sniffImage(raw)
		if !ok {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
				fmt.Sprintf("%s is not a decodable png/jpg/gif/webp image", fh.Filename))
		}
		file, serr := storeDocAsset(dir, ext, raw)
		if serr != nil {
			return errcode.FailWrap(c, serr, errcode.INTERNAL_ERROR, serr)
		}
		out = append(out, docAssetResponse{
			Name: file,
			Ref:  "assets/" + file,
			URL:  "/api/md-files/" + file,
		})
	}
	if len(out) == 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "no image parts (files[0..]) found")
	}
	s.St.Audit(u.ID, u.Name, "md.asset", c.FormValue("ctx"), 0, fmt.Sprintf("count=%d", len(out)))
	return c.JSON(out)
}

// handleMDAsset serves one stored image. feature:read mirrors the comment/defect file
// read gates — item bodies (and their inline images) are project-readable content.
func (s *Server) handleMDAsset(c *fiber.Ctx) error {
	if _, err := s.require(c, "feature:read"); err != nil {
		return err
	}
	name := filepath.Base(c.Params("name")) // path traversal guard: base only
	data, err := os.ReadFile(filepath.Join(s.DataDir, "md-files", name))
	if err != nil {
		return errcode.Fail(c, errcode.NOT_FOUND, "asset not found")
	}
	mime, ok := defectAttachmentMIME[strings.ToLower(filepath.Ext(name))]
	if !ok {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "unsupported asset type")
	}
	c.Set(fiber.HeaderContentType, mime)
	c.Set(fiber.HeaderContentDisposition, "inline")
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set(fiber.HeaderCacheControl, "private, max-age=86400")
	return c.Send(data)
}
