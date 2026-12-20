// Package store: users, sessions, groups, role x action matrix (layer C + A7). GORM implementation.
package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"strings"

	"sentia/internal/model"
)

// ---------- Users ----------

// CreateUser creates a user. credentialState decides the initial lifecycle:
// CredentialStateInit stashes the plaintext password for admin hand-off
// display (all member-creation paths); CredentialStateNormal is the bootstrap
// admin path with no stash (onboarding spec §5.3/§5.4).
func (s *Store) CreateUser(email, name, password string, isAdmin bool, groups []string, credentialState string) (*model.User, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	ag := "product"
	if len(groups) > 0 {
		ag = groups[0]
	}
	stash := ""
	if credentialState == model.CredentialStateInit {
		stash = password
	}
	u := &model.User{Email: email, Name: name, PasswordHash: string(hash), IsAdmin: isAdmin, CredentialState: credentialState, InitialPassword: stash, ActiveGroup: ag, CreatedAt: Now()}
	if err := s.db.Create(u).Error; err != nil {
		return nil, err
	}
	for _, g := range groups {
		if err := s.SetUserGroup(u.ID, g, true); err != nil {
			return nil, err
		}
	}
	return u, nil
}

// SetPasswordAsInitial reissues an initial password (admin reset / regenerate):
// new hash, new plaintext stash, state back to init so the member must
// complete first-login again (spec §6.2 password endpoint upgrade).
func (s *Store) SetPasswordAsInitial(id int64, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	res := s.db.Model(&model.User{}).Where("id = ?", id).
		Updates(map[string]any{"password_hash": string(hash), "initial_password": password, "credential_state": model.CredentialStateInit})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound // review M2b: no silent 200 for a missing user
	}
	return nil
}

// SetPasswordSelf applies a member's own reset (non-admin path of the reset
// endpoint, review M2a): the new password is the member's secret alone —
// normal state, stash wiped, nothing re-enters the hand-off stash.
func (s *Store) SetPasswordSelf(id int64, newPassword string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	res := s.db.Model(&model.User{}).Where("id = ?", id).
		Updates(map[string]any{"password_hash": string(hash), "initial_password": "", "credential_state": model.CredentialStateNormal})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// CompleteFirstLogin applies the member's self-set credentials: display name
// update, own password, state normal, plaintext stash wiped in the same
// transaction (spec §5.4).
func (s *Store) CompleteFirstLogin(id int64, name, newPassword string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		return tx.Model(&model.User{}).Where("id = ?", id).
			Updates(map[string]any{"name": name, "password_hash": string(hash), "initial_password": "", "credential_state": model.CredentialStateNormal}).Error
	})
}

// HasNonAdminUser reports whether at least one non-admin member exists —
// the first_run gate for the onboarding wizard (spec §4.1).
func (s *Store) HasNonAdminUser() (bool, error) {
	var n int64
	err := s.db.Model(&model.User{}).Where("is_admin = ?", false).Count(&n).Error
	return n > 0, err
}

func (s *Store) GetUser(id int64) (*model.User, error) {
	var u model.User
	if err := s.db.First(&u, id).Error; err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Store) GetUserByEmail(email string) (*model.User, error) {
	var u model.User
	// Find instead of First: the email may not exist (first seed, login typo); Find produces no record-not-found log
	if err := s.db.Where("email = ?", email).Limit(1).Find(&u).Error; err != nil {
		return nil, err
	}
	if u.ID == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &u, nil
}

// UserWithGroups: for list display — carries group names.
type UserWithGroups struct {
	model.User
	Groups string `json:"groups"`
}

func (s *Store) ListUsers() ([]UserWithGroups, error) {
	out := []UserWithGroups{}
	err := s.db.Table("sys_auth_users AS u").
		Select(`u.*, (SELECT group_concat(g.name, '|') FROM sys_rbac_user_groups ug JOIN sys_rbac_groups g ON g.id = ug.group_id WHERE ug.user_id = u.id) AS groups`).
		Order("u.id").Scan(&out).Error
	return out, err
}

