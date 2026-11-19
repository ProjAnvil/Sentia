// testcases_handlers.go: A5 test-case CRUD.
package server

import (
	"fmt"
	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
	"strconv"

	"github.com/gofiber/fiber/v2"
)

// ---------- A5 Test cases ----------

// handleTestCases lists test cases; ?feature_id= / ?project_id= filters (spec §4.1).
func (s *Server) handleTestCases(c *fiber.Ctx) error {
	featureID, _ := strconv.ParseInt(c.Query("feature_id"), 10, 64)
	q, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ids, all := s.scopeProjectList(c, q)
	out := []model.TestCase{}
	if all {
		l, err := s.St.ListTestCases(featureID, q)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		out = l
	} else {
		for _, id := range ids { // DR4: non-sysadmins narrow to the union of their member projects
			l, _ := s.St.ListTestCases(featureID, id)
			out = append(out, l...)
		}
	}
	return c.JSON(out)
}

func (s *Server) handleCreateTestCase(c *fiber.Ctx) error {
	u, err := s.require(c, "testcase:write")
	if err != nil {
		return err
	}
	var tc model.TestCase
	if err := c.BodyParser(&tc); err != nil {
		return bodyErr(c, err)
	}
	// Test-case project check: with overlay-granted authorization, creation is limited to the project of the case's feature
	if !s.St.Allowed(u, "testcase:write") {
		if _, err := s.requireProject(c, "testcase:write", s.projectOfFeature(tc.FeatureID)); err != nil {
			return err
		}
	}
	if err := s.St.CreateTestCase(&tc); err != nil {
		return bodyErr(c, err)
	}
	s.St.IndexEntity(store.ChunkSource{EntityType: "testcase", EntityID: tc.ID,
		Title: "用例: " + tc.Title, Text: tc.Preconditions + "\n" + tc.Steps + "\n" + tc.Expected})
	s.St.Audit(u.ID, u.Name, "testcase.create", "testcase", tc.ID, tc.Title)
	s.touchGraph()
	return c.JSON(tc)
}

func (s *Server) handleUpdateTestCase(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "testcase:write", s.projectOfTestCase(id))
	if err != nil {
		return err
	}
	var tc model.TestCase
	if err := c.BodyParser(&tc); err != nil {
		return bodyErr(c, err)
	}
	tc.ID = id
	if err := s.St.UpdateTestCase(&tc); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "testcase.update", "testcase", id, fmt.Sprintf("result=%s", tc.Result))
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleDeleteTestCase(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.requireProject(c, "testcase:write", s.projectOfTestCase(id))
	if err != nil {
		return err
	}
	if err := s.St.DeleteTestCase(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.RemoveIndex("testcase", id)
	s.St.Audit(u.ID, u.Name, "testcase.delete", "testcase", id, "")
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true})
}
