// docs_assets.go: folder-scoped assets for the online markdown documents (2026-11-20 ruling):
// one folder per document identity (spec|plan × system-requirement id) under <dataDir>/doc-files/,
// holding the document's uploaded/pasted images side-by-side with the relative-path references
// the editor inserts (assets/<uuid>.<ext>). Two ingest paths share one validator:
//
//	multipart files  — the editor's upload/paste-of-file flow
//	JSON {url}       — a pasted online image: the server downloads it, verifies the binary is
//	                   really an image (stdlib only: http.DetectContentType magic bytes plus
//	                   image.DecodeConfig parseability), then stores it — never a blind proxy.
package server

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
)

// docAssetDir resolves the document's asset directory (creating it) from :type/:id.
// Caller-input problems come back as plain errors — the handlers map them to coded exits.
func (s *Server) docAssetDir(typ string, id int64) (string, error) {
	if typ != "spec" && typ != "plan" {
		return "", fmt.Errorf("type must be spec|plan")
	}
	if _, err := s.St.GetSystemRequirement(id); err != nil {
		return "", errNotFoundSystemRequirement
	}
	dir := filepath.Join(s.DataDir, "doc-files", fmt.Sprintf("%s-%d", typ, id), "assets")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// errNotFoundSystemRequirement marks the unknown-entity branch of docAssetDir (the store's
// ErrNotFound wraps gorm's sentinel; this local marker keeps the mapping call-site simple).
var errNotFoundSystemRequirement = fmt.Errorf("system requirement not found")

// sniffImage verifies raw bytes are a genuinely decodable image and returns the canonical
// extension. stdlib only: http.DetectContentType reads the magic-byte prefix, then
// image.DecodeConfig proves the header actually parses (a PNG prefix on garbage fails here).
// WebP passes DetectContentType but has no stdlib decoder — header sniff is its only check.
func sniffImage(raw []byte) (ext string, ok bool) {
	mime := http.DetectContentType(raw)
	switch mime {
	case "image/png":
		if _, _, err := image.DecodeConfig(bytes.NewReader(raw)); err != nil {
			return "", false
		}
		return ".png", true
	case "image/jpeg":
		if _, _, err := image.DecodeConfig(bytes.NewReader(raw)); err != nil {
			return "", false
		}
		return ".jpg", true
	case "image/gif":
		if _, _, err := image.DecodeConfig(bytes.NewReader(raw)); err != nil {
			return "", false
		}
		return ".gif", true
	case "image/webp":
		return ".webp", true
	}
	return "", false
}

// docAsset limits.
const (
	docAssetMaxBytes = 10 << 20 // per image, the comment-attachment precedent
	docAssetURLLimit = 5 << 20  // read cap for a downloaded online image
)

// docAssetResponse is one stored asset: ref is the RELATIVE markdown reference the editor
// inserts (assets/<file>); url is the API path readers resolve it through.
type docAssetResponse struct {
	Name string `json:"name"`
	Ref  string `json:"ref"` // relative path inserted into the markdown source
	URL  string `json:"url"` // /api/docs/<type>/<id>/assets/<file>
}

// handleDocAssetUpload ingests images for one document. Accepts either multipart
// (files[0..n], the editor's file/paste upload) or JSON {"urls":[...]} (pasted online
// images, downloaded and verified server-side).
func (s *Server) handleDocAssetUpload(c *fiber.Ctx) error {
	typ := c.Params("type")
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "prd:write", s.projectOfSystemRequirement(id))
	if err != nil {
		return err
	}
	dir, derr := s.docAssetDir(typ, id)
	if derr != nil {
		if derr == errNotFoundSystemRequirement {
			return errcode.Fail(c, errcode.SYSREQ_NOT_FOUND)
		}
		if derr.Error() == "type must be spec|plan" {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, derr.Error())
		}
		return errcode.FailWrap(c, derr, errcode.INTERNAL_ERROR, derr)
	}

	out := []docAssetResponse{}
	if strings.HasPrefix(c.Get(fiber.HeaderContentType), "application/json") {
		var body struct {
			URLs []string `json:"urls"`
		}
		if err := c.BodyParser(&body); err != nil {
			return bodyErr(c, err)
		}
		if len(body.URLs) == 0 || len(body.URLs) > 8 {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "urls must carry 1..8 entries")
		}
		for _, raw := range body.URLs {
			data, ext, bad, ferr := s.fetchOnlineImage(c.UserContext(), raw)
			if ferr != nil {
				if bad {
					return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, ferr.Error())
				}
				return errcode.FailWrap(c, ferr, errcode.UPSTREAM_UNAVAILABLE, ferr)
			}
			file, err := storeDocAsset(dir, ext, data)
			if err != nil {
				return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
			}
			out = append(out, docAssetOf(typ, id, file))
		}
	} else {
		for i := 0; ; i++ {
			fh, ferr := c.FormFile(fmt.Sprintf("files[%d]", i))
			if ferr != nil {
				break
			}
			if fh.Size > docAssetMaxBytes {
				return errcode.Fail(c, errcode.PRD_FILE_TOO_LARGE, "image exceeds the 10MB limit")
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
			out = append(out, docAssetOf(typ, id, file))
		}
		if len(out) == 0 {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "no image parts (files[0..]) found")
		}
	}
	s.St.Audit(u.ID, u.Name, "doc.asset", typ, id, fmt.Sprintf("count=%d", len(out)))
	return c.JSON(out)
}