// ListUsersFiltered backs the org page's left pane (org-chart spec 2026-11-20):
// search matches name/email (LIKE, case-insensitive for ASCII), nodeID restricts to
// members of one org node, leadOnly to that node's leads. Zero filters = ListUsers.
func (s *Store) ListUsersFiltered(search string, nodeID int64, leadOnly bool) ([]UserWithGroups, error) {
	out := []UserWithGroups{}
	q := s.db.Table("sys_auth_users AS u").
		Select(`u.*, (SELECT group_concat(g.name, '|') FROM sys_rbac_user_groups ug JOIN sys_rbac_groups g ON g.id = ug.group_id WHERE ug.user_id = u.id) AS groups`)
	if search != "" {
		like := "%" + search + "%"
		q = q.Where("u.name LIKE ? OR u.email LIKE ?", like, like)
	}
	if nodeID != 0 {
		q = q.Joins("JOIN sys_org_members uon ON uon.user_id = u.id AND uon.node_id = ?", nodeID)
		if leadOnly {
			q = q.Where("uon.is_lead = 1")
		}
	} else if leadOnly {
		q = q.Joins("JOIN sys_org_members uon ON uon.user_id = u.id AND uon.is_lead = 1")
	}
	err := q.Order("u.id").Scan(&out).Error
	return out, err
}

func (s *Store) UpdateUser(id int64, name string, isAdmin bool, activeGroup string) error {
	return s.db.Model(&model.User{}).Where("id = ?", id).
		Updates(map[string]any{"name": name, "is_admin": isAdmin, "active_group": activeGroup}).Error
}

// DeleteUser deletes a user and their memberships.
func (s *Store) DeleteUser(id int64) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", id).Delete(&model.UserGroup{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", id).Delete(&model.ProjectMember{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", id).Delete(&model.Session{}).Error; err != nil {
			return err
		}
		// Org-tree edges ride along (org-chart spec 2026-11-20): deleting a person never
		// blocks on the org tree; a restored membership must be re-attached by hand.
		if err := tx.Where("user_id = ?", id).Delete(&model.UserOrgNode{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.User{}, id).Error
	})
}

// ---------- Groups ----------

func (s *Store) ListGroups() ([]model.Group, error) {
	out := []model.Group{}
	return out, s.db.Order("id").Find(&out).Error
}

func (s *Store) groupID(name string) (int64, error) {
	var g model.Group
	if err := s.db.Where("name = ?", name).First(&g).Error; err != nil {
		return 0, fmt.Errorf("group not found: %s", name)
	}
	return g.ID, nil
}

// SetUserGroup adds a user to / removes a user from a group.
func (s *Store) SetUserGroup(userID int64, groupName string, member bool) error {
	gid, err := s.groupID(groupName)
	if err != nil {
		return err
	}
	ug := model.UserGroup{UserID: userID, GroupID: gid}
	if member {
		return s.db.Where(ug).FirstOrCreate(&ug).Error
	}
	return s.db.Where(ug).Delete(&model.UserGroup{}).Error
}

// GroupsOf returns the group names a user belongs to.
func (s *Store) GroupsOf(userID int64) ([]string, error) {
	var names []string
	err := s.db.Table("sys_rbac_user_groups ug").
		Joins("JOIN sys_rbac_groups g ON g.id = ug.group_id").
		Where("ug.user_id = ?", userID).
		Pluck("g.name", &names).Error
	return names, err
}

// GroupMembers returns the members of a group.
func (s *Store) GroupMembers(groupName string) ([]model.User, error) {
	out := []model.User{}
	err := s.db.Table("sys_auth_users u").
		Joins("JOIN sys_rbac_user_groups ug ON ug.user_id = u.id").
		Joins("JOIN sys_rbac_groups g ON g.id = ug.group_id").
		Where("g.name = ?", groupName).
		Scan(&out).Error
	return out, err
}

// ---------- Sessions ----------

func (s *Store) CreateSession(userID int64) (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf)
	sess := model.Session{Token: token, UserID: userID, CreatedAt: Now(), ExpiresAt: Now().Add(7 * 24 * time.Hour)}
	if err := s.db.Create(&sess).Error; err != nil {
		return "", err
	}
	return token, nil
}

func (s *Store) DeleteSession(token string) error {
	return s.db.Where("token = ?", token).Delete(&model.Session{}).Error
}

func (s *Store) UserBySession(token string) (*model.User, error) {
	var sess model.Session
	if err := s.db.Where("token = ?", token).First(&sess).Error; err != nil {
		return nil, err
	}
	if time.Now().UTC().After(sess.ExpiresAt) {
		_ = s.DeleteSession(token)
		return nil, errors.New("session expired")
	}
	return s.GetUser(sess.UserID)
}

