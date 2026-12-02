package store

import (
	"sync"
	"testing"

	"sentia/internal/model"
)

// TestSetNodeStatusReturnsIncrementedSnapshotVersion guards the atomic UPDATE's
// return contract: callers rely on the version to detect stale snapshots, so the
// value returned must match the value persisted after each status change.
func TestSetNodeStatusReturnsIncrementedSnapshotVersion(t *testing.T) {
	s := kbOutboxStore(t)
	project := &model.Project{Name: "wf-version"}
	if err := s.DB().Create(project).Error; err != nil {
		t.Fatalf("create project: %v", err)
	}
	f := &model.Feature{ProjectID: project.ID, Title: "wf version feature",
		State: "draft", CreatedAt: Now(), UpdatedAt: Now()}
	if err := s.DB().Create(f).Error; err != nil {
		t.Fatalf("create feature: %v", err)
	}
	run, err := s.CreateRun(f.ID, 0, "tester")
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}

	for i, status := range []string{"running", "waiting_gate", "done"} {
		want := i + 1
		got, err := s.SetNodeStatus(run.ID, "B1", status, "", "")
		if err != nil {
			t.Fatalf("SetNodeStatus(%s): %v", status, err)
		}
		if got != want {
			t.Errorf("SetNodeStatus(%s) version = %d, want %d", status, got, want)
		}
		node, err := s.GetNode(run.ID, "B1")
		if err != nil {
			t.Fatalf("GetNode: %v", err)
		}
		if node.SnapshotVer != want {
			t.Errorf("persisted snapshot_version after %s = %d, want %d", status, node.SnapshotVer, want)
		}
		if node.Status != status {
			t.Errorf("persisted status after %s = %q, want %q", status, node.Status, status)
		}
	}

	// A missing node is a no-op, not an error: the old SELECT-then-UPDATE also
	// updated zero rows without failing, and no caller consumes the version of
	// a node that does not exist.
	if _, err := s.SetNodeStatus(999999, "B1", "done", "", ""); err != nil {
		t.Errorf("SetNodeStatus on a missing node: %v", err)
	}
}

// TestSetNodeStatusUnderConcurrentKBWrites pins the workflow gate-approval path
// against SQLite's read-then-write snapshot upgrade failure. SetNodeStatus used
// to read snapshot_version in a transaction and then UPDATE it; when the KB
// observer commits materialization writes between those two statements, SQLite
// rejects the upgrade immediately with SQLITE_BUSY (busy_timeout does not apply
// to snapshot upgrades). The symptom in production was a B7 gate approval
// returning VALIDATION_INVALID_BODY: "error in node B8: sqlite3: database is
// locked". A single atomic UPDATE must survive the same concurrent writers.
func TestSetNodeStatusUnderConcurrentKBWrites(t *testing.T) {
	s := kbOutboxStore(t)
	project := &model.Project{Name: "wf-concurrency"}
	if err := s.DB().Create(project).Error; err != nil {
		t.Fatalf("create project: %v", err)
	}
	const count = 32
	runIDs := make([]int64, 0, count)
	featureIDs := make([]int64, 0, count)
	for i := 0; i < count; i++ {
		f := &model.Feature{ProjectID: project.ID, Title: "wf concurrent feature",
			State: "draft", CreatedAt: Now(), UpdatedAt: Now()}
		if err := s.DB().Create(f).Error; err != nil {
			t.Fatalf("create feature: %v", err)
		}
		run, err := s.CreateRun(f.ID, 0, "tester")
		if err != nil {
			t.Fatalf("CreateRun: %v", err)
		}
		runIDs = append(runIDs, run.ID)
		featureIDs = append(featureIDs, f.ID)
	}

	var wg sync.WaitGroup
	errs := make(chan error, count*2)
	for i := 0; i < count; i++ {
		runID, featureID := runIDs[i], featureIDs[i]
		wg.Add(2)
		go func(id int64) {
			defer wg.Done()
			if _, err := s.SetNodeStatus(id, "B8", "waiting_gate", "{}", ""); err != nil {
				errs <- err
			}
		}(runID)
		go func(id int64) {
			defer wg.Done()
			s.RunKBObserverTask(func() { _ = s.ClearKBChangesForFeature(id) })
		}(featureID)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("SetNodeStatus failed under a concurrent KB write: %v", err)
		}
	}
}
