// org_handlers.go: Layer C — users, groups, the role matrix and the menu-visibility overlay.
package server

import (
	"errors"
	"fmt"
	"sentia/internal/errcode"
	"sentia/internal/model"
	"sentia/internal/store"
	"strings"

	"github.com/gofiber/fiber/v2"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// ---------- Layer C ----------

func (s *Server) handleUsers(c *fiber.Ctx) error {
	// Org-page left pane filters (org-chart spec 2026-11-20): no params = the
	// legacy full list, byte-for-byte.
	search, nodeID, leadOnly := c.Query("search"), int64(c.QueryInt("node_id")), c.Query("lead") == "1"
	if search == "" && nodeID == 0 && !leadOnly {
		users, err := s.St.ListUsers()
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		return c.JSON(users)
	}
	users, err := s.St.ListUsersFiltered(search, nodeID, leadOnly)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(users)
}

// ---------- Org tree (org-chart spec 2026-11-20) ----------

// orgStoreErr maps the store sentinels (and the GORM not-found) onto the ORG_ code
// family; anything else is an internal passthrough.
func orgStoreErr(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return errcode.Fail(c, errcode.ORG_NODE_NOT_FOUND)
	case errors.Is(err, store.ErrOrgCycle):
		return errcode.Fail(c, errcode.ORG_NODE_CYCLE)
	case errors.Is(err, store.ErrOrgDepth):
		return errcode.Fail(c, errcode.ORG_NODE_DEPTH_EXCEEDED, model.OrgMaxDepth)
	case errors.Is(err, store.ErrOrgDupName):
		return errcode.Fail(c, errcode.ORG_NODE_DUPLICATE_NAME)
	case errors.Is(err, store.ErrOrgHasChildren):
		return errcode.Fail(c, errcode.ORG_NODE_HAS_CHILDREN)
	case errors.Is(err, store.ErrOrgAttachment):
		return errcode.Fail(c, errcode.ORG_ATTACHMENT_REQUIRED)
	case errors.Is(err, store.ErrOrgMembershipLimit):
		return errcode.Fail(c, errcode.ORG_MEMBERSHIP_LIMIT, store.OrgMaxIdentities)
	}
	return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
}

// orgRequire is the write-path guard: every mutating /api/org route takes org:write
// (seed matrix admin-only; the project overlay may widen it per project — this page
// is global, so in practice admins only).
func (s *Server) orgRequire(c *fiber.Ctx) (*model.User, error) {
	return s.require(c, "org:write")
}

func (s *Server) handleOrgTree(c *fiber.Ctx) error {
	tree, err := s.St.OrgTree(c.Query("with_members") == "1")
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(tree)
}

func (s *Server) handleOrgNodeCreate(c *fiber.Ctx) error {
	u, err := s.orgRequire(c)
	if err != nil {
		return err
	}
	var body struct {
		Name     string `json:"name"`
		ParentID int64  `json:"parent_id"`
		Type     string `json:"type"`
		Sort     int    `json:"sort"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if strings.TrimSpace(body.Name) == "" {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "name")
	}
	if body.Type == "" {
		body.Type = model.OrgNodeTypeDepartment
	}
	n, err := s.St.OrgNodeCreate(strings.TrimSpace(body.Name), body.ParentID, body.Type, body.Sort)
	if err != nil {
		return orgStoreErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "org.node.create", "org_node", n.ID, fmt.Sprintf("%s type=%s parent=%d", n.Name, n.Type, n.ParentID))
	return c.JSON(n)
}

func (s *Server) handleOrgNodeUpdate(c *fiber.Ctx) error {
	u, err := s.orgRequire(c)
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	var body struct {
		Name     *string `json:"name"`
		ParentID *int64  `json:"parent_id"`
		Sort     *int    `json:"sort"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.Name != nil && strings.TrimSpace(*body.Name) == "" {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "name")
	}
	if body.Name != nil {
		trimmed := strings.TrimSpace(*body.Name)
		body.Name = &trimmed
	}
	n, err := s.St.OrgNodeUpdate(id, body.Name, body.ParentID, body.Sort)
	if err != nil {
		return orgStoreErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "org.node.update", "org_node", n.ID, fmt.Sprintf("%s parent=%d", n.Name, n.ParentID))
	return c.JSON(n)
}