// docAssetOf builds the response row for a stored file.
func docAssetOf(typ string, id int64, file string) docAssetResponse {
	return docAssetResponse{
		Name: filepath.Base(file),
		Ref:  "assets/" + filepath.Base(file),
		URL:  fmt.Sprintf("/api/docs/%s/%d/assets/%s", typ, id, filepath.Base(file)),
	}
}

// storeDocAsset writes the bytes under a collision-proof name and returns it.
func storeDocAsset(dir, ext string, data []byte) (string, error) {
	file := fmt.Sprintf("%d%s", time.Now().UnixNano(), ext)
	if err := os.WriteFile(filepath.Join(dir, file), data, 0o644); err != nil {
		return "", err
	}
	return file, nil
}

// fetchOnlineImage downloads a pasted online image and verifies it is a real image binary.
// bad=true marks caller-input problems (bad URL scheme, private target, non-image bytes) —
// VALIDATION class; otherwise the failure is upstream. SSRF guard: http(s) only, the resolved
// host must not be private/loopback/link-local, and every redirect hop re-applies the check.
func (s *Server) fetchOnlineImage(ctx context.Context, rawURL string) (data []byte, ext string, bad bool, err error) {
	parsed, perr := url.Parse(strings.TrimSpace(rawURL))
	if perr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, "", true, fmt.Errorf("url must be an absolute http(s) link")
	}
	client := &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("too many redirects")
			}
			return checkPublicHost(req.URL)
		},
	}
	if herr := checkPublicHost(parsed); herr != nil {
		return nil, "", true, herr
	}
	req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if rerr != nil {
		return nil, "", false, rerr
	}
	req.Header.Set("User-Agent", "Sentia-DocAsset/1.0")
	resp, derr := client.Do(req)
	if derr != nil {
		return nil, "", false, derr
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", false, fmt.Errorf("image fetch status %d", resp.StatusCode)
	}
	raw, rrerr := io.ReadAll(io.LimitReader(resp.Body, docAssetURLLimit+1))
	if rrerr != nil {
		return nil, "", false, rrerr
	}
	if len(raw) > docAssetURLLimit {
		return nil, "", true, fmt.Errorf("online image exceeds the 5MB limit")
	}
	e, ok := sniffImage(raw)
	if !ok {
		return nil, "", true, fmt.Errorf("the URL did not serve a decodable png/jpg/gif/webp image")
	}
	return raw, e, false, nil
}

// docAssetSSRFDisabled is a test-only seam: the online-fetch tests run against a loopback
// httptest server, which the guard (correctly) refuses in production.
var docAssetSSRFDisabled bool

// checkPublicHost rejects private/loopback/link-local targets (SSRF guard).
func checkPublicHost(u *url.URL) error {
	if docAssetSSRFDisabled {
		return nil
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("empty host")
	}
	if ip := net.ParseIP(host); ip != nil {
		if !ip.IsGlobalUnicast() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
			return fmt.Errorf("refusing to fetch a private address (%s)", host)
		}
		return nil
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		return fmt.Errorf("host lookup failed: %w", err)
	}
	for _, ip := range ips {
		if !ip.IsGlobalUnicast() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
			return fmt.Errorf("refusing to fetch a private address behind %s", host)
		}
	}
	return nil
}

// handleDocAsset serves one stored image (relative references resolve through this path;
// feature:read project gate keeps documents and their assets under the same visibility).
func (s *Server) handleDocAsset(c *fiber.Ctx) error {
	typ := c.Params("type")
	id, _ := idParam(c, "id")
	if _, err := s.requireProject(c, "feature:read", s.projectOfSystemRequirement(id)); err != nil {
		return err
	}
	if typ != "spec" && typ != "plan" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "type must be spec|plan")
	}
	name := filepath.Base(c.Params("name")) // path traversal guard: base only
	data, err := os.ReadFile(filepath.Join(s.DataDir, "doc-files", fmt.Sprintf("%s-%d", typ, id), "assets", name))
	if err != nil {
		return errcode.Fail(c, errcode.NOT_FOUND, "asset not found")
	}
	mime := http.DetectContentType(data)
	if !strings.HasPrefix(mime, "image/") {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "stored asset is not an image")
	}
	c.Set(fiber.HeaderContentType, mime)
	c.Set(fiber.HeaderContentDisposition, "inline")
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set(fiber.HeaderCacheControl, "private, max-age=86400")
	return c.Send(data)
}