// CheckPassword validates a password.
func (s *Store) CheckPassword(u *model.User, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password))
}

// ---------- RBAC (A7/C2) ----------

// Allowed reports whether the user is authorized for an action. admin passes everything; otherwise the role x action matrix decides.
func (s *Store) Allowed(u *model.User, action string) bool {
	if u == nil {
		return false
	}
	if u.IsAdmin {
		return true
	}
	groups, err := s.GroupsOf(u.ID)
	if err != nil {
		return false
	}
	var n int64
	s.db.Model(&model.RoleMatrixEntry{}).
		Where("role IN ? AND action = ? AND allowed = 1", groups, action).
		Count(&n)
	return n > 0
}

// Require returns nil or a permission error.
func (s *Store) Require(u *model.User, action string) error {
	if s.Allowed(u, action) {
		return nil
	}
	return fmt.Errorf("permission denied: %s", action)
}

// ---------- RBAC v2: project overlays + menu registry (spec 2026-11-11-rbac-menus-project-scope) ----------

// IsSysAdmin: sysadmin = is_admin OR a role whose global matrix includes org:write/matrix:write.
// Sysadmins are exempt from project-scope narrowing.
func (s *Store) IsSysAdmin(u *model.User) bool {
	if u == nil {
		return false
	}
	if u.IsAdmin {
		return true
	}
	groups, err := s.GroupsOf(u.ID)
	if err != nil {
		return false
	}
	var n int64
	s.db.Model(&model.RoleMatrixEntry{}).
		Where("role IN ? AND action IN ? AND allowed = 1", groups, []string{"org:write", "matrix:write"}).
		Count(&n)
	return n > 0
}

// AllowedWithProject decides an action, allowing project-overlay widening: global allow -> pass;
// otherwise projectID must be among the user's member projects AND (effective role, action) overlay-allowed
// -> pass. Effective roles = the member row's Role plus the IMPLICIT "lead" role when the row carries a
// LeadGroup designation (2026-11-20 project-owner ruling). Widen-only: once globally allowed, a project
// cannot narrow it (DR2). HTTP handlers enforce mandatory membership in Server.requireProject, so the
// in-process agent tools that have no project context keep their original semantics.
func (s *Store) AllowedWithProject(u *model.User, action string, projectID int64) bool {
	if u == nil {
		return false
	}
	if s.Allowed(u, action) {
		return true
	}
	if projectID <= 0 {
		return false
	}
	roles := s.effectiveProjectRoles(u.ID, projectID)
	if len(roles) == 0 {
		return false
	}
	var n int64
	s.db.Model(&model.ProjectRoleMatrix{}).
		Where("project_role IN ? AND action = ? AND allowed = 1", roles, action).
		Count(&n)
	return n > 0
}

// AllowedAnyProject: overlay probing for project-agnostic endpoints (tools like fs/browse, scan-disk that
// belong to no project): any member-role overlay allows -> pass.
func (s *Store) AllowedAnyProject(u *model.User, action string) bool {
	if u == nil {
		return false
	}
	if s.Allowed(u, action) {
		return true
	}
	var rows []model.ProjectMember
	if err := s.db.Select("role", "lead_group").Where("user_id = ?", u.ID).Find(&rows).Error; err != nil || len(rows) == 0 {
		return false
	}
	roleSet := map[string]bool{}
	for _, r := range rows {
		roleSet[r.Role] = true
		if r.LeadGroup != "" {
			roleSet["lead"] = true
		}
	}
	roles := make([]string, 0, len(roleSet))
	for r := range roleSet {
		roles = append(roles, r)
	}
	var n int64
	s.db.Model(&model.ProjectRoleMatrix{}).
		Where("project_role IN ? AND action = ? AND allowed = 1", roles, action).
		Count(&n)
	return n > 0
}

// IsProjectAdmin reports whether the user holds the platform project_admin
// role (or is a system admin). The platform role owns the materials domain and
// may delegate execution governance inside projects, but never globally.
func (s *Store) IsProjectAdmin(u *model.User, projectID int64) bool {
	if u == nil || projectID <= 0 {
		return false
	}
	if u.IsAdmin || s.IsSysAdmin(u) {
		return true
	}
	groups, err := s.GroupsOf(u.ID)
	if err != nil {
		return false
	}
	for _, group := range groups {
		if group == "project_admin" {
			return true
		}
	}
	return false
}

