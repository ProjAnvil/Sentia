// design_versions_handlers.go: HTTP surface for design version iteration. Creating and confirming
// a version are human-triggered buttons; the AI surface only produces drafts (see mcpserver.go).
package server

import (
	"errors"
	"fmt"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
)

func (s *Server) mountDesignVersionRoutes(api fiber.Router) {
	api.Get("/design/registry/:designId/versions", s.handleDesignVersionList)
	api.Post("/design/registry/:designId/versions", s.handleDesignVersionCreate)
	api.Put("/design/versions/:id/confirm", s.handleDesignVersionConfirm)
	api.Put("/design/versions/:id/status", s.handleDesignVersionStatus)
}

// handleDesignVersionList: GET /api/design/registry/:designId/versions
func (s *Server) handleDesignVersionList(c *fiber.Ctx) error {
	rows, err := s.St.ListDesignVersions(c.Params("designId"))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(rows)
}

// handleDesignVersionCreate: POST /api/design/registry/:designId/versions — clone the current
// confirmed version into a new draft version. The older version becomes non-current implicitly.
func (s *Server) handleDesignVersionCreate(c *fiber.Ctx) error {
	designID := c.Params("designId")
	u, err := s.authorizeDesignVersionWrite(c, designID)
	if err != nil {
		return err
	}
	v, _, err := s.St.CreateDesignVersion(designID, nil)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
		}
		if errors.Is(err, store.ErrDesignNoConfirmedVersion) {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
				"a confirmed version is required before creating a new version")
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "design.version.create", "design", v.ID,
		fmt.Sprintf("%s v%d", v.DesignID, v.Version))
	return c.JSON(v)
}

// handleDesignVersionConfirm: PUT /api/design/versions/:id/confirm — the human confirm button.
func (s *Server) handleDesignVersionConfirm(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.authorizeVersionIDWrite(c, id)
	if err != nil {
		return err
	}
	v, err := s.St.ConfirmDesignVersion(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
		}
		if errors.Is(err, store.ErrDesignStatusTransition) {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "version is not a draft")
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "design.version.confirm", "design", v.ID,
		fmt.Sprintf("%s v%d", v.DesignID, v.Version))
	s.touchGraph()
	return c.JSON(v)
}

// handleDesignVersionStatus: PUT /api/design/versions/:id/status — only "submit for review".
func (s *Server) handleDesignVersionStatus(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.authorizeVersionIDWrite(c, id); err != nil {
		return err
	}
	v, err := s.St.SetDesignVersionStatus(id, body.Status)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
		}
		if errors.Is(err, store.ErrDesignStatusTransition) {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
				"only draft -> in_review is allowed; confirmation has its own button")
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(v)
}

// authorizeDesignVersionWrite resolves the owning repo's project through the design's registry row.
func (s *Server) authorizeDesignVersionWrite(c *fiber.Ctx, designID string) (*model.User, error) {
	r, err := s.St.GetDesignRegistry(designID)
	if err != nil {
		return nil, errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
	}
	return s.authorizeDesignStatus(c, r)
}

func (s *Server) authorizeVersionIDWrite(c *fiber.Ctx, versionID int64) (*model.User, error) {
	r, err := s.St.RegistryOfVersion(versionID)
	if err != nil {
		return nil, errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
	}
	return s.authorizeDesignStatus(c, r)
}
