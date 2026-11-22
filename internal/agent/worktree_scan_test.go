package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sentia/internal/model"
)

// TestScanWorktreesClassification: dir-side classification against pipeline rows —
// live (non-terminal or inside retention) never flagged; terminal past the window is
// idle; a directory without a row is orphan; non-numeric dirs are foreign.
func TestScanWorktreesClassification(t *testing.T) {
	env := newRunnerEnv(t)
	root := filepath.Join(env.dataDir, "agent", "worktrees")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	old := time.Now().UTC().AddDate(0, 0, -10)
	recent := time.Now().UTC().AddDate(0, 0, -1)
	mkRow := func(id int64, status string, finished *time.Time) {
		p := &model.AgentPipeline{ID: id, FeatureID: 1, RepoID: 1, BaseBranch: env.base,
			BranchName: BranchName(id), Executor: "fake", Status: status, CreatedAt: recent}
		if finished != nil {
			p.FinishedAt = *finished
		}
		if err := env.st.db.Create(p).Error; err != nil {
			t.Fatal(err)
		}
	}
	mkRow(1, "success", &old)   // idle
	mkRow(2, "failed", &recent) // terminal but inside retention → reported live
	mkRow(3, "coding", nil)     // live
	mkDir := func(name string) {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mkDir("1")
	mkDir("2")
	mkDir("3")
	mkDir("4")        // no row → orphan
	mkDir("manual")   // foreign

	kindOf := func(rows []WorktreeScanRow, id string) string {
		for _, r := range rows {
			if filepath.Base(r.Dir) == id {
				return r.Kind
			}
		}
		return ""
	}
	rows := ScanWorktrees(env.st, root, 7)
	if k := kindOf(rows, "1"); k != "idle" {
		t.Fatalf("dir 1 kind = %q, want idle", k)
	}
	if k := kindOf(rows, "2"); k != "live" {
		t.Fatalf("dir 2 kind = %q, want live (inside retention)", k)
	}
	if k := kindOf(rows, "3"); k != "live" {
		t.Fatalf("dir 3 kind = %q, want live", k)
	}
	if k := kindOf(rows, "4"); k != "orphan" {
		t.Fatalf("dir 4 kind = %q, want orphan", k)
	}
	if k := kindOf(rows, "manual"); k != "foreign" {
		t.Fatalf("dir manual kind = %q, want foreign", k)
	}

	// retention 0 (manual-inspection mode): terminal rows stay live, only orphans prunable
	rows0 := ScanWorktrees(env.st, root, 0)
	if k := kindOf(rows0, "1"); k != "live" {
		t.Fatalf("retention 0: dir 1 kind = %q, want live", k)
	}

	// summary carries the counts
	sum := HumanSummarize(rows)
	for _, want := range []string{"live=2", "idle=1", "orphan=1", "foreign=1"} {
		if !strings.Contains(sum, want) {
			t.Fatalf("summary missing %q:\n%s", want, sum)
		}
	}
}

// TestPruneScannedWorktrees: idle+orphan removed, live+foreign untouched; plain-dir
// fallback works when git plumbing is already gone.
func TestPruneScannedWorktrees(t *testing.T) {
	env := newRunnerEnv(t)
	root := filepath.Join(env.dataDir, "agent", "worktrees")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	old := time.Now().UTC().AddDate(0, 0, -10)
	row := func(id int64, status string) {
		p := &model.AgentPipeline{ID: id, FeatureID: 1, RepoID: 1, BaseBranch: env.base,
			BranchName: BranchName(id), Executor: "fake", Status: status, FinishedAt: old}
		if err := env.st.db.Create(p).Error; err != nil {
			t.Fatal(err)
		}
	}
	row(1, "success") // idle (real git worktree)
	row(3, "coding")  // live (real git worktree, must survive)
	for _, id := range []string{"1", "3"} {
		if _, err := AddWorktree(env.fx.work, BranchName(int64(id[0]-'0')), filepath.Join(root, id)); err != nil {
			t.Fatalf("AddWorktree %s: %v", id, err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "4"), 0o755); err != nil { // orphan plain dir
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "keep"), 0o755); err != nil { // foreign
		t.Fatal(err)
	}

	rows := ScanWorktrees(env.st, root, 7)
	removed, errs := PruneScannedWorktrees(rows)
	if len(errs) != 0 {
		t.Fatalf("prune errors: %v", errs)
	}
	if removed != 2 { // idle(1) + orphan(4)
		t.Fatalf("removed = %d, want 2", removed)
	}
	for _, keep := range []string{"3", "keep"} {
		if _, err := os.Stat(filepath.Join(root, keep)); err != nil {
			t.Fatalf("%s should survive prune: %v", keep, err)
		}
	}
	for _, gone := range []string{"1", "4"} {
		if _, err := os.Stat(filepath.Join(root, gone)); err == nil {
			t.Fatalf("%s should be pruned", gone)
		}
	}
}
