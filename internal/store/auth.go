// Package store: 用户、会话、组、角色×动作矩阵（C 层 + A7）。GORM 实现。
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

// ---------- 用户 ----------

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
	// 用 Find 而非 First：邮箱可能不存在（首次种子、登录输错），Find 不产生 record not found 日志
	if err := s.db.Where("email = ?", email).Limit(1).Find(&u).Error; err != nil {
		return nil, err
	}
	if u.ID == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return &u, nil
}

// UserWithGroups 列表展示用：附带组名。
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

// DeleteUser 删除用户及其从属关系。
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

// ---------- 组 ----------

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

// SetUserGroup 把用户加入/移出组。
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

// GroupsOf 返回用户所属组名列表。
func (s *Store) GroupsOf(userID int64) ([]string, error) {
	var names []string
	err := s.db.Table("user_groups ug").
		Joins("JOIN groups_ g ON g.id = ug.group_id").
		Where("ug.user_id = ?", userID).
		Pluck("g.name", &names).Error
	return names, err
}

// GroupMembers 返回组内成员。
func (s *Store) GroupMembers(groupName string) ([]model.User, error) {
	out := []model.User{}
	err := s.db.Table("users u").
		Joins("JOIN user_groups ug ON ug.user_id = u.id").
		Joins("JOIN groups_ g ON g.id = ug.group_id").
		Where("g.name = ?", groupName).
		Scan(&out).Error
	return out, err
}

// ---------- 会话 ----------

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

// CheckPassword 校验密码。
func (s *Store) CheckPassword(u *model.User, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password))
}

// ---------- RBAC（A7/C2） ----------

// Allowed 判断用户在某动作上是否被授权。admin 全通；否则查角色×动作矩阵。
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

// Require 返回 nil 或权限错误。
func (s *Store) Require(u *model.User, action string) error {
	if s.Allowed(u, action) {
		return nil
	}
	return fmt.Errorf("permission denied: %s", action)
}

// ---------- RBAC v2：项目级叠加 + 菜单注册表（规格 2026-11-11-rbac-menus-project-scope） ----------

// IsSysAdmin 系统管理员 = is_admin ∨ 全局矩阵含 org:write/matrix:write 的角色。
// 系统管理员不受项目范围收敛约束。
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

// AllowedWithProject 判定动作，允许项目叠加放宽：admin / 全局允许 → 放行；
// 否则 projectID ∈ 用户成员项目 且 (成员角色, action) 叠加允许 → 放行。
// 只放宽不收紧：全局已允许时项目无法收紧（DR2）。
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

// AllowedAnyProject 项目无关的叠加探测（如 fs/browse、scan-disk 这类不落项目的
// 工具端点）：任一成员角色的叠加允许即放行。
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

// projectRoleOf 返回用户在项目内的角色；非成员返回空串。
func (s *Store) projectRoleOf(userID, projectID int64) string {
	var pm model.ProjectMember
	if err := s.db.Where("project_id = ? AND user_id = ?", projectID, userID).
		Limit(1).Find(&pm).Error; err != nil || pm.UserID == 0 {
		return ""
	}
	return pm.Role
}

// MemberProjectIDs 返回用户成员项目 id 集（升序）。
func (s *Store) MemberProjectIDs(userID int64) []int64 {
	ids := []int64{}
	s.db.Model(&model.ProjectMember{}).Where("user_id = ?", userID).
		Order("project_id").Pluck("project_id", &ids)
	return ids
}

// ---------- MCP tool ctx 主体传递（Task 9 双面） ----------

// mcpPrincipalKey MCP tool handler ctx 的当前主体键。HTTP /mcp 面由
// server.mcpUserFromRequest 注入会话用户；进程内感知 agent 由 RunPerception
// 注入 Deps.Principal。key 落在 store 层是因为 perception 不能 import
// server（server→perception 消费接线环），而双面必须共用同一 key。
type mcpPrincipalKey struct{}

// WithMCPPrincipal 把主体注入 ctx（HTTP 面会话用户 / 进程内系统主体）。
func WithMCPPrincipal(ctx context.Context, u *model.User) context.Context {
	return context.WithValue(ctx, mcpPrincipalKey{}, u)
}

// MCPPrincipal 取 ctx 主体；未注入返回 nil（写侧工具须显式拒绝，不得
// 在「无主体」时放行）。
func MCPPrincipal(ctx context.Context) *model.User {
	u, _ := ctx.Value(mcpPrincipalKey{}).(*model.User)
	return u
}

// SystemPrincipal 进程内系统主体：is_admin（Allowed 全通，含 entity:write）。
// 感知 agent 写设计草稿（sentia_design_upsert_draft 写工具）经 server.Run
// 接线注入；审计 uname=system 与之对应。不落库——无会话、无登录面。
func SystemPrincipal() *model.User {
	return &model.User{Name: "system", IsAdmin: true}
}

// VisibleMenus 返回 enabled 菜单中用户可见的项。判定按 scope 分支（DR1/DR8）：
// scope=global（系统级页）纯全局矩阵判定，项目叠加不得触达；scope=project
// （项目实体页）允许项目叠加放宽（maintainer 可见本项目数据源/成员管理）。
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

// ListMenuRegistry 全量菜单注册表（管理展示用，含 enabled=false）。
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

// ---------- 项目成员（C3） ----------

func (s *Store) SetProjectMember(projectID, userID int64, role string) error {
	// 项目角色枚举收敛（RBAC v2 §2）：owner/maintainer/member；存量自由文本
	// （如手输 'admin'/'架构'）按常见值归一，未匹配落 member。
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
