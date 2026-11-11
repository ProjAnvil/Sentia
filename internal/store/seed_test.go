// seed_test.go：Seed 幂等性回归测试（e2e 发现：每次 serve 启动 4 个默认模板
// 各升一版，反复重启堆积无意义版本——曾用不存在的 {{sdd_marker}} 判断内容
// 是否为内置版，恒判"有变"）。建库方式与 agent_state_test.go 同理（不走
// store.Open，测试二进制里 vec0 虚表建不出来）。
package store

import (
	"strings"
	"testing"

	_ "github.com/ncruces/go-sqlite3/driver" // 注册 sqlite3 驱动
	_ "github.com/ncruces/go-sqlite3/embed"  // 内嵌 SQLite WASM 二进制
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
)

// openSeedStore 建临时库并 AutoMigrate Seed 涉及的表（组 / 角色矩阵 / 模板）。
func openSeedStore(t *testing.T) *Store {
	t.Helper()
	db, err := gorm.Open(gormlite.Open(t.TempDir()+"/seed.db"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Group{}, &model.RoleMatrixEntry{}, &model.ProjectRoleMatrix{}, &model.MenuRegistry{}, &model.Template{}); err != nil {
		t.Fatal(err)
	}
	return &Store{db: db}
}

// countTemplates 统计某 kind 的模板版本数。
func countTemplates(t *testing.T, s *Store, kind string) int64 {
	t.Helper()
	var n int64
	if err := s.DB().Model(&model.Template{}).Where("kind = ?", kind).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// latestDefaultTemplate 取某 kind 版本号最大的默认模板。
func latestDefaultTemplate(t *testing.T, s *Store, kind string) model.Template {
	t.Helper()
	var cur model.Template
	if err := s.DB().Where("kind = ? AND is_default = 1", kind).
		Order("version DESC").First(&cur).Error; err != nil {
		t.Fatal(err)
	}
	return cur
}

var seedKinds = []string{"spec", "plan", "testcase", "release"}

// 回归：空库 Seed 后再 Seed（模拟反复重启），4 个 kind 版本数都保持 1、内容与内置一致。
func TestSeedTemplatesIdempotent(t *testing.T) {
	s := openSeedStore(t)
	for i := 0; i < 3; i++ { // 首次 + 两次重启
		if err := s.Seed(); err != nil {
			t.Fatalf("第 %d 次 Seed 失败: %v", i+1, err)
		}
	}
	want := map[string]string{
		"spec": sddSpecTemplate, "plan": sddPlanTemplate,
		"testcase": sddTestcaseTemplate, "release": sddReleaseTemplate,
	}
	for _, kind := range seedKinds {
		if n := countTemplates(t, s, kind); n != 1 {
			t.Errorf("kind %s 反复 Seed 后应有 1 个版本, got %d", kind, n)
		}
		cur := latestDefaultTemplate(t, s, kind)
		if cur.Version != 1 || cur.Content != want[kind] {
			t.Errorf("kind %s 应停留在 v1 内置内容, got v%d（内容一致=%v）",
				kind, cur.Version, cur.Content == want[kind])
		}
	}
}

// 老库升级 / 内置更新语义保留：最新默认版内容与内置不同 → 升一版到内置内容，
// 历史版本保留；之后再 Seed 不再升版（用户改过也不重复堆积——升一次即收敛）。
func TestSeedTemplateUpgradesOnContentDiff(t *testing.T) {
	s := openSeedStore(t)
	// 预置老库默认模板（非内置内容，模拟老库或用户改过的最新版）
	if err := s.DB().Create(&model.Template{
		Name: "spec-默认", Kind: "spec", Content: "旧结构 spec", Version: 1, IsDefault: true, Rollout: 100, CreatedAt: Now(),
	}).Error; err != nil {
		t.Fatal(err)
	}

	if err := s.Seed(); err != nil {
		t.Fatal(err)
	}
	if n := countTemplates(t, s, "spec"); n != 2 {
		t.Fatalf("内容不同应升一版（历史保留）, got %d 版", n)
	}
	cur := latestDefaultTemplate(t, s, "spec")
	if cur.Version != 2 || cur.Content != sddSpecTemplate {
		t.Fatalf("应升到 v2 且内容为内置, got v%d 内容一致=%v", cur.Version, cur.Content == sddSpecTemplate)
	}

	// 升级后再反复 Seed：收敛，不再产生新版本
	for i := 0; i < 2; i++ {
		if err := s.Seed(); err != nil {
			t.Fatalf("第 %d 次重复 Seed 失败: %v", i+1, err)
		}
	}
	if n := countTemplates(t, s, "spec"); n != 2 {
		t.Fatalf("升版收敛后重复 Seed 不应新增版本, got %d 版", n)
	}
}

// 组与角色矩阵走 FirstOrCreate（自然键幂等），反复 Seed 行数不变。
func TestSeedGroupsAndMatrixIdempotent(t *testing.T) {
	s := openSeedStore(t)
	for i := 0; i < 2; i++ {
		if err := s.Seed(); err != nil {
			t.Fatalf("第 %d 次 Seed 失败: %v", i+1, err)
		}
	}
	var groups, matrix int64
	s.DB().Model(&model.Group{}).Count(&groups)
	s.DB().Model(&model.RoleMatrixEntry{}).Count(&matrix)
	if groups != int64(len(model.BuiltinGroups)) {
		t.Errorf("内置组行数不符: got %d, want %d", groups, len(model.BuiltinGroups))
	}
	if matrix == 0 {
		t.Error("角色矩阵应为非空")
	}
	// 第三次 Seed 后行数仍不变
	if err := s.Seed(); err != nil {
		t.Fatal(err)
	}
	var groups2, matrix2 int64
	s.DB().Model(&model.Group{}).Count(&groups2)
	s.DB().Model(&model.RoleMatrixEntry{}).Count(&matrix2)
	if groups2 != groups || matrix2 != matrix {
		t.Errorf("组/矩阵 Seed 不幂等: groups %d→%d, matrix %d→%d", groups, groups2, matrix, matrix2)
	}
}

// TestSeedPerceptionTemplate Task 9：Seed 内置 Kind=perception 感知模板
// （默认版、幂等），DefaultTemplate 可取到内置内容。
func TestSeedPerceptionTemplate(t *testing.T) {
	s := openSeedStore(t)
	for i := 0; i < 2; i++ { // 首次 + 重启
		if err := s.Seed(); err != nil {
			t.Fatalf("第 %d 次 Seed 失败: %v", i+1, err)
		}
	}
	if n := countTemplates(t, s, "perception"); n != 1 {
		t.Fatalf("perception 模板反复 Seed 后应 1 版, got %d", n)
	}
	name, content, ver, err := s.DefaultTemplate("perception")
	if err != nil {
		t.Fatal(err)
	}
	if name != "Perception Default" || ver != 1 || content != SDDPerceptionTemplate {
		t.Fatalf("默认 perception 模板不符: name=%q v%d 内容一致=%v", name, ver, content == SDDPerceptionTemplate)
	}
	if !strings.Contains(content, "design_upsert_draft") {
		t.Fatal("perception 模板应指导调用 design_upsert_draft 工具")
	}
}