// effectiveProjectRoles: the member row's Role plus the implicit "lead" overlay role when
// the row designates a function lead (LeadGroup non-empty). Empty slice = non-member.
func (s *Store) effectiveProjectRoles(userID, projectID int64) []string {
	var pm model.ProjectMember
	if err := s.db.Where("project_id = ? AND user_id = ?", projectID, userID).
		Limit(1).Find(&pm).Error; err != nil || pm.UserID == 0 {
		return nil
	}
	roles := []string{pm.Role}
	if pm.LeadGroup != "" {
		roles = append(roles, "lead")
	}
	return roles
}

// IsProjectOwner: the member row carries Role "owner" (admins pass at the call site via
// IsAdmin — the 2026-11-20 ruling: only the project owner and sysadmins may modify a
// project's content and configuration).
func (s *Store) IsProjectOwner(userID, projectID int64) bool {
	if projectID <= 0 {
		return false
	}
	var pm model.ProjectMember
	if err := s.db.Where("project_id = ? AND user_id = ? AND role = ?", projectID, userID, "owner").
		Limit(1).Find(&pm).Error; err != nil {
		return false
	}
	return pm.UserID != 0
}

// LeadGroups: the valid per-project function-lead designations (a subset of BuiltinGroups —
// leadership exists for the four delivery functions, not architect/project_admin).
var LeadGroups = []string{"product", "development", "testing", "operations"}

// SetProjectMemberLead sets/clears one member's function-lead designation ("" clears).
// Caller guards ownership; validation here keeps the column's value domain tight.
func (s *Store) SetProjectMemberLead(projectID, userID int64, leadGroup string) error {
	if leadGroup != "" {
		valid := false
		for _, g := range LeadGroups {
			if g == leadGroup {
				valid = true
			}
		}
		if !valid {
			return fmt.Errorf("lead group %q invalid (must be product|development|testing|operations or empty)", leadGroup)
		}
	}
	res := s.db.Model(&model.ProjectMember{}).
		Where("project_id = ? AND user_id = ?", projectID, userID).
		Update("lead_group", leadGroup)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("user %d is not a member of project %d", userID, projectID)
	}
	return nil
}

// WhoCanEntry is one holder of an action within a project (the who-can reverse query,
// agent-tools spec 2026-11-21): the user, the membership shape that grants the action,
// and the lane that satisfied it (project overlay / owner / sysadmin / global matrix).
type WhoCanEntry struct {
	UserID int64  `json:"user_id"`
	Name   string `json:"name"`
	Role   string `json:"role"` // project member role ("" for pure-global holders)
	Lead   string `json:"lead"` // lead group designation, "" when none
	Via    string `json:"via"`  // project | owner | sysadmin | global
}

// WhoCan lists the users holding `action` in `projectID`, capped at `limit` (<=0 = 10).
// Resolution per member: project overlay (effective roles incl. the implicit lead), then
// owner role, then sysadmin, then the global matrix. Only project members are listed —
// users who hold the action globally but are strangers to the project never leak.
func (s *Store) WhoCan(action string, projectID int64, limit int) []WhoCanEntry {
	if limit <= 0 {
		limit = 10
	}
	members, err := s.ListProjectMembers(projectID)
	if err != nil {
		return nil
	}
	out := make([]WhoCanEntry, 0, len(members))
	for _, m := range members {
		roles := []string{m.Role}
		if m.LeadGroup != "" {
			roles = append(roles, "lead")
		}
		via := ""
		var n int64
		s.db.Model(&model.ProjectRoleMatrix{}).
			Where("project_role IN ? AND action = ? AND allowed = 1", roles, action).
			Count(&n)
		if n > 0 {
			via = "project"
		} else if m.Role == "owner" {
			via = "owner"
		} else {
			var u model.User
			if err := s.db.Select("id", "is_admin").First(&u, m.UserID).Error; err != nil {
				continue
			}
			if s.IsSysAdmin(&u) {
				via = "sysadmin"
			} else if s.Allowed(&u, action) {
				via = "global"
			} else {
				continue
			}
		}
		name := m.User.Name
		if name == "" {
			var u model.User
			if err := s.db.Select("name").First(&u, m.UserID).Error; err == nil {
				name = u.Name
			}
		}
		out = append(out, WhoCanEntry{UserID: m.UserID, Name: name, Role: m.Role, Lead: m.LeadGroup, Via: via})
		if len(out) >= limit {
			break
		}
	}
	return out
}

