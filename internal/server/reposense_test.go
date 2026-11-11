// reposense_test.go: unit tests for the A2-2 HEAD incremental perception skip decision (same style as agent_test.go —
// SenseRepo depends on the store/vector index and cannot open a store in the test binary, so its pure-function core is tested).
package server

import "testing"

// TestRepoSenseSkip: skip only when HEAD is unchanged and an index already exists; force never skips; changed HEAD /
// no HEAD / no index all require a rebuild.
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