func (s *Server) handleOrgNodeDelete(c *fiber.Ctx) error {
	u, err := s.orgRequire(c)
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	if err := s.St.OrgNodeDelete(id); err != nil {
		return orgStoreErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "org.node.delete", "org_node", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleOrgNodeMembers(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	items, total, err := s.St.OrgNodeMembers(id, c.QueryInt("limit"), c.QueryInt("offset"))
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(fiber.Map{"items": items, "total": total})
}

// handleOrgAttach upserts the (user, node) edge — the drag-drop landing call.
func (s *Server) handleOrgAttach(c *fiber.Ctx) error {
	u, err := s.orgRequire(c)
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	uid, _ := idParam(c, "uid")
	var body struct {
		IsLead bool `json:"is_lead"`
	}
	_ = c.BodyParser(&body) // empty body is fine on drag-drop drops
	if _, err := s.St.GetUser(uid); err != nil {
		return errcode.Fail(c, errcode.NOT_FOUND, "user")
	}
	if err := s.St.OrgAttach(uid, id, body.IsLead); err != nil {
		return orgStoreErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "org.member.attach", "org_node", id, fmt.Sprintf("user=%d lead=%v", uid, body.IsLead))
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleOrgDetach(c *fiber.Ctx) error {
	u, err := s.orgRequire(c)
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	uid, _ := idParam(c, "uid")
	if err := s.St.OrgDetach(uid, id); err != nil {
		return orgStoreErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "org.member.detach", "org_node", id, fmt.Sprintf("user=%d", uid))
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleOrgSetLead(c *fiber.Ctx) error {
	u, err := s.orgRequire(c)
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	uid, _ := idParam(c, "uid")
	var body struct {
		IsLead bool `json:"is_lead"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.OrgSetLead(uid, id, body.IsLead); err != nil {
		return orgStoreErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "org.member.lead", "org_node", id, fmt.Sprintf("user=%d lead=%v", uid, body.IsLead))
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleCreateUser(c *fiber.Ctx) error {
	u, err := s.require(c, "org:write")
	if err != nil {
		return err
	}
	var body struct {
		Email            string   `json:"email"`
		Name             string   `json:"name"`
		Password         string   `json:"password"`
		GeneratePassword bool     `json:"generate_password"`
		IsAdmin          bool     `json:"is_admin"`
		Groups           []string `json:"groups"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// Onboarding spec §5.2/§6.2: the backend is the only generation path; a manual
	// password (invite modal advanced option) must satisfy the user-chosen policy.
	pw, generated, code := resolveCreatePassword(body.Password, body.GeneratePassword)
	if code != "" {
		return errcode.Fail(c, code)
	}
	nu, err := s.St.CreateUser(body.Email, body.Name, pw, body.IsAdmin, body.Groups, model.CredentialStateInit)
	if err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "user.create", "user", nu.ID, body.Email)
	// The plaintext is returned exactly once, on this creation response (spec §6.2).
	resp := struct {
		model.User
		InitialPassword string `json:"initial_password,omitempty"`
	}{User: *nu}
	if generated {
		resp.InitialPassword = pw
	}
	return c.JSON(resp)
}

func (s *Server) handleUpdateUser(c *fiber.Ctx) error {
	me := userOf(c)
	id, _ := idParam(c, "id")
	if me.ID != id && !me.IsAdmin {
		return errcode.Fail(c, errcode.PERM_DENIED, "only self or admin")
	}
	var body struct {
		Name        string `json:"name"`
		IsAdmin     bool   `json:"is_admin"`
		ActiveGroup string `json:"active_group"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// Anti-privilege-escalation: is_admin is admin-writable only; a regular user editing themselves is forced to false
	if !me.IsAdmin {
		body.IsAdmin = false
	}
	if err := s.St.UpdateUser(id, body.Name, body.IsAdmin, body.ActiveGroup); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(me.ID, me.Name, "user.update", "user", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleDeleteUser(c *fiber.Ctx) error {
	u, err := s.require(c, "org:write")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	if id == u.ID {
		return bodyErr(c, errors.New("cannot delete yourself"))
	}
	if err := s.St.DeleteUser(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "user.delete", "user", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

// handleSetPassword upgrades the legacy reset into "reissue an initial
// password" (onboarding spec §6.2) with a permission split (review M2a):
// an admin reissues for anyone (plaintext stashed, member back to init —
// generate_password mints and echoes a fresh mnemonic); a non-admin may reset
// only their OWN password, verified against the old one, which lands as their
// private secret (normal state, stash wiped); anything else is denied.
func (s *Server) handleSetPassword(c *fiber.Ctx) error {
	me := userOf(c)
	id, _ := idParam(c, "id")
	switch resolveResetPath(me.ID, me.IsAdmin, id) {
	case "denied":
		return errcode.Fail(c, errcode.PERM_DENIED, "only self or admin")
	}
	var body struct {
		Password         string `json:"password"`
		GeneratePassword bool   `json:"generate_password"`
		OldPassword      string `json:"old_password"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if !me.IsAdmin {
		// Self path: old password proof + policy; never stashed, state normal.
		if bcrypt.CompareHashAndPassword([]byte(me.PasswordHash), []byte(body.OldPassword)) != nil {
			return errcode.Fail(c, errcode.AUTH_INVALID_CREDENTIALS)
		}
		if !store.PasswordMeetsPolicy(body.Password) {
			return errcode.Fail(c, errcode.USER_PASSWORD_TOO_WEAK)
		}
		if err := s.St.SetPasswordSelf(id, body.Password); err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		s.St.Audit(me.ID, me.Name, "user.password.self_reset", "user", id, "")
		return c.JSON(fiber.Map{"ok": true})
	}
	pw, generated, code := resolveCreatePassword(body.Password, body.GeneratePassword)
	if code != "" {
		return errcode.Fail(c, code)
	}
	if err := s.St.SetPasswordAsInitial(id, pw); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errcode.Fail(c, errcode.NOT_FOUND) // NOT_FOUND's template is argless
		}
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(me.ID, me.Name, "user.password.reset", "user", id, "")
	resp := fiber.Map{"ok": true}
	if generated {
		resp["initial_password"] = pw
	}
	return c.JSON(resp)
}

// handleGetInitialPassword serves the members-page view/copy affordance
// (onboarding spec §6.2): org:write only, init state with a non-empty stash
// only, every view audited.
func (s *Server) handleGetInitialPassword(c *fiber.Ctx) error {
	u, err := s.require(c, "org:write")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	target, err := s.St.GetUser(id)
	if err != nil {
		return errcode.Fail(c, errcode.NOT_FOUND, "user")
	}
	if target.CredentialState != model.CredentialStateInit || target.InitialPassword == "" {
		return errcode.Fail(c, errcode.USER_INITIAL_PASSWORD_UNAVAILABLE)
	}
	s.St.Audit(u.ID, u.Name, "user.initial_password.view", "user", id, target.Email)
	return c.JSON(fiber.Map{"password": target.InitialPassword, "credential_state": target.CredentialState})
}

// handleMeCredentials is the first-login self-setup and (P1) self-service
// change endpoint (onboarding spec §6.2): display name + new password; the
// old password is waived in the init state and required once normal.
func (s *Server) handleMeCredentials(c *fiber.Ctx) error {
	me := userOf(c)
	var body struct {
		Name        string `json:"name"`
		NewPassword string `json:"new_password"`
		OldPassword string `json:"old_password"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if strings.TrimSpace(body.Name) == "" {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "name")
	}
	if code := evaluateCredentialUpdate(me.CredentialState, me.InitialPassword, me.PasswordHash, body.OldPassword, body.NewPassword); code != "" {
		return errcode.Fail(c, code)
	}
	if err := s.St.CompleteFirstLogin(me.ID, body.Name, body.NewPassword); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(me.ID, me.Name, "user.credentials.self_update", "user", me.ID, "")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleSetUserGroup(c *fiber.Ctx) error {
	u, err := s.require(c, "org:write")
	if err != nil {
		return err
	}
	id, _ := idParam(c, "id")
	var body struct {
		Group  string `json:"group"`
		Member bool   `json:"member"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SetUserGroup(id, body.Group, body.Member); err != nil {
		return bodyErr(c, err)
	}
	s.St.Audit(u.ID, u.Name, "user.group", "user", id, fmt.Sprintf("%s=%v", body.Group, body.Member))
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleGroups(c *fiber.Ctx) error {
	groups, err := s.St.ListGroups()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(groups)
}

func (s *Server) handleGroupMembers(c *fiber.Ctx) error {
	members, err := s.St.GroupMembers(c.Params("name"))
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(members)
}

func (s *Server) handleMatrix(c *fiber.Ctx) error {
	m, err := s.St.ListMatrix()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(m)
}

func (s *Server) handleSetMatrix(c *fiber.Ctx) error {
	u, err := s.require(c, "matrix:write")
	if err != nil {
		return err
	}
	var body model.RoleMatrixEntry
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if err := s.St.SetMatrix(body.Role, body.Action, body.Allowed); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "matrix.update", "role_matrix", 0, fmt.Sprintf("%s %s=%v", body.Role, body.Action, body.Allowed))
	return c.JSON(fiber.Map{"ok": true})
}

// handleMenuVisibility returns the Org.vue third-tab snapshot (spec §12): enabled registry rows (the
// client groups them into separator rows), the role-universe columns, deny-only overrides, and derived
// per-cell visibility for the three-state checkbox semantics.
func (s *Server) handleMenuVisibility(c *fiber.Ctx) error {
	snap, err := s.St.MenuVisibilityMatrix()
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(snap)
}

// handleSetMenuVisibility upserts one deny-only cell (PUT /menu-visibility {role, menu_key, hidden}).
// Guard clauses (spec §12): role=admin is rejected — is_admin bypasses the overlay entirely, so admin rows are dead
// data and the org menu stays manageable (anti-lockout); unknown roles and unknown menu keys are rejected to avoid
// dead rows (S11 review main: role must exist in the builtin+groups_+matrix universe).
// hidden=false clears the cell, keeping the table strictly deny-only.
func (s *Server) handleSetMenuVisibility(c *fiber.Ctx) error {
	u, err := s.require(c, "matrix:write")
	if err != nil {
		return err
	}
	var body model.MenuVisibility
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if body.Role == "" || body.MenuKey == "" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, fmt.Errorf("role and menu_key are required"))
	}
	if body.Role == "admin" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, fmt.Errorf("admin is exempt from menu hiding"))
	}
	if !s.St.RoleExists(body.Role) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, fmt.Errorf("unknown role %q", body.Role))
	}
	if !s.St.MenuKeyExists(body.MenuKey) {
		// NOT_FOUND's template carries no placeholder, so no interpolated arg is passed.
		return errcode.Fail(c, errcode.NOT_FOUND)
	}
	if body.Hidden {
		err = s.St.SetMenuHidden(body.Role, body.MenuKey, true)
	} else {
		err = s.St.ClearMenuHidden(body.Role, body.MenuKey)
	}
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "menuvis.update", "menu_visibility", 0,
		fmt.Sprintf("%s %s hidden=%v", body.Role, body.MenuKey, body.Hidden))
	return c.JSON(fiber.Map{"ok": true})
}

// handleClearMenuVisibility removes one cell's override (un-hide → derived visibility again).
func (s *Server) handleClearMenuVisibility(c *fiber.Ctx) error {
	u, err := s.require(c, "matrix:write")
	if err != nil {
		return err
	}
	role, key := c.Params("role"), c.Params("menu_key")
	if role == "" || key == "" {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, fmt.Errorf("role and menu_key are required"))
	}
	if err := s.St.ClearMenuHidden(role, key); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "menuvis.update", "menu_visibility", 0, fmt.Sprintf("%s %s cleared", role, key))
	return c.JSON(fiber.Map{"ok": true})
}

// handleResetMenuVisibility wipes the whole overlay table (the "restore all defaults" action, spec §12).
func (s *Server) handleResetMenuVisibility(c *fiber.Ctx) error {
	u, err := s.require(c, "matrix:write")
	if err != nil {
		return err
	}
	if err := s.St.ClearAllMenuVisibility(); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "menuvis.reset", "menu_visibility", 0, "all")
	return c.JSON(fiber.Map{"ok": true})
}
