// reposense_test.go：A2-2 HEAD 增量感知的跳过判定单测（agent_test.go 同款
// 风格——SenseRepo 依赖 store/向量索引，测试二进制不可开库，测其纯函数核心）。
package server

import "testing"

// TestRepoSenseSkip HEAD 未变且已有索引才跳过；force 恒不跳过；HEAD 变化 /
// 无 HEAD / 无索引都须重建。
func TestRepoSenseSkip(t *testing.T) {
	tests := []struct {
		name         string
		force        bool
		head         string
		lastHead     string
		indexedFiles int
		want         bool
	}{
		{"HEAD 未变且已有索引→跳过", false, "abc123", "abc123", 42, true},
		{"force 恒不跳过", true, "abc123", "abc123", 42, false},
		{"HEAD 变化→重建", false, "def456", "abc123", 42, false},
		{"本地无 HEAD（非 git 目录）→重建", false, "", "", 42, false},
		{"HEAD 未变但索引为空（首扫/索引丢失）→重建", false, "abc123", "abc123", 0, false},
		{"首次记录（lastHead 空）→重建", false, "abc123", "", 42, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := repoSenseSkip(tt.force, tt.head, tt.lastHead, tt.indexedFiles); got != tt.want {
				t.Errorf("repoSenseSkip(force=%v, head=%q, lastHead=%q, indexed=%d) = %v, want %v",
					tt.force, tt.head, tt.lastHead, tt.indexedFiles, got, tt.want)
			}
		})
	}
}
