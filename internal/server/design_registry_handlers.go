// design_registry_handlers.go: HTTP surface for the unified design identity + lifecycle status.
// Every design (api / cache / enum / db) is addressed by its DS key here; the legacy per-kind
// endpoints stay the content plane. Read side needs only login + feature:read (the /api group gate);
// status writes use the same entity:write + project-overlay gate as confirm/reject.
package server

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
)

// mountDesignRegistryRoutes registers the read/status surface under /design/registry.
func (s *Server) mountDesignRegistryRoutes(api fiber.Router) {
	api.Get("/design/registry", s.handleDesignRegistryList)
	api.Get("/design/registry/:designId", s.handleDesignRegistryGet)
	api.Put("/design/registry/:designId/status", s.handleDesignRegistryStatus)
	s.mountDesignVersionRoutes(api)
}

// handleDesignRegistryList: GET /api/design/registry?kind=db — lazily issues DS keys first, so a
// freshly created design is always present. An unknown kind is a 400, not an empty list.
func (s *Server) handleDesignRegistryList(c *fiber.Ctx) error {
	kind := strings.TrimSpace(c.Query("kind"))
	if kind != "" && !store.IsRegistryKind(kind) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			fmt.Sprintf("unknown design kind %q", kind))
	}
	rows, err := s.St.ListDesignRegistry(kind)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(rows)
}

// handleDesignRegistryGet: GET /api/design/registry/:designId — resolves a DS key to its kind,
// source id, status and source. Unknown key -> DESIGN_NOT_FOUND.
func (s *Server) handleDesignRegistryGet(c *fiber.Ctx) error {
	r, err := s.St.GetDesignRegistry(c.Params("designId"))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(r)
}

// handleDesignRegistryStatus: PUT /api/design/registry/:designId/status {status:...}.
// The transition graph lives in the store; invalid transitions -> 400. Writes are gated by the
// owning repo's project for the three local kinds (same as single confirm/reject) and by the
// global entity:write grant for API designs, which have no project dimension.
func (s *Server) handleDesignRegistryStatus(c *fiber.Ctx) error {
	var body struct {
		Status string `json:"status"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	next := strings.TrimSpace(body.Status)
	if !store.ValidDesignStatus(next) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			fmt.Sprintf("unknown design status %q", next))
	}
	designID := c.Params("designId")
	cur, err := s.St.GetDesignRegistry(designID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	u, err := s.authorizeDesignStatus(c, cur)
	if err != nil {
		return err
	}
	updated, err := s.St.SetDesignStatus(designID, next)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errcode.FailWrap(c, err, errcode.DESIGN_NOT_FOUND)
		}
		if errors.Is(err, store.ErrDesignStatusTransition) {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
				fmt.Sprintf("cannot change design status from %q to %q", cur.Status, next))
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "design.status", "design", cur.RefID,
		fmt.Sprintf("%s: %s -> %s", designID, cur.Status, next))
	s.touchGraph() // human_confirmed/deprecated change DEFINES edges
	return c.JSON(updated)
}

// authorizeDesignStatus resolves the project through the owning repo when the kind has a local
// row. A tombstone (source row already deleted) falls back to the global grant.
func (s *Server) authorizeDesignStatus(c *fiber.Ctx, r *model.DesignRegistry) (*model.User, error) {
	kind, ok := store.DesignKindOfRegistry(r.Kind)
	if !ok {
		return s.require(c, "entity:write")
	}
	row, err := s.St.GetDesign(kind, r.RefID)
	if err != nil {
		return s.require(c, "entity:write")
	}
	return s.requireProject(c, "entity:write", s.projectOfDesign(row))
}
