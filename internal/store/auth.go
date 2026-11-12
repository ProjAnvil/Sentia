// Package store: users, sessions, groups, role x action matrix (layer C + A7). GORM implementation.
package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"strings"

	"sentia/internal/model"
)

// ---------- Users ----------

func (s *Store) CreateUser(email, name, password string, isAdmin bool, groups []string) (*model.User, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	ag := "product"
	if len(groups) > 0 {
		ag = groups[0]
	}
	u := &model.User{Email: email, Name: name, PasswordHash: string(hash), IsAdmin: isAdmin, ActiveGroup: ag, CreatedAt: Now()}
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
	err := s.db.Table("users AS u").
		Select(`u.*, (SELECT group_concat(g.name, '|') FROM user_groups ug JOIN groups_ g ON g.id = ug.group_id WHERE ug.user_id = u.id) AS groups`).
		Order("u.id").Scan(&out).Error
	return out, err
}

func (s *Store) UpdateUser(id int64, name string, isAdmin bool, activeGroup string) error {
	return s.db.Model(&model.User{}).Where("id = ?", id).
		Updates(map[string]any{"name": name, "is_admin": isAdmin, "active_group": activeGroup}).Error
}

func (s *Store) SetPassword(id int64, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.db.Model(&model.User{}).Where("id = ?", id).Update("password_hash", string(hash)).Error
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
	err := s.db.Table("user_groups ug").
		Joins("JOIN groups_ g ON g.id = ug.group_id").
		Where("ug.user_id = ?", userID).
		Pluck("g.name", &names).Error
	return names, err
}

// GroupMembers returns the members of a group.
func (s *Store) GroupMembers(groupName string) ([]model.User, error) {
	out := []model.User{}
	err := s.db.Table("users u").
		Joins("JOIN user_groups ug ON ug.user_id = u.id").
		Joins("JOIN groups_ g ON g.id = ug.group_id").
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

// AllowedWithProject decides an action, allowing project-overlay widening: admin / global allow -> pass;
// otherwise projectID must be among the user's member projects AND (member role, action) overlay-allowed -> pass.
// Widen-only: once globally allowed, a project cannot narrow it (DR2).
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
	role := s.projectRoleOf(u.ID, projectID)
	if role == "" {
		return false
	}
	var n int64
	s.db.Model(&model.ProjectRoleMatrix{}).
		Where("project_role = ? AND action = ? AND allowed = 1", role, action).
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
	var roles []string
	if err := s.db.Model(&model.ProjectMember{}).Where("user_id = ?", u.ID).
		Distinct().Pluck("role", &roles).Error; err != nil || len(roles) == 0 {
		return false
	}
	var n int64
	s.db.Model(&model.ProjectRoleMatrix{}).
		Where("project_role IN ? AND action = ? AND allowed = 1", roles, action).
		Count(&n)
	return n > 0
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
func (s *Store) VisibleMenus(u *model.User) ([]model.MenuRegistry, error) {
	all := []model.MenuRegistry{}
	if err := s.db.Where("enabled = 1").Order("`group`, sort").Find(&all).Error; err != nil {
		return nil, err
	}
	out := make([]model.MenuRegistry, 0, len(all))
	for _, m := range all {
		ok := s.Allowed(u, m.RequiredAction)
		if m.Scope == "project" && !ok {
			ok = s.AllowedAnyProject(u, m.RequiredAction)
		}
		if ok {
			out = append(out, m)
		}
	}
	return out, nil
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

func (s *Store) SetMatrix(role, action string, allowed bool) error {
	entry := model.RoleMatrixEntry{Role: role, Action: action, Allowed: allowed}
	return s.db.Where(model.RoleMatrixEntry{Role: role, Action: action}).Assign(entry).FirstOrCreate(&entry).Error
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