// EffectiveActions: the actions the user may perform ANYWHERE — the global matrix union
// the any-project overlay through effective roles (member role + implicit "lead"). /auth/me
// ships it as granted_actions; the frontend can() consults it (project-derived rights like
// template:write for owners/leads otherwise never surface through the global matrix alone).
func (s *Store) EffectiveActions(u *model.User) []string {
	if u == nil {
		return nil
	}
	set := map[string]bool{}
	if u.IsAdmin {
		set["*"] = true
	}
	if groups, err := s.GroupsOf(u.ID); err == nil {
		var acts []string
		_ = s.db.Model(&model.RoleMatrixEntry{}).
			Where("role IN ? AND allowed = 1", groups).Distinct().Pluck("action", &acts).Error
		for _, a := range acts {
			set[a] = true
		}
	}
	var rows []model.ProjectMember
	if err := s.db.Select("role", "lead_group").Where("user_id = ?", u.ID).Find(&rows).Error; err == nil && len(rows) > 0 {
		roleSet := map[string]bool{}
		for _, r := range rows {
			roleSet[r.Role] = true
			if r.LeadGroup != "" {
				roleSet["lead"] = true
			}
		}
		roles := make([]string, 0, len(roleSet))
		for r := range roleSet {
			roles = append(roles, r)
		}
		var acts []string
		_ = s.db.Model(&model.ProjectRoleMatrix{}).
			Where("project_role IN ? AND allowed = 1", roles).Distinct().Pluck("action", &acts).Error
		for _, a := range acts {
			set[a] = true
		}
	}
	// Admin-issued execgov grants are project-scoped too; surface them so the
	// frontend can enable the stop affordance without a second round trip.
	projectAdmin := s.IsProjectAdminAny(u)
	execGovActions := []string{ExecGovRead, ExecGovStop}
	if projectAdmin {
		execGovActions = append(execGovActions, ExecGovGrant)
	}
	for _, action := range execGovActions {
		if projectAdmin || s.ExecGovAllowedAny(u, action) {
			set[action] = true
		}
	}
	out := make([]string, 0, len(set))
	for a := range set {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

// projectRoleOf returns the user's role within a project; empty string for non-members.
func (s *Store) projectRoleOf(userID, projectID int64) string {
	var pm model.ProjectMember
	if err := s.db.Where("project_id = ? AND user_id = ?", projectID, userID).
		Limit(1).Find(&pm).Error; err != nil || pm.UserID == 0 {
		return ""
	}
	return pm.Role
}

// MemberProjectIDs returns the ids of the user's member projects (ascending).
func (s *Store) MemberProjectIDs(userID int64) []int64 {
	ids := []int64{}
	s.db.Model(&model.ProjectMember{}).Where("user_id = ?", userID).
		Order("project_id").Pluck("project_id", &ids)
	return ids
}

// IsProjectMember is the mandatory-membership predicate for HTTP project-scoped
// actions. A zero/negative projectID is never a membership.
func (s *Store) IsProjectMember(userID, projectID int64) bool {
	if projectID <= 0 || userID <= 0 {
		return false
	}
	var n int64
	s.db.Model(&model.ProjectMember{}).
		Where("user_id = ? AND project_id = ?", userID, projectID).Count(&n)
	return n > 0
}

// ---------- MCP tool ctx principal passing (Task 9, two surfaces) ----------

// mcpPrincipalKey is the current-principal key in the MCP tool handler ctx. On the HTTP /mcp surface,
// server.mcpUserFromRequest injects the session user; the in-process perception agent has RunPerception
// inject Deps.Principal. The key lives in the store layer because perception cannot import
// server (a server->perception consumer-wiring cycle), yet both surfaces must share one key.
type mcpPrincipalKey struct{}

// WithMCPPrincipal injects the principal into the ctx (HTTP-surface session user / in-process system principal).
func WithMCPPrincipal(ctx context.Context, u *model.User) context.Context {
	return context.WithValue(ctx, mcpPrincipalKey{}, u)
}

// MCPPrincipal extracts the ctx principal; nil when not injected (write-side tools must explicitly deny,
// never allow in the "no principal" case).
func MCPPrincipal(ctx context.Context) *model.User {
	u, _ := ctx.Value(mcpPrincipalKey{}).(*model.User)
	return u
}

// SystemPrincipal: the in-process system principal — is_admin (Allowed passes everything, including entity:write).
// The perception agent writing design drafts (the sentia_design_upsert_draft write tool) gets it injected via
// the server.Run wiring; audit uname=system corresponds to it. Not persisted — no session, no login surface.
func SystemPrincipal() *model.User {
	return &model.User{Name: "system", IsAdmin: true}
}

// VisibleMenus returns the enabled-menu entries visible to a user. Decision branches on scope (DR1/DR8):
// scope=global (system-level pages) is judged by the global matrix only, untouched by project overlays; scope=project
// (project-entity pages) allows project-overlay widening (a maintainer sees this project's datasources/member management).
// A final deny-only gate applies the menu_visibility overlay (sidebar IA spec §12): permission-derived
// visibility minus the menus hidden for the user's groups. is_admin is exempt at this call site — admin
// always sees everything — so IsMenuHidden itself stays a pure single-role predicate.
func (s *Store) VisibleMenus(u *model.User) ([]model.MenuRegistry, error) {
	all := []model.MenuRegistry{}
	if err := s.db.Where("enabled = 1").Order("`group`, sort").Find(&all).Error; err != nil {
		return nil, err
	}
	hidden := map[string]bool{}
	if !u.IsAdmin {
		var err error
		if hidden, err = s.hiddenMenuKeysFor(u.ID); err != nil {
			return nil, err
		}
	}
	out := make([]model.MenuRegistry, 0, len(all))
	for _, m := range all {
		ok := s.Allowed(u, m.RequiredAction)
		if m.Scope == "project" && !ok {
			ok = s.AllowedAnyProject(u, m.RequiredAction)
		}
		// Read-only visibility ruling (2026-11-19): the materials rows dropped to feature:read so every
		// member sees them read-only; their owning action material:write must ALSO reveal them — a
		// project_admin without feature:read keeps its domain (materials_guard_test regression contract).
		if !ok {
			if alt := altMenuAction[m.Key]; alt != "" && s.Allowed(u, alt) {
				ok = true
			}
		}
		// Admin-issued execgov grants and project-admin ownership reveal the
		// overview menu even when the global role matrix has no matching row.
		if !ok && m.RequiredAction == ExecGovRead &&
			(s.ExecGovAllowedAny(u, ExecGovRead) || s.IsProjectAdminAny(u)) {
			ok = true
		}
		// Workflow followers/participants may lack feature:read. The watch surface
		// is its own read-only projection, so the menu key gets a relation-based reveal.
		if !ok && m.Key == "watched-workflows" && s.HasWorkflowWatchAccess(u.ID) {
			ok = true
		}
		if ok && !hidden[m.Key] {
			out = append(out, m)
		}
	}
	return out, nil
}

// altMenuAction: menu keys whose owning action reveals the row in addition to RequiredAction.
var altMenuAction = map[string]string{
	"projects": "material:write", "repos": "material:write", "databases": "material:write",
}

// ListMenuRegistry: the full menu registry (for admin display, including enabled=false).
func (s *Store) ListMenuRegistry() ([]model.MenuRegistry, error) {
	out := []model.MenuRegistry{}
	return out, s.db.Order("`group`, sort").Find(&out).Error
}

func (s *Store) ListMatrix() ([]model.RoleMatrixEntry, error) {
	out := []model.RoleMatrixEntry{}
	return out, s.db.Order("action, role").Find(&out).Error
}

// SetMatrix upserts one role-action cell with a strong write: the UPDATE always persists the
// allowed column — including false, which gorm's Assign/Updates silently skip as a zero value
// (the true→false deny flip was a live no-op through PUT /matrix until the task-7 fix round) —
// and a cell that does not exist yet is created. (role, action) is the composite primary key,
// so the create fallback cannot duplicate a row.
func (s *Store) SetMatrix(role, action string, allowed bool) error {
	res := s.db.Model(&model.RoleMatrixEntry{}).
		Where("role = ? AND action = ?", role, action).
		Update("allowed", allowed)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return s.db.Create(&model.RoleMatrixEntry{Role: role, Action: action, Allowed: allowed}).Error
	}
	return nil
}

// ---------- Menu-visibility deny-only overlay (sidebar IA spec §12/D11) ----------

// hiddenMenuKeysFor loads the menu keys hidden for any of the user's groups in one query. The role source
// is GroupsOf — the same one Allowed consults — and deny wins across a multi-group user's roles: any
// owning group hiding the menu hides it for the user (overlay is deny-only, never widening).
func (s *Store) hiddenMenuKeysFor(userID int64) (map[string]bool, error) {
	groups, err := s.GroupsOf(userID)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	if len(groups) == 0 {
		return out, nil
	}
	var keys []string
	if err := s.db.Model(&model.MenuVisibility{}).
		Where("role IN ? AND hidden = 1", groups).Pluck("menu_key", &keys).Error; err != nil {
		return nil, err
	}
	for _, k := range keys {
		out[k] = true
	}
	return out, nil
}

// IsMenuHidden reports whether an overlay row hides menuKey for the single role. Pure predicate: no admin
// exemption inside — VisibleMenus applies the is_admin bypass at its call site (spec §12 admin exemption).
func (s *Store) IsMenuHidden(role, menuKey string) bool {
	var n int64
	s.db.Model(&model.MenuVisibility{}).
		Where("role = ? AND menu_key = ? AND hidden = 1", role, menuKey).Count(&n)
	return n > 0
}

// ListMenuVisibility: every overlay row (admin UI + tests).
func (s *Store) ListMenuVisibility() ([]model.MenuVisibility, error) {
	out := []model.MenuVisibility{}
	return out, s.db.Order("role, menu_key").Find(&out).Error
}

// SetMenuHidden upserts the deny-only overlay row (role, menu_key) -> hidden. Same strong-write
// shape as SetMatrix: hidden=false must persist rather than being skipped as a zero value. The
// HTTP layer routes PUT hidden=false to ClearMenuHidden (delete = derived state), so false rows
// only arise from direct store use — the strong write keeps the store function itself honest.
func (s *Store) SetMenuHidden(role, menuKey string, hidden bool) error {
	res := s.db.Model(&model.MenuVisibility{}).
		Where("role = ? AND menu_key = ?", role, menuKey).
		Updates(map[string]any{"hidden": hidden, "updated_at": Now()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return s.db.Create(&model.MenuVisibility{Role: role, MenuKey: menuKey, Hidden: hidden, UpdatedAt: Now()}).Error
	}
	return nil
}

// ClearMenuHidden removes the overlay row — the role reverts to its derived (matrix) visibility.
func (s *Store) ClearMenuHidden(role, menuKey string) error {
	return s.db.Where("role = ? AND menu_key = ?", role, menuKey).Delete(&model.MenuVisibility{}).Error
}

// ClearAllMenuVisibility wipes the overlay table (the "restore all defaults" action).
func (s *Store) ClearAllMenuVisibility() error {
	return s.db.Where("1 = 1").Delete(&model.MenuVisibility{}).Error
}

// MenuKeyExists: the key is present in menu_registry (enabled or not — a disabled row may re-enable
// later and its overlay should keep applying).
func (s *Store) MenuKeyExists(key string) bool {
	var n int64
	s.db.Model(&model.MenuRegistry{}).Where("`key` = ?", key).Count(&n)
	return n > 0
}

// RoleExists: role names a real column of the visibility matrix — a built-in group, a groups_ row
// (custom groups), or any role present in role_matrix (e.g. 'admin'). Same universe
// MenuVisibilityMatrix derives its columns from; PUT /menu-visibility uses it to reject dead rows
// for roles no user can ever hold (S11 review main finding).
func (s *Store) RoleExists(role string) bool {
	for _, g := range model.BuiltinGroups {
		if g == role {
			return true
		}
	}
	var n int64
	s.db.Model(&model.Group{}).Where("name = ?", role).Count(&n)
	if n > 0 {
		return true
	}
	s.db.Model(&model.RoleMatrixEntry{}).Where("role = ?", role).Count(&n)
	return n > 0
}

// MenuVisibilitySnapshot is the GET /menu-visibility payload for the Org.vue third tab (spec §12):
// registry rows for the matrix, the role-universe columns, current overrides, and per-cell derived
// (pre-overlay) visibility driving the three-state checkbox semantics.
type MenuVisibilitySnapshot struct {
	Menus     []model.MenuRegistry    `json:"menus"`
	Roles     []string                `json:"roles"`
	Overrides []model.MenuVisibility  `json:"overrides"`
	Derived   []model.RoleMenuVisible `json:"derived"`
}

// MenuVisibilityMatrix composes the snapshot. Column universe (documented choice, task S11): the builtin
// groups in their seed order plus every distinct role_matrix role (e.g. 'admin') plus any custom group
// holding matrix rows — the same role universe the role-action matrix tab addresses, extended with groups
// that have no matrix rows yet so a fresh group can be narrowed before any action is granted.
func (s *Store) MenuVisibilityMatrix() (*MenuVisibilitySnapshot, error) {
	menus := []model.MenuRegistry{}
	if err := s.db.Where("enabled = 1").Order("`group`, sort").Find(&menus).Error; err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	roles := append([]string{}, model.BuiltinGroups...)
	for _, g := range model.BuiltinGroups {
		seen[g] = true
	}
	var matrixRoles []string
	if err := s.db.Model(&model.RoleMatrixEntry{}).Distinct().Order("role").
		Pluck("role", &matrixRoles).Error; err != nil {
		return nil, err
	}
	for _, r := range matrixRoles {
		if !seen[r] {
			seen[r] = true
			roles = append(roles, r)
		}
	}

	// Derived visibility mirrors VisibleMenus for a synthetic single-group user of the role: global
	// matrix allows required_action, or (scope=project) some project-role overlay widens it. Both
	// matrices load once and cells compute in memory — a roles×menus cross product of two small tables.
	allowed := map[string]bool{}
	var entries []model.RoleMatrixEntry
	if err := s.db.Find(&entries).Error; err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.Allowed {
			allowed[e.Role+"\x00"+e.Action] = true
		}
	}
	overlayActions := map[string]bool{}
	var overlays []model.ProjectRoleMatrix
	if err := s.db.Find(&overlays).Error; err != nil {
		return nil, err
	}
	for _, o := range overlays {
		if o.Allowed {
			overlayActions[o.Action] = true
		}
	}
	derived := make([]model.RoleMenuVisible, 0, len(roles)*len(menus))
	for _, r := range roles {
		for _, m := range menus {
			vis := allowed[r+"\x00"+m.RequiredAction]
			if !vis && m.Scope == "project" {
				vis = overlayActions[m.RequiredAction]
			}
			// Mirror VisibleMenus' altMenuAction branch (read-only visibility ruling 2026-11-19):
			// the owning action reveals a row in addition to RequiredAction.
			if !vis {
				if alt := altMenuAction[m.Key]; alt != "" {
					vis = allowed[r+"\x00"+alt]
				}
			}
			derived = append(derived, model.RoleMenuVisible{Role: r, MenuKey: m.Key, Visible: vis})
		}
	}
	overrides, err := s.ListMenuVisibility()
	if err != nil {
		return nil, err
	}
	return &MenuVisibilitySnapshot{Menus: menus, Roles: roles, Overrides: overrides, Derived: derived}, nil
}

// ---------- Project members (C3) ----------

func (s *Store) SetProjectMember(projectID, userID int64, role string) error {
	// Project-role enum convergence (RBAC v2 §2): owner/maintainer/member; legacy free text
	// (e.g. hand-typed 'admin' or localized role words) is normalized by common values, unmatched falls to member.
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "owner", "admin", "架构", "架构师":
		role = "owner"
	case "maintainer", "lead", "开发", "开发组长":
		role = "maintainer"
	default:
		role = "member"
	}
	pm := model.ProjectMember{ProjectID: projectID, UserID: userID, Role: role}
	return s.db.Where(model.ProjectMember{ProjectID: projectID, UserID: userID}).Assign(pm).FirstOrCreate(&pm).Error
}

func (s *Store) RemoveProjectMember(projectID, userID int64) error {
	return s.db.Where("project_id = ? AND user_id = ?", projectID, userID).Delete(&model.ProjectMember{}).Error
}

func (s *Store) ListProjectMembers(projectID int64) ([]model.ProjectMember, error) {
	out := []model.ProjectMember{}
	return out, s.db.Preload("User").Where("project_id = ?", projectID).Order("user_id").Find(&out).Error
}
