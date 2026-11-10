// Package knotapi 装配嵌入的 Knot API 管理引擎（github.com/ProjAnvil/knot/backend）。
package knotapi

import (
	knot "github.com/ProjAnvil/knot/backend"
	knotmodels "github.com/ProjAnvil/knot/models"
	"gorm.io/gorm"
)

// TablePrefix 是 Knot 表前缀，与路由前缀 /api/knot 一样属于宿主部署约定。
const TablePrefix = "knot_"

// 表前缀是 knot models 的进程级全局（SetTablePrefix 契约：首次用库前设置）。
// 包初始化即设置，保证任何时点（含 knot.New 之前）经本包访问 knot models
// 都解析到 knot_ 前缀表，避免误读宿主旧表 apis。
func init() { knotmodels.SetTablePrefix(TablePrefix) }

// New 基于宿主 DB 构建 Knot 引擎（内部完成 knot_ 前缀设置与建表迁移）。
// 约束：
//   - 每进程只创建一个实例：models.SetTablePrefix 是进程级全局，重复 New 会重复迁移；
//   - 认证与 RBAC 由 server 层负责，引擎自身不鉴权；
//   - Knot backend 为 v0，宿主 API 未稳定，升级版本需回归验证本包与挂载行为。
func New(db *gorm.DB) (*knot.Knot, error) {
	return knot.New(knot.Config{
		DB:          db,
		APIPrefix:   "/api/knot",
		TablePrefix: TablePrefix,
	})
}
