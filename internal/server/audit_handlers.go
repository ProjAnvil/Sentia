// audit_handlers.go: the audit log query.
package server

import (
	"fmt"
	"sentia/internal/errcode"
	"sentia/internal/store"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
)

// ---------- Audit ----------

func (s *Server) handleAudit(c *fiber.Ctx) error {
	if _, err := s.require(c, "audit:read"); err != nil {
		return err
	}
	var eid, beforeID int64
	if v := c.Query("entity_id"); v != "" {
		eid, _ = strconv.ParseInt(v, 10, 64)
	}
	// before_id keyset pagination (progressive enhancement): fetch the batch of earlier ids, letting the
	// frontend's 300-item cap page backwards client-side; when absent, behavior is identical to the original endpoint.
	if v := c.Query("before_id"); v != "" {
		beforeID, _ = strconv.ParseInt(v, 10, 64)
	}
	// since/until time window (platform hardening §4): RFC3339 bounds, both optional,
	// applied as WHERE before the keyset filter. A malformed timestamp is a coded 400,
	// never a silently ignored parameter.
	var since, until time.Time
	for _, p := range []struct {
		name string
		val  string
		dest *time.Time
	}{
		{"since", c.Query("since"), &since},
		{"until", c.Query("until"), &until},
	} {
		if p.val == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, p.val)
		if err != nil {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
				fmt.Sprintf("%s must be an RFC3339 timestamp, got %q", p.name, p.val))
		}
		// PH-T5 review round 1: rows persist ts as UTC RFC3339 text ("...Z"), so an
		// offset-form bound (e.g. +08:00) must be normalized to its UTC instant —
		// kept as-is, the bound text compares lexically against the Z rows and the
		// window is wrong (reviewer-reproduced 0-matches-should-be-1).
		*p.dest = t.UTC()
	}
	list, err := s.St.ListAudit(store.AuditFilter{
		EntityType: c.Query("entity_type"), EntityID: eid, BeforeID: beforeID, Limit: 300,
		Since: since, Until: until,
	})
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(list)
}
